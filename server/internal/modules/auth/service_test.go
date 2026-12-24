package auth

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/auth/internal/authdb"
	"tianshu/server/internal/modules/auth/oauthp"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/config"
	"tianshu/server/internal/platform/security"
)

type stubAuthStore struct {
	createdUser     *authdb.CreateUserParams
	createdIdentity *authdb.CreateUserIdentityParams
	createdToken    *authdb.CreateRefreshTokenParams
	oauthUser       authdb.User
	oauthUserErr    error
	superAdminCount int64
	userByEmail     authdb.User
	userByEmailEr   error
	userByID        authdb.User
	userByIDErr     error
	rotateOutcome   RotateOutcome
	rotateErr       error
	roleReadErr     error
	revokedHash     string
	revokedUserID   uuid.UUID
	revokedFamilyID uuid.UUID
	revokeRows      int64
	keptFamilyID    uuid.UUID
	activeSessions  []authdb.ListActiveRefreshTokensByUserRow
	currentFamilyID uuid.UUID
	updatedName     string
	updatedPass     string
	prevAvatarID    *uuid.UUID
	updateAvatarErr error
	loginFailures   map[string]int
	loginLocked     map[string]bool
}

func (s *stubAuthStore) CreateUserWithIdentityAndRefreshToken(
	_ context.Context,
	userParams *authdb.CreateUserParams,
	identityParams *authdb.CreateUserIdentityParams,
	tokenParams *authdb.CreateRefreshTokenParams,
) (authdb.User, error) {
	s.createdUser = userParams
	s.createdIdentity = identityParams
	s.createdToken = tokenParams
	now := time.Now().UTC()
	return authdb.User{
		ID:           userParams.ID,
		Email:        userParams.Email,
		PasswordHash: userParams.PasswordHash,
		DisplayName:  userParams.DisplayName,
		Status:       "active",
		CreatedAt:    now,
		UpdatedAt:    now,
	}, nil
}

