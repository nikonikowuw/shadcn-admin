package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/apikey"
	"tianshu/server/internal/modules/auth"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/i18n"
	"tianshu/server/internal/platform/middleware"
	"tianshu/server/internal/platform/security"
)

type stubKeyValidator struct {
	fn func(ctx context.Context, rawKey string) (apikey.ValidatedKey, error)
}

func (s *stubKeyValidator) ValidateRawKey(ctx context.Context, rawKey string) (apikey.ValidatedKey, error) {
	return s.fn(ctx, rawKey)
}

func newMCPTestResponder(t *testing.T) *httpx.Responder {
	t.Helper()
	bundles, err := i18n.DefaultBundles()
	if err != nil {
		t.Fatalf("load default i18n bundles: %v", err)
	}
	authBundles, err := auth.LocaleBundles()
	if err != nil {
		t.Fatalf("load auth i18n bundles: %v", err)
	}
	apikeyBundles, err := apikey.LocaleBundles()
	if err != nil {
		t.Fatalf("load apikey i18n bundles: %v", err)
	}
	bundles = append(bundles, authBundles...)
	bundles = append(bundles, apikeyBundles...)
	cat, err := i18n.NewCatalog(bundles...)
	if err != nil {
		t.Fatalf("build i18n catalog: %v", err)
	}
	return httpx.NewResponder(slog.New(slog.NewTextHandler(io.Discard, nil)), cat)
}

func newMCPTestJWTManager(t *testing.T) *security.JWTManager {
	t.Helper()
	mgr, err := security.NewJWTManager("mcp-test-secret-key-must-be-at-least-32-bytes", "tianshu", 15*time.Minute)
	if err != nil {
		t.Fatalf("NewJWTManager: %v", err)
	}
	return mgr
}

func TestAuthenticateMCPPanicsOnNilDeps(t *testing.T) {
	jwtMgr := newMCPTestJWTManager(t)
	kv := &stubKeyValidator{}
	res := newMCPTestResponder(t)

	for _, tc := range []struct {
		name string
		fn   func()
	}{
		{
			name: "nil jwtMgr",
			fn:   func() { AuthenticateMCP(nil, kv, res) },
		},
		{
			name: "nil keyValidator",
			fn:   func() { AuthenticateMCP(jwtMgr, nil, res) },
		},
		{
			name: "nil responder",
			fn:   func() { AuthenticateMCP(jwtMgr, kv, nil) },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if r := recover(); r == nil {
					t.Fatalf("expected panic for %s", tc.name)
				}
			}()
			tc.fn()
		})
	}
}

func TestAuthenticateMCP(t *testing.T) {
	jwtMgr := newMCPTestJWTManager(t)
	res := newMCPTestResponder(t)
	userID := uuid.New()
	now := time.Now().UTC()

	validJWT, err := jwtMgr.IssueAccessToken(userID, security.RoleAdmin, now)
	if err != nil {
		t.Fatalf("IssueAccessToken: %v", err)
	}
	expiredJWT, err := jwtMgr.IssueAccessToken(userID, security.RoleAdmin, now.Add(-time.Hour))
	if err != nil {
		t.Fatalf("IssueAccessToken expired: %v", err)
	}

	kv := &stubKeyValidator{
		fn: func(_ context.Context, rawKey string) (apikey.ValidatedKey, error) {
			switch rawKey {
			case "sk_valid":
				return apikey.ValidatedKey{
					KeyID:  uuid.New(),
					UserID: userID,
					Scopes: []string{"user:read", "role:read"},
				}, nil
			case "sk_expired":
				return apikey.ValidatedKey{}, apperr.Unauthorized(apikey.CodeExpiredKey, "api key expired")
			default:
				return apikey.ValidatedKey{}, apperr.Unauthorized(apikey.CodeInvalidKey, "invalid api key")
			}
		},
	}

	cases := []struct {
		name           string
		authHeader     string
		acceptLang     string
		wantStatus     int
		wantCode       string
		wantUserID     uuid.UUID
		wantRole       string
		wantScopes     []string
		wantHasScopes  bool
		wantNextCalled bool
	}{
		{
			name:       "missing header",
			wantStatus: http.StatusUnauthorized,
			wantCode:   apperr.CodeUnauthorized,
		},
		{
			name:       "non-bearer scheme",
			authHeader: "Basic dXNlcjpwYXNz",
			wantStatus: http.StatusUnauthorized,
			wantCode:   apperr.CodeUnauthorized,
		},
		{
			name:       "empty bearer token",
			authHeader: "Bearer   ",
			wantStatus: http.StatusUnauthorized,
			wantCode:   apperr.CodeUnauthorized,
		},
		{
			name:           "valid api key",
			authHeader:     "Bearer sk_valid",
			wantStatus:     http.StatusOK,
			wantUserID:     userID,
			wantScopes:     []string{"user:read", "role:read"},
			wantHasScopes:  true,
			wantNextCalled: true,
		},
		{
			name:       "expired api key",
			authHeader: "Bearer sk_expired",
			wantStatus: http.StatusUnauthorized,
			wantCode:   apikey.CodeExpiredKey,
		},
		{
			name:       "invalid api key",
			authHeader: "Bearer sk_unknown",
			wantStatus: http.StatusUnauthorized,
			wantCode:   apikey.CodeInvalidKey,
		},
		{
			name:           "valid jwt",
			authHeader:     "Bearer " + validJWT,
			wantStatus:     http.StatusOK,
			wantUserID:     userID,
			wantRole:       security.RoleAdmin,
			wantHasScopes:  false,
			wantNextCalled: true,
		},
		{
			name:       "expired jwt",
			authHeader: "Bearer " + expiredJWT,
			wantStatus: http.StatusUnauthorized,
			wantCode:   auth.CodeTokenExpired,
		},
		{
			name:       "invalid jwt",
			authHeader: "Bearer not-a-jwt",
			wantStatus: http.StatusUnauthorized,
			wantCode:   auth.CodeTokenInvalid,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var nextCalled bool
			var gotPrincipal security.Principal
			var gotPrincipalOK bool
			var gotScopes []string
			var gotHasScopes bool

			h := middleware.Locale(AuthenticateMCP(jwtMgr, kv, res)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				nextCalled = true
				gotPrincipal, gotPrincipalOK = security.PrincipalFromContext(r.Context())
				gotScopes, gotHasScopes = scopesFromContext(r.Context())
				w.WriteHeader(http.StatusOK)
			})))

			req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
			if tc.authHeader != "" {
				req.Header.Set("Authorization", tc.authHeader)
			}
			if tc.acceptLang != "" {
				req.Header.Set("Accept-Language", tc.acceptLang)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if nextCalled != tc.wantNextCalled {
				t.Fatalf("nextCalled = %v, want %v", nextCalled, tc.wantNextCalled)
			}
			if tc.wantNextCalled {
				if !gotPrincipalOK || gotPrincipal.UserID != tc.wantUserID || gotPrincipal.Role != tc.wantRole {
					t.Fatalf("principal = (%+v, %v), want userID=%s role=%s", gotPrincipal, gotPrincipalOK, tc.wantUserID, tc.wantRole)
				}
				if gotHasScopes != tc.wantHasScopes || !slices.Equal(gotScopes, tc.wantScopes) {
					t.Fatalf("scopes = (%v, %v), want (%v, %v)", gotScopes, gotHasScopes, tc.wantScopes, tc.wantHasScopes)
				}
				return
			}

			var errBody apperr.AppError
			if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil {
				t.Fatalf("decode error body: %v", err)
			}
			if errBody.Code != tc.wantCode {
				t.Fatalf("error code = %q, want %q", errBody.Code, tc.wantCode)
			}
		})
	}
}

