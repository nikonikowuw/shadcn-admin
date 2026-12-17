package auth

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/auth/internal/authdb"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/config"
	"tianshu/server/internal/platform/security"
)

type stubAuthStore struct {
	createdUser   *authdb.CreateUserParams
	createdToken  *authdb.CreateRefreshTokenParams
	userByEmail   authdb.User
	userByEmailEr error
	userByID      authdb.User
	userByIDErr   error
	rotateOutcome RotateOutcome
	rotateErr     error
	revokedHash   string
	updatedName   string
}

func (s *stubAuthStore) CreateUserWithRefreshToken(
	_ context.Context,
	userParams *authdb.CreateUserParams,
	tokenParams *authdb.CreateRefreshTokenParams,
) (authdb.User, error) {
	s.createdUser = userParams
	s.createdToken = tokenParams
	now := time.Now().UTC()
	return authdb.User{
		ID:           userParams.ID,
		Email:        userParams.Email,
		PasswordHash: userParams.PasswordHash,
		DisplayName:  userParams.DisplayName,
		Role:         userParams.Role,
		CreatedAt:    now,
		UpdatedAt:    now,
	}, nil
}

func (s *stubAuthStore) GetUserByEmailLower(_ context.Context, _ string) (authdb.User, error) {
	return s.userByEmail, s.userByEmailEr
}

func (s *stubAuthStore) GetUserByID(_ context.Context, _ uuid.UUID) (authdb.User, error) {
	return s.userByID, s.userByIDErr
}

func (s *stubAuthStore) UpdateUserDisplayName(_ context.Context, id uuid.UUID, displayName string) (authdb.User, error) {
	s.updatedName = displayName
	u := s.userByID
	u.ID = id
	u.DisplayName = displayName
	u.UpdatedAt = time.Now().UTC()
	return u, nil
}

func (s *stubAuthStore) CreateRefreshToken(_ context.Context, params *authdb.CreateRefreshTokenParams) error {
	s.createdToken = params
	return nil
}

func (s *stubAuthStore) RevokeRefreshTokenByHash(_ context.Context, tokenHash string) error {
	s.revokedHash = tokenHash
	return nil
}

func (s *stubAuthStore) RotateRefreshToken(
	_ context.Context,
	_ string,
	_ uuid.UUID,
	_ string,
	_ time.Time,
	_ SessionMetadata,
	_ time.Time,
) (RotateOutcome, error) {
	return s.rotateOutcome, s.rotateErr
}

func (s *stubAuthStore) DeleteExpiredRefreshTokens(_ context.Context) (int64, error) {
	return 0, nil
}

