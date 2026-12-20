// Package security provides UUIDv7 generation, argon2id password hashing,
// Access JWT issuance/verification, and opaque refresh token helpers.
package security

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/argon2"
)

const (
	argonMemory      uint32 = 64 * 1024 // 64 MiB
	argonIterations  uint32 = 3
	argonParallelism uint8  = 2
	argonSaltLen            = 16
	argonKeyLen      uint32 = 32
)

// argon2Sem bounds concurrent argon2id executions across the process so login or
// password-update bursts cannot exhaust memory (64 MiB per run) or thrash CPUs.
var argon2Sem = make(chan struct{}, defaultArgon2Concurrency())

func defaultArgon2Concurrency() int {
	return max(1, runtime.GOMAXPROCS(0)/int(argonParallelism))
}

func acquireArgon2Slot(ctx context.Context, sem chan struct{}) (func(), error) {
	// Check cancellation before attempting a non-blocking send so an already-cancelled
	// request never consumes a free slot and wastes an argon2id computation.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case sem <- struct{}{}:
		return func() { <-sem }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// NewID generates a time-ordered UUIDv7 primary key identifier.
func NewID() (uuid.UUID, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, fmt.Errorf("generate uuidv7: %w", err)
	}
	return id, nil
}

// HashPassword hashes a plaintext password with argon2id and a cryptographic random salt.
func HashPassword(password string) (string, error) {
	return HashPasswordContext(context.Background(), password)
}

// HashPasswordContext hashes a plaintext password with argon2id while respecting
// the process-wide concurrency semaphore and caller context cancellation.
func HashPasswordContext(ctx context.Context, password string) (string, error) {
	if password == "" {
		return "", errors.New("password must not be empty")
	}

	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate password salt: %w", err)
	}

	release, err := acquireArgon2Slot(ctx, argon2Sem)
	if err != nil {
		return "", err
	}
	defer release()

	hash := argon2.IDKey([]byte(password), salt, argonIterations, argonMemory, argonParallelism, argonKeyLen)
	b64Salt := base64.RawStdEncoding.EncodeToString(salt)
	b64Hash := base64.RawStdEncoding.EncodeToString(hash)

	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonIterations, argonParallelism, b64Salt, b64Hash), nil
}

// DummyPasswordHash is a valid PHC argon2id hash using the same parameters as
// HashPassword (m=65536,t=3,p=2,keyLen=32). It does not correspond to any real
// credential and exists solely to equalize verification cost on failure paths.
//
//nolint:gosec // Fixed dummy hash for timing equalization, not a credential.
const DummyPasswordHash = "$argon2id$v=19$m=65536,t=3,p=2$WbdH/l6kd/Rk/BwQSNO6YA$hdvls7bVe/r/3Ty5lUYvmsl3H6dQYUy6zSz7xZo4h9o"

// VerifyDummyPassword performs the same argon2id verification work as
// VerifyPassword against DummyPasswordHash and discards the outcome. Callers
// invoke it on authentication failure paths (such as unknown accounts) so
// response timing does not disclose whether an account exists.
func VerifyDummyPassword(password string) {
	VerifyDummyPasswordContext(context.Background(), password)
}

// VerifyDummyPasswordContext performs the same bounded argon2id verification work
// as VerifyPasswordContext against DummyPasswordHash and discards the outcome.
func VerifyDummyPasswordContext(ctx context.Context, password string) {
	// Result and error are intentionally discarded: only the argon2id cost matters.
	_, _ = VerifyPasswordContext(ctx, password, DummyPasswordHash) //nolint:errcheck // verification outcome intentionally discarded
}

// VerifyPassword compares a plaintext password against a PHC-formatted argon2id hash in constant time.
func VerifyPassword(password, encoded string) (bool, error) {
	return VerifyPasswordContext(context.Background(), password, encoded)
}