func TestCheckToolPermission(t *testing.T) {
	userID := uuid.New()
	baseCtx := security.WithPrincipal(context.Background(), security.Principal{UserID: userID})

	t.Run("missing principal returns unauthorized", func(t *testing.T) {
		err := checkToolPermission(context.Background(), &stubPermChecker{allow: true}, "user:read")
		appErr, ok := apperr.As(err)
		if !ok || appErr.HTTPStatus != http.StatusUnauthorized {
			t.Fatalf("expected 401 AppError, got %v", err)
		}
	})

	t.Run("api key scope mismatch short-circuits before RBAC check", func(t *testing.T) {
		checker := &stubPermChecker{allow: true}
		ctx := withScopes(baseCtx, []string{"role:read"})
		err := checkToolPermission(ctx, checker, "user:read")
		appErr, ok := apperr.As(err)
		if !ok || appErr.HTTPStatus != http.StatusForbidden {
			t.Fatalf("expected 403 AppError, got %v", err)
		}
		if len(checker.checked) != 0 {
			t.Fatalf("expected RBAC checker not to be called when scope rejects, got %v", checker.checked)
		}
	})

	t.Run("empty api key scopes denied", func(t *testing.T) {
		checker := &stubPermChecker{allow: true}
		ctx := withScopes(baseCtx, []string{})
		err := checkToolPermission(ctx, checker, "user:read")
		appErr, ok := apperr.As(err)
		if !ok || appErr.HTTPStatus != http.StatusForbidden {
			t.Fatalf("expected 403 AppError, got %v", err)
		}
	})

	t.Run("wildcard scope still enforces underlying RBAC permission", func(t *testing.T) {
		checker := &stubPermChecker{allow: false}
		ctx := withScopes(baseCtx, []string{"*"})
		err := checkToolPermission(ctx, checker, "user:read")
		appErr, ok := apperr.As(err)
		if !ok || appErr.HTTPStatus != http.StatusForbidden {
			t.Fatalf("expected 403 AppError, got %v", err)
		}
		if len(checker.checked) != 1 || checker.checked[0] != "user:read" {
			t.Fatalf("expected user:read check, got %v", checker.checked)
		}
	})

	t.Run("matching scope and RBAC allowed succeeds", func(t *testing.T) {
		checker := &stubPermChecker{allow: true}
		ctx := withScopes(baseCtx, []string{"user:read"})
		if err := checkToolPermission(ctx, checker, "user:read"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("jwt without scopes allowed when RBAC grants permission", func(t *testing.T) {
		checker := &stubPermChecker{allow: true}
		if err := checkToolPermission(baseCtx, checker, "role:read"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("RBAC checker error propagates", func(t *testing.T) {
		dbErr := apperr.Internal(errors.New("pg connection refused"))
		checker := &stubPermChecker{err: dbErr}
		err := checkToolPermission(baseCtx, checker, "user:read")
		if !errors.Is(err, dbErr) {
			t.Fatalf("expected dbErr, got %v", err)
		}
	})
}