func newUnitAuthService(t *testing.T, store Store) (*Service, *security.JWTManager) {
	t.Helper()
	cfg := config.AuthConfig{
		JWTSecret:       "unit-test-jwt-secret-at-least-32-bytes-long",
		JWTIssuer:       "tianshu",
		AccessTokenTTL:  15 * time.Minute,
		RefreshTokenTTL: 24 * time.Hour,
	}
	jwtMgr, err := security.NewJWTManager(cfg.JWTSecret, cfg.JWTIssuer, cfg.AccessTokenTTL)
	if err != nil {
		t.Fatalf("NewJWTManager: %v", err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewService(store, jwtMgr, cfg, log), jwtMgr
}

func TestServiceRegisterNormalizesAndHashes(t *testing.T) {
	store := &stubAuthStore{}
	svc, jwtMgr := newUnitAuthService(t, store)

	res, err := svc.Register(context.Background(), RegisterRequest{
		Email:       "  Alice@Example.COM ",
		Password:    "MyS3cretPass!",
		DisplayName: "  Alice  ",
	}, SessionMetadata{UserAgent: "test-agent", IPAddress: "127.0.0.1"})
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}

	if store.createdUser == nil || store.createdToken == nil {
		t.Fatal("expected user and refresh token to be persisted")
	}
	if store.createdUser.Email != "alice@example.com" {
		t.Fatalf("expected lowercased trimmed email, got %q", store.createdUser.Email)
	}
	if store.createdUser.DisplayName != "Alice" {
		t.Fatalf("expected trimmed display_name, got %q", store.createdUser.DisplayName)
	}
	if store.createdUser.PasswordHash == "MyS3cretPass!" {
		t.Fatal("password must never be stored in plaintext")
	}
	if store.createdToken.TokenHash == res.RefreshToken || store.createdToken.TokenHash != security.HashToken(res.RefreshToken) {
		t.Fatal("refresh token must be stored as SHA-256 hash")
	}

	claims, err := jwtMgr.ParseAccessToken(res.Response.AccessToken)
	if err != nil || claims.UserID != res.Response.User.ID || claims.Role != RoleUser {
		t.Fatalf("invalid issued access token: err=%v claims=%+v", err, claims)
	}
}

func TestServiceLoginCredentialsMapping(t *testing.T) {
	// Missing user maps to 401 AUTH_INVALID_CREDENTIALS (never leaks 404).
	notFoundStore := &stubAuthStore{userByEmailEr: apperr.NotFound("", "missing")}
	svc, _ := newUnitAuthService(t, notFoundStore)
	_, err := svc.Login(context.Background(), LoginRequest{Email: "no@example.com", Password: "pw"}, SessionMetadata{})
	appErr, ok := apperr.As(err)
	if !ok || appErr.HTTPStatus != http.StatusUnauthorized || appErr.Code != CodeInvalidCredentials {
		t.Fatalf("expected 401 AUTH_INVALID_CREDENTIALS for unknown user, got %v", err)
	}

	// Wrong password returns 401 AUTH_INVALID_CREDENTIALS.
	pwHash, _ := security.HashPassword("CorrectPass!1")
	uid, _ := security.NewID()
	store := &stubAuthStore{
		userByEmail: authdb.User{
			ID:           uid,
			Email:        "bob@example.com",
			PasswordHash: pwHash,
			DisplayName:  "Bob",
			Role:         RoleUser,
		},
	}
	svc, _ = newUnitAuthService(t, store)

	_, err = svc.Login(context.Background(), LoginRequest{Email: "bob@example.com", Password: "WrongPassword"}, SessionMetadata{})
	appErr, ok = apperr.As(err)
	if !ok || appErr.Code != CodeInvalidCredentials {
		t.Fatalf("expected AUTH_INVALID_CREDENTIALS for wrong password, got %v", err)
	}

	// Valid password succeeds and hashes refresh token.
	res, err := svc.Login(context.Background(), LoginRequest{Email: "BOB@example.com", Password: "CorrectPass!1"}, SessionMetadata{})
	if err != nil {
		t.Fatalf("Login failed: %v", err)
	}
	if res.Response.AccessToken == "" || store.createdToken == nil {
		t.Fatalf("expected token issuance on valid login: %+v", res)
	}
}

func TestServiceRefreshBranchesAndLogout(t *testing.T) {
	store := &stubAuthStore{}
	svc, _ := newUnitAuthService(t, store)

	// Empty refresh token -> AUTH_REFRESH_INVALID.
	if _, err := svc.Refresh(context.Background(), "   ", SessionMetadata{}); err == nil {
		t.Fatal("expected error for empty refresh token")
	}

	// Reuse detected -> AUTH_REFRESH_REUSED.
	store.rotateOutcome = RotateOutcome{ReuseDetected: true}
	_, err := svc.Refresh(context.Background(), "raw-token", SessionMetadata{})
	appErr, ok := apperr.As(err)
	if !ok || appErr.Code != CodeRefreshReused {
		t.Fatalf("expected AUTH_REFRESH_REUSED, got %v", err)
	}

	// Expired token -> AUTH_REFRESH_INVALID.
	store.rotateOutcome = RotateOutcome{Expired: true}
	_, err = svc.Refresh(context.Background(), "raw-token", SessionMetadata{})
	appErr, ok = apperr.As(err)
	if !ok || appErr.Code != CodeRefreshInvalid {
		t.Fatalf("expected AUTH_REFRESH_INVALID, got %v", err)
	}

	// Logout with empty token is a no-op; non-empty hashes before revoking.
	if err := svc.Logout(context.Background(), ""); err != nil {
		t.Fatalf("empty logout failed: %v", err)
	}
	if store.revokedHash != "" {
		t.Fatalf("expected no revoke call for empty token, got %q", store.revokedHash)
	}
	if err := svc.Logout(context.Background(), "my-raw-refresh"); err != nil {
		t.Fatalf("logout failed: %v", err)
	}
	if store.revokedHash != security.HashToken("my-raw-refresh") {
		t.Fatalf("expected hashed token revoke, got %q", store.revokedHash)
	}
}