// VerifyPasswordContext compares a plaintext password against a PHC-formatted
// argon2id hash in constant time while respecting the process-wide concurrency
// semaphore and caller context cancellation.
func VerifyPasswordContext(ctx context.Context, password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errors.New("invalid argon2id hash format")
	}

	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errors.New("unsupported argon2 version")
	}

	var memory, iterations uint32
	var parallelism uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &parallelism); err != nil {
		return false, fmt.Errorf("parse argon2 parameters: %w", err)
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, fmt.Errorf("decode argon2 salt: %w", err)
	}
	expectedHash, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, fmt.Errorf("decode argon2 hash: %w", err)
	}

	release, err := acquireArgon2Slot(ctx, argon2Sem)
	if err != nil {
		return false, err
	}
	defer release()

	// #nosec G115 -- argon2 hash length is fixed small digest size (<= 64 bytes).
	keyLen := uint32(len(expectedHash))
	actualHash := argon2.IDKey([]byte(password), salt, iterations, memory, parallelism, keyLen)
	return subtle.ConstantTimeCompare(actualHash, expectedHash) == 1, nil
}

// AccessClaims defines the JWT claims payload for short-lived Bearer access tokens.
type AccessClaims struct {
	UserID uuid.UUID `json:"uid"`
	Role   string    `json:"role"`
	jwt.RegisteredClaims
}

// JWTManager signs and verifies HS256 short-lived Access JWTs.
type JWTManager struct {
	secret []byte
	issuer string
	ttl    time.Duration
}

// NewJWTManager initializes a JWTManager with a minimum 32-byte HMAC secret.
func NewJWTManager(secret, issuer string, ttl time.Duration) (*JWTManager, error) {
	if len(secret) < 32 {
		return nil, errors.New("jwt secret must be at least 32 bytes")
	}
	if issuer == "" {
		return nil, errors.New("jwt issuer must not be empty")
	}
	if ttl <= 0 {
		return nil, errors.New("jwt ttl must be positive")
	}
	return &JWTManager{
		secret: []byte(secret),
		issuer: issuer,
		ttl:    ttl,
	}, nil
}

// IssueAccessToken creates a signed HS256 JWT for userID and role.
func (m *JWTManager) IssueAccessToken(userID uuid.UUID, role string, now time.Time) (string, error) {
	claims := AccessClaims{
		UserID: userID,
		Role:   role,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    m.issuer,
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(m.ttl)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(m.secret)
	if err != nil {
		return "", fmt.Errorf("sign access token: %w", err)
	}
	return signed, nil
}

// ParseAccessToken validates signature, signing algorithm, issuer, and expiration.
func (m *JWTManager) ParseAccessToken(tokenStr string) (*AccessClaims, error) {
	var claims AccessClaims
	token, err := jwt.ParseWithClaims(
		tokenStr,
		&claims,
		func(t *jwt.Token) (any, error) {
			if t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
				return nil, fmt.Errorf("unexpected signing method: %s", t.Method.Alg())
			}
			return m.secret, nil
		},
		jwt.WithIssuer(m.issuer),
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
	)
	if err != nil {
		return nil, fmt.Errorf("parse access token: %w", err)
	}
	if !token.Valid {
		return nil, errors.New("access token is invalid")
	}
	return &claims, nil
}

// GenerateRefreshToken generates a 256-bit cryptographically random opaque token.
func GenerateRefreshToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate refresh token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// HashToken returns the SHA-256 hex digest of an opaque token for database storage.
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// Password length policy bounds shared across auth and user modules.
const (
	MinPasswordLength = 8
	MaxPasswordLength = 72
)

// ClampPasswordMinLength constrains a runtime-configured password minimum length
// into [MinPasswordLength, MaxPasswordLength].
func ClampPasswordMinLength(configured int) int {
	if configured < MinPasswordLength {
		return MinPasswordLength
	}
	if configured > MaxPasswordLength {
		return MaxPasswordLength
	}
	return configured
}