func (s *stubAuthStore) GetUserByOAuthIdentity(_ context.Context, _, _ string) (authdb.User, error) {
	return s.oauthUser, s.oauthUserErr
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

func (s *stubAuthStore) UpdateUserAvatar(_ context.Context, id uuid.UUID, avatarFileID *uuid.UUID) (authdb.User, *uuid.UUID, error) {
	if s.updateAvatarErr != nil {
		return authdb.User{}, nil, s.updateAvatarErr
	}
	prev := s.prevAvatarID
	if prev == nil {
		prev = s.userByID.AvatarFileID
	}
	u := s.userByID
	u.ID = id
	u.AvatarFileID = avatarFileID
	u.UpdatedAt = time.Now().UTC()
	s.userByID = u
	s.prevAvatarID = avatarFileID
	return u, prev, nil
}

func (s *stubAuthStore) UpdateUserPasswordAndRevokeTokens(_ context.Context, id uuid.UUID, passwordHash string) error {
	s.updatedPass = passwordHash
	s.revokedUserID = id
	return nil
}

func (s *stubAuthStore) CreateRefreshToken(_ context.Context, params *authdb.CreateRefreshTokenParams) error {
	s.createdToken = params
	return nil
}

func (s *stubAuthStore) RevokeRefreshTokenFamilyByHash(_ context.Context, tokenHash string) error {
	s.revokedHash = tokenHash
	return nil
}

func (s *stubAuthStore) RevokeRefreshTokensByUser(_ context.Context, userID uuid.UUID) error {
	s.revokedUserID = userID
	return nil
}

func (s *stubAuthStore) ListActiveRefreshTokensByUser(_ context.Context, _ uuid.UUID) ([]authdb.ListActiveRefreshTokensByUserRow, error) {
	return s.activeSessions, nil
}

func (s *stubAuthStore) GetActiveRefreshTokenFamilyByHash(_ context.Context, _ uuid.UUID, _ string) (uuid.UUID, error) {
	return s.currentFamilyID, nil
}

func (s *stubAuthStore) RevokeRefreshTokenFamilyByUser(_ context.Context, familyID, userID uuid.UUID) (int64, error) {
	s.revokedFamilyID = familyID
	s.revokedUserID = userID
	return s.revokeRows, nil
}

func (s *stubAuthStore) RevokeOtherRefreshTokensByUser(_ context.Context, userID, keepFamilyID uuid.UUID) error {
	s.revokedUserID = userID
	s.keptFamilyID = keepFamilyID
	return nil
}

func (s *stubAuthStore) RotateRefreshToken(
	_ context.Context,
	_ string,
	_ uuid.UUID,
	_ string,
	_ time.Time,
	_ SessionMetadata,
	prepare func(*authdb.User, userResponseStore) error,
) (RotateOutcome, error) {
	outcome := s.rotateOutcome
	if s.rotateErr != nil || outcome.Expired || outcome.ReuseDetected || outcome.Stale {
		return outcome, s.rotateErr
	}
	return outcome, prepare(&s.userByID, s)
}

func (s *stubAuthStore) DeleteExpiredRefreshTokens(_ context.Context) (int64, error) {
	return 0, nil
}

func (s *stubAuthStore) IsSystemSetupComplete(_ context.Context) (bool, error) {
	return s.superAdminCount > 0, nil
}

func (s *stubAuthStore) GetAuthzCacheVersion(_ context.Context) (int64, error) {
	return 0, nil
}

func (s *stubAuthStore) IsUserActive(_ context.Context, _ uuid.UUID) (bool, error) {
	return true, nil
}

func (s *stubAuthStore) BumpAuthzCacheVersion(_ context.Context) error {
	return nil
}

func (s *stubAuthStore) IsLoginGuardLocked(_ context.Context, keyHash string) (bool, error) {
	return s.loginLocked[keyHash], nil
}

func (s *stubAuthStore) RecordLoginGuardFailure(_ context.Context, keyHash string, policy LoginGuardPolicy, _ time.Duration) error {
	if s.loginFailures == nil {
		s.loginFailures = make(map[string]int)
		s.loginLocked = make(map[string]bool)
	}
	s.loginFailures[keyHash]++
	if s.loginFailures[keyHash] >= policy.MaxAttempts {
		s.loginLocked[keyHash] = true
	}
	return nil
}

func (s *stubAuthStore) ResetLoginGuardFailures(_ context.Context, keyHash string) error {
	delete(s.loginFailures, keyHash)
	delete(s.loginLocked, keyHash)
	return nil
}

func (s *stubAuthStore) DeleteStaleLoginGuardFailures(_ context.Context, _ time.Time) (int64, error) {
	return 0, nil
}

func (s *stubAuthStore) ListUserRoleCodes(_ context.Context, _ uuid.UUID) ([]string, error) {
	return []string{}, s.roleReadErr
}

func (s *stubAuthStore) ListUserPermissions(_ context.Context, _ uuid.UUID) ([]authdb.ListUserPermissionsRow, error) {
	return []authdb.ListUserPermissionsRow{}, nil
}

func (s *stubAuthStore) ListAllActivePermissions(_ context.Context) ([]authdb.ListAllActivePermissionsRow, error) {
	return []authdb.ListAllActivePermissionsRow{}, nil
}

func (s *stubAuthStore) CreateSuperAdmin(_ context.Context, _ *authdb.CreateUserParams) (authdb.User, error) {
	return authdb.User{}, nil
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
	if store.createdUser.PasswordHash == nil || *store.createdUser.PasswordHash == "MyS3cretPass!" {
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
	pwHash, _ := security.HashPasswordContext(t.Context(), "CorrectPass!1")
	uid, _ := security.NewID()
	store := &stubAuthStore{
		userByEmail: authdb.User{
			ID:           uid,
			Email:        "bob@example.com",
			PasswordHash: &pwHash,
			DisplayName:  "Bob",
			Status:       "active",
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

func TestServiceLoginUnknownUserRunsDummyHash(t *testing.T) {
	store := &stubAuthStore{userByEmailEr: apperr.NotFound("", "missing")}
	svc, _ := newUnitAuthService(t, store)

	start := time.Now()
	_, err := svc.Login(context.Background(), LoginRequest{Email: "ghost@example.com", Password: "AnyPassword!1"}, SessionMetadata{})
	elapsed := time.Since(start)

	appErr, ok := apperr.As(err)
	if !ok || appErr.HTTPStatus != http.StatusUnauthorized || appErr.Code != CodeInvalidCredentials {
		t.Fatalf("expected 401 AUTH_INVALID_CREDENTIALS for unknown user, got %v", err)
	}
	// A full argon2id verification with the configured parameters (64 MiB, t=3)
	// cannot finish in under a millisecond; this catches a skipped dummy verify.
	if elapsed < time.Millisecond {
		t.Fatalf("unknown-user login returned in %v; dummy argon2id verification was skipped", elapsed)
	}
}

func TestServiceLoginCancelledContextDoesNotReportInvalidCredentials(t *testing.T) {
	pwHash, err := security.HashPasswordContext(t.Context(), "CorrectPass!1")
	if err != nil {
		t.Fatalf("HashPasswordContext: %v", err)
	}
	uid, _ := security.NewID()
	store := &stubAuthStore{
		userByEmail: authdb.User{
			ID:           uid,
			Email:        "bob@example.com",
			PasswordHash: &pwHash,
			DisplayName:  "Bob",
			Status:       "active",
		},
	}
	svc, _ := newUnitAuthService(t, store)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = svc.Login(ctx, LoginRequest{Email: "bob@example.com", Password: "CorrectPass!1"}, SessionMetadata{})
	appErr, ok := apperr.As(err)
	if !ok || appErr.Code == CodeInvalidCredentials || appErr.HTTPStatus == http.StatusUnauthorized {
		t.Fatalf("cancelled Login must not return 401 invalid credentials, got %v", err)
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected wrapped context.Canceled, got %v", err)
	}
}

func TestServiceLoginBackoffAfterRepeatedFailures(t *testing.T) {
	store := &stubAuthStore{userByEmailEr: apperr.NotFound("", "missing")}
	svc, _ := newUnitAuthService(t, store)

	metaSameIP := SessionMetadata{IPAddress: "198.51.100.7"}
	for i := range loginGuardThreshold {
		_, err := svc.Login(context.Background(), LoginRequest{Email: "victim@example.com", Password: "bad"}, metaSameIP)
		appErr, ok := apperr.As(err)
		if !ok || appErr.Code != CodeInvalidCredentials {
			t.Fatalf("attempt %d expected AUTH_INVALID_CREDENTIALS, got %v", i+1, err)
		}
	}

	// Next attempt for same (email, IP) is blocked with 429 before running argon2id.
	start := time.Now()
	_, err := svc.Login(context.Background(), LoginRequest{Email: "victim@example.com", Password: "bad"}, metaSameIP)
	elapsed := time.Since(start)
	appErr, ok := apperr.As(err)
	if !ok || appErr.HTTPStatus != http.StatusTooManyRequests || appErr.Code != apperr.CodeRateLimited {
		t.Fatalf("expected 429 RATE_LIMITED after threshold, got %v", err)
	}
	if elapsed > 20*time.Millisecond {
		t.Fatalf("locked login should fail fast without argon2id, took %v", elapsed)
	}

	// Same email from another IP is not locked out.
	_, err = svc.Login(context.Background(), LoginRequest{Email: "victim@example.com", Password: "bad"}, SessionMetadata{IPAddress: "203.0.113.8"})
	appErr, ok = apperr.As(err)
	if !ok || appErr.Code != CodeInvalidCredentials {
		t.Fatalf("expected different IP to receive normal 401, got %v", err)
	}
}

func TestServiceDisplayNameWhitespaceValidation(t *testing.T) {
	store := &stubAuthStore{}
	svc, _ := newUnitAuthService(t, store)

	// Register with whitespace-only display_name -> 422 VALIDATION_FAILED + details, nothing persisted.
	_, err := svc.Register(context.Background(), RegisterRequest{
		Email:       "blank@example.com",
		Password:    "MyS3cretPass!",
		DisplayName: "   \t ",
	}, SessionMetadata{})
	appErr, ok := apperr.As(err)
	if !ok || appErr.HTTPStatus != http.StatusUnprocessableEntity || appErr.Code != apperr.CodeValidationFailed {
		t.Fatalf("expected 422 VALIDATION_FAILED on blank display_name, got %v", err)
	}
	if len(appErr.Details) != 1 || appErr.Details[0].Field != "display_name" || appErr.Details[0].Tag != "required" {
		t.Fatalf("unexpected validation details: %+v", appErr.Details)
	}
	if store.createdUser != nil {
		t.Fatal("register with blank display_name must not persist a user")
	}

	// UpdateMe with whitespace-only display_name -> 422 and repo untouched.
	uid, _ := security.NewID()
	store.userByID = authdb.User{ID: uid, Email: "blank@example.com", DisplayName: "Blank", Status: "active"}
	_, err = svc.UpdateMe(context.Background(), uid, UpdateMeRequest{DisplayName: "  \n "})
	appErr, ok = apperr.As(err)
	if !ok || appErr.HTTPStatus != http.StatusUnprocessableEntity || appErr.Code != apperr.CodeValidationFailed {
		t.Fatalf("expected 422 VALIDATION_FAILED on blank display_name update, got %v", err)
	}
	if len(appErr.Details) != 1 || appErr.Details[0].Field != "display_name" || appErr.Details[0].Tag != "required" {
		t.Fatalf("unexpected validation details: %+v", appErr.Details)
	}
	if store.updatedName != "" {
		t.Fatalf("UpdateMe with blank display_name must not call repo, got %q", store.updatedName)
	}

	// Valid display_name is trimmed and persisted.
	user, err := svc.UpdateMe(context.Background(), uid, UpdateMeRequest{DisplayName: "  Blank Updated  "})
	if err != nil {
		t.Fatalf("UpdateMe failed: %v", err)
	}
	if store.updatedName != "Blank Updated" || user.DisplayName != "Blank Updated" {
		t.Fatalf("expected trimmed display_name, store=%q response=%q", store.updatedName, user.DisplayName)
	}
}

type stubReuseNotifier struct {
	userID uuid.UUID
	ip     string
	ua     string
	calls  int
}

func (n *stubReuseNotifier) NotifyRefreshTokenReuse(_ context.Context, userID uuid.UUID, ip, ua string) {
	n.userID = userID
	n.ip = ip
	n.ua = ua
	n.calls++
}

func TestServiceRefreshBranchesAndLogout(t *testing.T) {
	store := &stubAuthStore{}
	svc, _ := newUnitAuthService(t, store)
	notifier := &stubReuseNotifier{}
	svc.WithRefreshReuseNotifier(notifier)

	// Empty refresh token -> AUTH_REFRESH_INVALID.
	if _, err := svc.Refresh(context.Background(), "   ", SessionMetadata{}); err == nil {
		t.Fatal("expected error for empty refresh token")
	}

	// Stale (concurrent rotation within grace window) -> AUTH_REFRESH_STALE.
	store.rotateOutcome = RotateOutcome{Stale: true}
	_, err := svc.Refresh(context.Background(), "raw-token", SessionMetadata{})
	appErr, ok := apperr.As(err)
	if !ok || appErr.HTTPStatus != http.StatusUnauthorized || appErr.Code != CodeRefreshStale {
		t.Fatalf("expected 401 AUTH_REFRESH_STALE, got %v", err)
	}

	// Reuse detected -> AUTH_REFRESH_REUSED and invokes security notifier.
	reusedUserID := uuid.New()
	store.rotateOutcome = RotateOutcome{UserID: reusedUserID, ReuseDetected: true}
	_, err = svc.Refresh(context.Background(), "raw-token", SessionMetadata{IPAddress: "203.0.113.5", UserAgent: "TestAgent/1.0"})
	appErr, ok = apperr.As(err)
	if !ok || appErr.Code != CodeRefreshReused {
		t.Fatalf("expected AUTH_REFRESH_REUSED, got %v", err)
	}
	if notifier.calls != 1 || notifier.userID != reusedUserID || notifier.ip != "203.0.113.5" || notifier.ua != "TestAgent/1.0" {
		t.Fatalf("expected reuse notifier called with user %s, got %+v", reusedUserID, notifier)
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

	// Disabled user must be rejected on GetMe even with a valid Access JWT.
	store.userByID = authdb.User{ID: uuid.New(), Status: "disabled"}
	if _, err := svc.GetMe(context.Background(), store.userByID.ID); err == nil {
		t.Fatal("expected GetMe to reject disabled user")
	}
}

func TestServiceChangePassword(t *testing.T) {
	pwHash, err := security.HashPasswordContext(t.Context(), "CurrentPass!1")
	if err != nil {
		t.Fatalf("HashPasswordContext: %v", err)
	}
	uid, err := security.NewID()
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}

	store := &stubAuthStore{
		userByID: authdb.User{
			ID:           uid,
			Email:        "alice@example.com",
			PasswordHash: &pwHash,
			DisplayName:  "Alice",
			Status:       "active",
		},
	}
	svc, _ := newUnitAuthService(t, store)

	// Wrong current password -> 400 AUTH_INVALID_CURRENT_PASSWORD, no DB update.
	err = svc.ChangePassword(context.Background(), uid, ChangePasswordRequest{
		CurrentPassword: "WrongPassword!1",
		NewPassword:     "NewStrongPass!1",
	})
	appErr, ok := apperr.As(err)
	if !ok || appErr.HTTPStatus != http.StatusBadRequest || appErr.Code != CodeInvalidCurrentPassword {
		t.Fatalf("expected 400 %s, got %v", CodeInvalidCurrentPassword, err)
	}
	if store.updatedPass != "" {
		t.Fatal("wrong current password must not update password hash")
	}

	// Identical new password -> 400 AUTH_PASSWORD_UNCHANGED.
	err = svc.ChangePassword(context.Background(), uid, ChangePasswordRequest{
		CurrentPassword: "CurrentPass!1",
		NewPassword:     "CurrentPass!1",
	})
	appErr, ok = apperr.As(err)
	if !ok || appErr.HTTPStatus != http.StatusBadRequest || appErr.Code != CodePasswordUnchanged {
		t.Fatalf("expected 400 %s, got %v", CodePasswordUnchanged, err)
	}

	// Valid change updates password hash and revokes all refresh tokens for uid.
	err = svc.ChangePassword(context.Background(), uid, ChangePasswordRequest{
		CurrentPassword: "CurrentPass!1",
		NewPassword:     "BrandNewPass!2",
	})
	if err != nil {
		t.Fatalf("ChangePassword failed: %v", err)
	}
	if store.revokedUserID != uid {
		t.Fatalf("expected refresh tokens revoked for %s, got %s", uid, store.revokedUserID)
	}
	valid, err := security.VerifyPasswordContext(t.Context(), "BrandNewPass!2", store.updatedPass)
	if err != nil || !valid {
		t.Fatalf("stored hash does not verify new password: valid=%v err=%v", valid, err)
	}

	// Disabled user -> 401 AUTH_TOKEN_INVALID.
	store.userByID.Status = "disabled"
	err = svc.ChangePassword(context.Background(), uid, ChangePasswordRequest{
		CurrentPassword: "CurrentPass!1",
		NewPassword:     "BrandNewPass!2",
	})
	appErr, ok = apperr.As(err)
	if !ok || appErr.HTTPStatus != http.StatusUnauthorized || appErr.Code != CodeTokenInvalid {
		t.Fatalf("expected 401 %s for disabled user, got %v", CodeTokenInvalid, err)
	}
}

func TestServiceSessions(t *testing.T) {
	uid := uuid.New()
	fam1 := uuid.New()
	fam2 := uuid.New()
	now := time.Now().UTC()

	store := &stubAuthStore{
		currentFamilyID: fam1,
		activeSessions: []authdb.ListActiveRefreshTokensByUserRow{
			{
				ID:        uuid.New(),
				FamilyID:  fam1,
				UserAgent: "Chrome/130",
				IpAddress: "127.0.0.1",
				CreatedAt: now,
				ExpiresAt: now.Add(24 * time.Hour),
			},
			// Duplicate family row should be deduplicated cleanly.
			{
				ID:        uuid.New(),
				FamilyID:  fam1,
				UserAgent: "Chrome/129",
				IpAddress: "127.0.0.1",
				CreatedAt: now.Add(-time.Minute),
				ExpiresAt: now.Add(24 * time.Hour),
			},
			{
				ID:        uuid.New(),
				FamilyID:  fam2,
				UserAgent: "Safari/18",
				IpAddress: "10.0.0.2",
				CreatedAt: now.Add(-time.Hour),
				ExpiresAt: now.Add(23 * time.Hour),
			},
		},
	}
	svc, _ := newUnitAuthService(t, store)

	// ListSessions marks matching family as current and deduplicates rows.
	list, err := svc.ListSessions(context.Background(), uid, "raw-cookie")
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 deduplicated sessions, got %d", len(list))
	}
	if list[0].ID != fam1 || !list[0].IsCurrent {
		t.Fatalf("expected first session to be current (%s), got %+v", fam1, list[0])
	}
	if list[1].ID != fam2 || list[1].IsCurrent {
		t.Fatalf("expected second session to be non-current (%s), got %+v", fam2, list[1])
	}

	// RevokeSession when rows == 0 returns 404 AUTH_SESSION_NOT_FOUND.
	store.revokeRows = 0
	_, err = svc.RevokeSession(context.Background(), uid, uuid.New(), "raw-cookie")
	appErr, ok := apperr.As(err)
	if !ok || appErr.HTTPStatus != http.StatusNotFound || appErr.Code != CodeSessionNotFound {
		t.Fatalf("expected 404 %s, got %v", CodeSessionNotFound, err)
	}

	// RevokeSession for current family returns revokedCurrent=true.
	store.revokeRows = 1
	revokedCurrent, err := svc.RevokeSession(context.Background(), uid, fam1, "raw-cookie")
	if err != nil {
		t.Fatalf("RevokeSession current: %v", err)
	}
	if !revokedCurrent {
		t.Fatal("expected revokedCurrent=true when revoking current family")
	}

	// RevokeSession for another family returns revokedCurrent=false.
	revokedCurrent, err = svc.RevokeSession(context.Background(), uid, fam2, "raw-cookie")
	if err != nil {
		t.Fatalf("RevokeSession other: %v", err)
	}
	if revokedCurrent {
		t.Fatal("expected revokedCurrent=false when revoking non-current family")
	}

	// RevokeOtherSessions requires an active current refresh token.
	if err := svc.RevokeOtherSessions(context.Background(), uid, ""); err == nil {
		t.Fatal("expected error when rawRefresh is empty")
	}
	if err := svc.RevokeOtherSessions(context.Background(), uid, "raw-cookie"); err != nil {
		t.Fatalf("RevokeOtherSessions: %v", err)
	}
	if store.keptFamilyID != fam1 || store.revokedUserID != uid {
		t.Fatalf("expected keep=%s user=%s, got keep=%s user=%s", fam1, uid, store.keptFamilyID, store.revokedUserID)
	}
}

type stubPolicyReader struct {
	registrationEnabled bool
	registrationErr     error
	passwordMinLength   int
	passwordMinErr      error
	passwordPolicy      security.PasswordPolicy
	allowedEmailDomains []string
	loginGuardPolicy    LoginGuardPolicy
	refreshTTL          time.Duration
	sessionTTLDisplay   string
}

func (p stubPolicyReader) RegistrationEnabled(_ context.Context) (bool, error) {
	return p.registrationEnabled, p.registrationErr
}

func (p stubPolicyReader) PasswordMinLength(_ context.Context) (int, error) {
	return p.passwordMinLength, p.passwordMinErr
}

func (p stubPolicyReader) PasswordPolicy(_ context.Context) (security.PasswordPolicy, error) {
	if p.passwordMinErr != nil {
		return security.PasswordPolicy{}, p.passwordMinErr
	}
	pol := p.passwordPolicy
	if pol.MinLength == 0 {
		pol.MinLength = p.passwordMinLength
	}
	return pol, nil
}

func (p stubPolicyReader) AllowedEmailDomains(_ context.Context) ([]string, error) {
	return p.allowedEmailDomains, nil
}

func (p stubPolicyReader) LoginGuardPolicy(_ context.Context) LoginGuardPolicy {
	return p.loginGuardPolicy
}

func (p stubPolicyReader) RefreshTokenTTL(_ context.Context) time.Duration {
	return p.refreshTTL
}

func (p stubPolicyReader) SessionTTLDisplay(_ context.Context) string { return p.sessionTTLDisplay }

func TestServicePolicyEnforcement(t *testing.T) {
	store := &stubAuthStore{}
	svc, _ := newUnitAuthService(t, store)
	svc.WithPolicyReader(stubPolicyReader{
		registrationEnabled: false,
		passwordMinLength:   12,
		sessionTTLDisplay:   "14d",
	})

	// Disabled registration blocks signup with 403 AUTH_REGISTRATION_DISABLED.
	_, err := svc.Register(context.Background(), RegisterRequest{
		Email:       "new@example.com",
		Password:    "StrongPass1234!",
		DisplayName: "New User",
	}, SessionMetadata{})
	appErr, ok := apperr.As(err)
	if !ok || appErr.HTTPStatus != http.StatusForbidden || appErr.Code != CodeRegistrationDisabled {
		t.Fatalf("expected 403 %s, got %v", CodeRegistrationDisabled, err)
	}

	// Policy read error must NOT fail-open and allow registration.
	svc.WithPolicyReader(stubPolicyReader{
		registrationEnabled: true,
		registrationErr:     apperr.Internal(errors.New("db unavailable")),
		passwordMinLength:   12,
	})
	if _, regErr := svc.Register(context.Background(), RegisterRequest{
		Email:       "new@example.com",
		Password:    "StrongPass1234!",
		DisplayName: "New User",
	}, SessionMetadata{}); regErr == nil {
		t.Fatal("expected registration to fail closed when policy reader returns an error")
	}

	// Enabled registration enforces configured password minimum length.
	svc.WithPolicyReader(stubPolicyReader{
		registrationEnabled: true,
		passwordMinLength:   12,
		sessionTTLDisplay:   "14d",
	})
	_, err = svc.Register(context.Background(), RegisterRequest{
		Email:       "new@example.com",
		Password:    "short123",
		DisplayName: "New User",
	}, SessionMetadata{})
	appErr, ok = apperr.As(err)
	if !ok || appErr.HTTPStatus != http.StatusUnprocessableEntity || appErr.Code != apperr.CodeValidationFailed {
		t.Fatalf("expected 422 VALIDATION_FAILED for short password, got %v", err)
	}
	if len(appErr.Details) != 1 || appErr.Details[0].Param != "12" {
		t.Fatalf("expected min=12 detail, got %+v", appErr.Details)
	}

	// ChangePassword rejects too-short new_password before running argon2id verification.
	uid, _ := security.NewID()
	store.userByID = authdb.User{ID: uid, Email: "u@example.com", DisplayName: "User", Status: "active"}
	if chErr := svc.ChangePassword(context.Background(), uid, ChangePasswordRequest{
		CurrentPassword: "OldPassword!1",
		NewPassword:     "short123",
	}); chErr == nil {
		t.Fatal("expected ChangePassword to reject password shorter than policy minimum")
	}

	// GetMe exposes session_ttl_display from runtime policy.
	me, err := svc.GetMe(context.Background(), uid)
	if err != nil {
		t.Fatalf("GetMe: %v", err)
	}
	if me.SessionTTLDisplay != "14d" {
		t.Fatalf("expected session_ttl_display='14d', got %q", me.SessionTTLDisplay)
	}
}

func TestServiceExtendedSecurityPolicies(t *testing.T) {
	store := &stubAuthStore{}
	svc, _ := newUnitAuthService(t, store)
	svc.WithPolicyReader(stubPolicyReader{
		registrationEnabled: true,
		passwordMinLength:   8,
		passwordPolicy: security.PasswordPolicy{
			MinLength:        10,
			RequireUppercase: true,
			RequireDigit:     true,
			RequireSymbol:    true,
		},
		allowedEmailDomains: []string{"corp.com"},
		loginGuardPolicy: LoginGuardPolicy{
			MaxAttempts: 3,
			BaseDelay:   30 * time.Second,
			MaxDelay:    2 * time.Minute,
		},
		refreshTTL: 12 * time.Hour,
	})

	// Password complexity blocks weak passwords.
	_, err := svc.Register(context.Background(), RegisterRequest{
		Email:       "alice@corp.com",
		Password:    "alllowercase",
		DisplayName: "Alice",
	}, SessionMetadata{})
	if appErr, ok := apperr.As(err); !ok || appErr.Code != apperr.CodeValidationFailed {
		t.Fatalf("expected VALIDATION_FAILED for missing complexity, got %v", err)
	}

	// Email allowlist blocks non-approved domains on password registration.
	_, err = svc.Register(context.Background(), RegisterRequest{
		Email:       "alice@outside.org",
		Password:    "Strong!1234",
		DisplayName: "Alice",
	}, SessionMetadata{})
	if appErr, ok := apperr.As(err); !ok || appErr.Code != CodeEmailDomainNotAllowed {
		t.Fatalf("expected AUTH_EMAIL_DOMAIN_NOT_ALLOWED, got %v", err)
	}

	// Valid registration succeeds and carries dynamic RefreshTTL.
	res, err := svc.Register(context.Background(), RegisterRequest{
		Email:       "alice@CORP.com",
		Password:    "Strong!1234",
		DisplayName: "Alice",
	}, SessionMetadata{})
	if err != nil {
		t.Fatalf("Register valid failed: %v", err)
	}
	if res.RefreshTTL != 12*time.Hour {
		t.Fatalf("expected dynamic RefreshTTL=12h, got %v", res.RefreshTTL)
	}

	// Dynamic login guard threshold (3) locks out on the 4th attempt.
	meta := SessionMetadata{IPAddress: "198.51.100.7"}
	for range 3 {
		_, _ = svc.Login(context.Background(), LoginRequest{Email: "no@corp.com", Password: "wrong"}, meta)
	}
	_, err = svc.Login(context.Background(), LoginRequest{Email: "no@corp.com", Password: "wrong"}, meta)
	if appErr, ok := apperr.As(err); !ok || appErr.HTTPStatus != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after 3 dynamic threshold failures, got %v", err)
	}

	// OAuth first-time registration respects the email domain allowlist.
	oauthStore := &stubAuthStore{
		superAdminCount: 1,
		oauthUserErr:    apperr.NotFound(apperr.CodeNotFound, "not found"),
		userByEmailEr:   apperr.NotFound(apperr.CodeNotFound, "not found"),
	}
	oauthSvc, _ := newUnitAuthService(t, oauthStore)
	oauthSvc.WithPolicyReader(stubPolicyReader{
		registrationEnabled: true,
		passwordMinLength:   8,
		allowedEmailDomains: []string{"corp.com"},
		refreshTTL:          12 * time.Hour,
	})
	_, err = oauthSvc.CompleteOAuthLogin(context.Background(), oauthp.Identity{
		Provider:      "github",
		Subject:       "sub-new-outside",
		Email:         "new@outside.org",
		EmailVerified: true,
		DisplayName:   "Outside User",
	}, SessionMetadata{})
	if appErr, ok := apperr.As(err); !ok || appErr.Code != CodeEmailDomainNotAllowed {
		t.Fatalf("expected AUTH_EMAIL_DOMAIN_NOT_ALLOWED for new OAuth user, got %v", err)
	}

	// Existing OAuth users bypass the allowlist so domain tightening never locks them out.
	existingID := uuid.New()
	oauthStore.oauthUserErr = nil
	oauthStore.oauthUser = authdb.User{
		ID:          existingID,
		Email:       "legacy@outside.org",
		DisplayName: "Legacy User",
		Status:      "active",
	}
	oauthRes, err := oauthSvc.CompleteOAuthLogin(context.Background(), oauthp.Identity{
		Provider:      "github",
		Subject:       "sub-existing-outside",
		Email:         "legacy@outside.org",
		EmailVerified: true,
		DisplayName:   "Legacy User",
	}, SessionMetadata{})
	if err != nil {
		t.Fatalf("expected existing OAuth user to sign in, got %v", err)
	}
	if oauthRes.RefreshTTL != 12*time.Hour {
		t.Fatalf("expected dynamic RefreshTTL=12h for existing OAuth user, got %v", oauthRes.RefreshTTL)
	}
}

type stubAvatarManager struct {
	maxBytes    int64
	uploadedID  uuid.UUID
	uploadErr   error
	uploadCalls int
	softDeleted []uuid.UUID
}

func (m *stubAvatarManager) UploadAvatar(_ context.Context, _ uuid.UUID, _ string, r io.Reader) (uuid.UUID, error) {
	m.uploadCalls++
	data, err := io.ReadAll(r)
	if err != nil {
		return uuid.Nil, err
	}
	if m.maxBytes > 0 && int64(len(data)) > m.maxBytes {
		return uuid.Nil, apperr.New(http.StatusRequestEntityTooLarge, CodeAvatarTooLarge, "too large")
	}
	if m.uploadErr != nil {
		return uuid.Nil, m.uploadErr
	}
	return m.uploadedID, nil
}

func (m *stubAvatarManager) MaxAvatarBytes(_ context.Context) int64 {
	return m.maxBytes
}

func (m *stubAvatarManager) SoftDeleteAvatar(_ context.Context, fileID uuid.UUID) {
	m.softDeleted = append(m.softDeleted, fileID)
}

func TestServiceAvatarLifecycleAndRollback(t *testing.T) {
	uid := uuid.New()
	oldAvatar := uuid.New()
	concurrentAvatar := uuid.New()
	newAvatar := uuid.New()

	store := &stubAuthStore{
		userByID: authdb.User{
			ID:           uid,
			Email:        "avatar@example.com",
			DisplayName:  "Avatar User",
			Status:       "active",
			AvatarFileID: &oldAvatar,
		},
		// Simulate another request updating avatar_file_id to concurrentAvatar after GetUserByID.
		prevAvatarID: &concurrentAvatar,
	}
	mgr := &stubAvatarManager{maxBytes: 1024, uploadedID: newAvatar}
	svc, _ := newUnitAuthService(t, store)
	svc.WithAvatarManager(mgr)

	resp, err := svc.UpdateAvatar(context.Background(), uid, "me.png", bytes.NewReader([]byte("png")))
	if err != nil {
		t.Fatalf("UpdateAvatar: %v", err)
	}
	if resp.AvatarFileID == nil || *resp.AvatarFileID != newAvatar {
		t.Fatalf("expected AvatarFileID=%s, got %v", newAvatar, resp.AvatarFileID)
	}
	if len(mgr.softDeleted) != 1 || mgr.softDeleted[0] != concurrentAvatar {
		t.Fatalf("expected genuinely replaced avatar %s to be soft-deleted, got %+v", concurrentAvatar, mgr.softDeleted)
	}

	// DB update failure soft-deletes the newly uploaded file instead of leaving an orphan.
	orphanID := uuid.New()
	mgr.uploadedID = orphanID
	mgr.softDeleted = nil
	store.updateAvatarErr = apperr.Internal(errors.New("db write failed"))
	if _, updErr := svc.UpdateAvatar(context.Background(), uid, "orphan.png", bytes.NewReader([]byte("png"))); updErr == nil {
		t.Fatal("expected error when UpdateUserAvatar fails")
	}
	if len(mgr.softDeleted) != 1 || mgr.softDeleted[0] != orphanID {
		t.Fatalf("expected newly uploaded %s to be rolled back, got %+v", orphanID, mgr.softDeleted)
	}

	// DeleteAvatar clears avatar_file_id and soft-deletes the active avatar.
	store.updateAvatarErr = nil
	mgr.softDeleted = nil
	delResp, err := svc.DeleteAvatar(context.Background(), uid)
	if err != nil {
		t.Fatalf("DeleteAvatar: %v", err)
	}
	if delResp.AvatarFileID != nil || delResp.AvatarURL != "" {
		t.Fatalf("expected cleared avatar, got %+v", delResp)
	}
	if len(mgr.softDeleted) != 1 || mgr.softDeleted[0] != newAvatar {
		t.Fatalf("expected active avatar %s to be soft-deleted, got %+v", newAvatar, mgr.softDeleted)
	}
}

func TestServiceDisabledUserCannotMutateProfileOrAvatar(t *testing.T) {
	uid := uuid.New()
	oldAvatar := uuid.New()
	store := &stubAuthStore{
		userByID: authdb.User{
			ID:           uid,
			Email:        "disabled@example.com",
			DisplayName:  "Disabled User",
			Status:       "disabled",
			AvatarFileID: &oldAvatar,
		},
	}
	mgr := &stubAvatarManager{maxBytes: 1024, uploadedID: uuid.New()}
	svc, _ := newUnitAuthService(t, store)
	svc.WithAvatarManager(mgr)

	assertTokenInvalid := func(operation string, err error) {
		t.Helper()
		appErr, ok := apperr.As(err)
		if !ok || appErr.HTTPStatus != http.StatusUnauthorized || appErr.Code != CodeTokenInvalid {
			t.Fatalf("%s: expected 401 %s, got %v", operation, CodeTokenInvalid, err)
		}
	}

	_, err := svc.UpdateMe(context.Background(), uid, UpdateMeRequest{DisplayName: "Updated"})
	assertTokenInvalid("UpdateMe", err)
	if store.updatedName != "" {
		t.Fatalf("disabled user display name was persisted: %q", store.updatedName)
	}

	_, err = svc.UpdateAvatar(context.Background(), uid, "avatar.png", bytes.NewReader([]byte("png")))
	assertTokenInvalid("UpdateAvatar", err)
	if mgr.uploadCalls != 0 {
		t.Fatalf("disabled user avatar was uploaded %d times", mgr.uploadCalls)
	}

	_, err = svc.DeleteAvatar(context.Background(), uid)
	assertTokenInvalid("DeleteAvatar", err)
	if store.userByID.AvatarFileID == nil || *store.userByID.AvatarFileID != oldAvatar {
		t.Fatalf("disabled user avatar was changed: %+v", store.userByID.AvatarFileID)
	}
	if len(mgr.softDeleted) != 0 {
		t.Fatalf("disabled user avatar files were deleted: %+v", mgr.softDeleted)
	}
}

func TestDerivePrimaryRole(t *testing.T) {
	if got := derivePrimaryRole(nil); got != RoleUser {
		t.Fatalf("nil roles = %q, want %q", got, RoleUser)
	}
	if got := derivePrimaryRole([]string{"viewer", "editor"}); got != "editor" {
		t.Fatalf("custom roles = %q, want editor", got)
	}
	if got := derivePrimaryRole([]string{"viewer", "admin"}); got != RoleAdmin {
		t.Fatalf("admin role = %q, want %q", got, RoleAdmin)
	}
	if got := derivePrimaryRole([]string{"admin", "super_admin"}); got != "super_admin" {
		t.Fatalf("super_admin role = %q, want super_admin", got)
	}
}
