package apikey

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/apikey/internal/apikeydb"
	"tianshu/server/internal/platform/apperr"
)

// KeyPrefix is the fixed prefix for all generated personal API keys.
const KeyPrefix = "sk_"

// Store defines the persistence contract required by the apikey Service.
type Store interface {
	Create(ctx context.Context, params *apikeydb.CreateAPIKeyParams) (apikeydb.CreateAPIKeyRow, error)
	ListByUser(ctx context.Context, userID uuid.UUID) ([]apikeydb.ListAPIKeysByUserRow, error)
	GetByHash(ctx context.Context, keyHash string) (apikeydb.GetAPIKeyByHashRow, error)
	Revoke(ctx context.Context, id, userID uuid.UUID) (int64, error)
	RevokeByUser(ctx context.Context, userID uuid.UUID) error
	TouchLastUsed(ctx context.Context, id uuid.UUID) error
}

// Service implements personal API key lifecycle and verification.
type Service struct {
	repo Store
}

// NewService constructs a Service.
func NewService(repo Store) *Service {
	return &Service{repo: repo}
}

// Create issues a new API key for userID, ensuring requested scopes do not exceed callerPermissions.
func (s *Service) Create(ctx context.Context, userID uuid.UUID, callerPermissions []string, req CreateRequest) (CreateResponse, error) {
	trimmedName := strings.TrimSpace(req.Name)
	if trimmedName == "" {
		return CreateResponse{}, apperr.ValidationFailed([]apperr.FieldDetail{{Field: "name", Tag: "required"}})
	}
	if !scopesAllowed(req.Scopes, callerPermissions) {
		return CreateResponse{}, errInvalidScope()
	}

	rawKey, prefix, suffix, hash, err := generateAPIKey()
	if err != nil {
		return CreateResponse{}, apperr.Internal(err)
	}

	id, err := uuid.NewV7()
	if err != nil {
		return CreateResponse{}, apperr.Internal(err)
	}

	var expiresAt *time.Time
	if req.ExpiresInDays != nil {
		t := time.Now().UTC().Add(time.Duration(*req.ExpiresInDays) * 24 * time.Hour)
		expiresAt = &t
	}

	row, err := s.repo.Create(ctx, &apikeydb.CreateAPIKeyParams{
		ID:        id,
		UserID:    userID,
		Name:      trimmedName,
		KeyPrefix: prefix,
		KeySuffix: suffix,
		KeyHash:   hash,
		Scopes:    dedupeStrings(req.Scopes),
		ExpiresAt: expiresAt,
	})
	if err != nil {
		if isAppErrCode(err, apperr.CodeConflict) {
			return CreateResponse{}, errNameExists()
		}
		return CreateResponse{}, err
	}

	return CreateResponse{
		Response: Response{
			ID:         row.ID,
			UserID:     row.UserID,
			Name:       row.Name,
			KeyPrefix:  row.KeyPrefix,
			KeySuffix:  row.KeySuffix,
			Scopes:     row.Scopes,
			ExpiresAt:  row.ExpiresAt,
			LastUsedAt: row.LastUsedAt,
			CreatedAt:  row.CreatedAt,
			UpdatedAt:  row.UpdatedAt,
		},
		RawKey: rawKey,
	}, nil
}

// ListByUser returns all active (non-revoked) API keys owned by userID.
func (s *Service) ListByUser(ctx context.Context, userID uuid.UUID) ([]Response, error) {
	rows, err := s.repo.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	res := make([]Response, 0, len(rows))
	for i := range rows {
		row := &rows[i]
		res = append(res, Response{
			ID:         row.ID,
			UserID:     row.UserID,
			Name:       row.Name,
			KeyPrefix:  row.KeyPrefix,
			KeySuffix:  row.KeySuffix,
			Scopes:     row.Scopes,
			ExpiresAt:  row.ExpiresAt,
			LastUsedAt: row.LastUsedAt,
			CreatedAt:  row.CreatedAt,
			UpdatedAt:  row.UpdatedAt,
		})
	}
	return res, nil
}

// Revoke soft-revokes an API key owned by userID.
func (s *Service) Revoke(ctx context.Context, id, userID uuid.UUID) error {
	n, err := s.repo.Revoke(ctx, id, userID)
	if err != nil {
		return err
	}
	if n == 0 {
		return errNotFound()
	}
	return nil
}

// RevokeAllByUser revokes every active API key owned by userID (e.g. when the user is disabled).
func (s *Service) RevokeAllByUser(ctx context.Context, userID uuid.UUID) error {
	return s.repo.RevokeByUser(ctx, userID)
}

// ValidateRawKey verifies a raw API key, owner active status, and expiration, returning its identity and scopes.
func (s *Service) ValidateRawKey(ctx context.Context, rawKey string) (ValidatedKey, error) {
	if !strings.HasPrefix(rawKey, KeyPrefix) {
		return ValidatedKey{}, apperr.Unauthorized(CodeInvalidKey, "invalid api key")
	}
	hash := hashKey(rawKey)
	row, err := s.repo.GetByHash(ctx, hash)
	if err != nil {
		var appErr *apperr.AppError
		if errors.As(err, &appErr) && appErr.Code == apperr.CodeNotFound {
			return ValidatedKey{}, apperr.Unauthorized(CodeInvalidKey, "invalid api key")
		}
		return ValidatedKey{}, err
	}
	if row.UserStatus != "active" {
		return ValidatedKey{}, apperr.Unauthorized(CodeUnauthorized, "api key owner is disabled")
	}
	if isExpired(row.ExpiresAt, time.Now().UTC()) {
		return ValidatedKey{}, apperr.Unauthorized(CodeExpiredKey, "api key expired")
	}

	// Best-effort, throttled metadata: key authentication must not depend on this write.
	_ = s.repo.TouchLastUsed(ctx, row.ID) //nolint:errcheck // best-effort last_used_at update must never fail authentication

	return ValidatedKey{
		KeyID:  row.ID,
		UserID: row.UserID,
		Scopes: row.Scopes,
	}, nil
}

func generateAPIKey() (rawKey, prefix, suffix, hash string, err error) {
	buf := make([]byte, 24)
	if _, err = rand.Read(buf); err != nil {
		return "", "", "", "", err
	}
	rawKey = KeyPrefix + hex.EncodeToString(buf)
	prefix = rawKey[:len(KeyPrefix)+4] // "sk_" + 4 hex chars
	suffix = rawKey[len(rawKey)-4:]    // last 4 hex chars for masked display
	hash = hashKey(rawKey)
	return rawKey, prefix, suffix, hash, nil
}

func hashKey(rawKey string) string {
	sum := sha256.Sum256([]byte(rawKey))
	return hex.EncodeToString(sum[:])
}

func scopesAllowed(requested, callerPerms []string) bool {
	allowed := make(map[string]struct{}, len(callerPerms))
	for _, p := range callerPerms {
		if p == "*" {
			return true
		}
		allowed[p] = struct{}{}
	}
	for _, s := range requested {
		if _, ok := allowed[s]; !ok {
			return false
		}
	}
	return true
}

func dedupeStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

func isAppErrCode(err error, code string) bool {
	var appErr *apperr.AppError
	return errors.As(err, &appErr) && appErr.Code == code
}
