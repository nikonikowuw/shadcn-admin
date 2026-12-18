package auth_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/auth"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/i18n"
	"tianshu/server/internal/platform/security"
)

func newTestCatalog(t *testing.T) *i18n.Catalog {
	t.Helper()
	platformBundles, err := i18n.DefaultBundles()
	if err != nil {
		t.Fatalf("DefaultBundles: %v", err)
	}
	moduleBundles, err := auth.LocaleBundles()
	if err != nil {
		t.Fatalf("LocaleBundles: %v", err)
	}
	cat, err := i18n.NewCatalog(append(platformBundles, moduleBundles...)...)
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}
	return cat
}

func newTestDeps(t *testing.T) (*security.JWTManager, *httpx.Responder) {
	t.Helper()
	jwtMgr, err := security.NewJWTManager("test-secret-that-is-at-least-32-bytes-long", "tianshu", 15*time.Minute)
	if err != nil {
		t.Fatalf("NewJWTManager: %v", err)
	}
	return jwtMgr, httpx.NewResponder(slog.New(slog.NewTextHandler(io.Discard, nil)), newTestCatalog(t))
}

func TestAuthenticateAndRequireRole(t *testing.T) {
	jwtMgr, res := newTestDeps(t)
	uid, err := security.NewID()
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}

	adminOnly := auth.Authenticate(jwtMgr, res)(
		auth.RequireRole(res, auth.RoleAdmin)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := security.PrincipalFromContext(r.Context())
			if !ok || p.UserID != uid {
				t.Fatalf("unexpected principal: ok=%v p=%+v", ok, p)
			}
			httpx.NoContent(w)
		})),
	)

	// Missing Authorization header -> 401 AUTH_TOKEN_INVALID.
	rec := httptest.NewRecorder()
	adminOnly.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	// Expired token -> 401 AUTH_TOKEN_EXPIRED.
	expired, err := jwtMgr.IssueAccessToken(uid, auth.RoleAdmin, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatalf("IssueAccessToken expired: %v", err)
	}
	expReq := httptest.NewRequest(http.MethodGet, "/admin", nil)
	expReq.Header.Set("Authorization", "Bearer "+expired)
	expReq = expReq.WithContext(i18n.WithLocale(expReq.Context(), i18n.LocaleZhCN))
	expRec := httptest.NewRecorder()
	adminOnly.ServeHTTP(expRec, expReq)
	var expBody apperr.AppError
	_ = json.Unmarshal(expRec.Body.Bytes(), &expBody)
	if expRec.Code != http.StatusUnauthorized || expBody.Code != auth.CodeTokenExpired {
		t.Fatalf("expected 401 AUTH_TOKEN_EXPIRED, got %d %+v", expRec.Code, expBody)
	}
	if expBody.Message != "访问令牌已过期" {
		t.Fatalf("expected zh-CN AUTH_TOKEN_EXPIRED message, got %q", expBody.Message)
	}

	// Valid user token hitting admin-only endpoint -> 403 AUTH_FORBIDDEN_ROLE.
	userTok, err := jwtMgr.IssueAccessToken(uid, auth.RoleUser, time.Now())
	if err != nil {
		t.Fatalf("IssueAccessToken user: %v", err)
	}
	userReq := httptest.NewRequest(http.MethodGet, "/admin", nil)
	userReq.Header.Set("Authorization", "Bearer "+userTok)
	userRec := httptest.NewRecorder()
	adminOnly.ServeHTTP(userRec, userReq)
	var userBody apperr.AppError
	_ = json.Unmarshal(userRec.Body.Bytes(), &userBody)
	if userRec.Code != http.StatusForbidden || userBody.Code != auth.CodeForbiddenRole {
		t.Fatalf("expected 403 AUTH_FORBIDDEN_ROLE, got %d %+v", userRec.Code, userBody)
	}

	// Valid admin token -> 204.
	adminTok, err := jwtMgr.IssueAccessToken(uid, auth.RoleAdmin, time.Now())
	if err != nil {
		t.Fatalf("IssueAccessToken admin: %v", err)
	}
	adminReq := httptest.NewRequest(http.MethodGet, "/admin", nil)
	adminReq.Header.Set("Authorization", "Bearer "+adminTok)
	adminRec := httptest.NewRecorder()
	adminOnly.ServeHTTP(adminRec, adminReq)
	if adminRec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 for admin, got %d", adminRec.Code)
	}
}

type fakePermissionChecker struct {
	granted map[string]bool
}

func (f fakePermissionChecker) HasPermission(_ context.Context, _ uuid.UUID, code string) (bool, error) {
	return f.granted[code], nil
}

func TestRequireAnyPermission(t *testing.T) {
	jwtMgr, res := newTestDeps(t)
	uid, err := security.NewID()
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}
	tok, err := jwtMgr.IssueAccessToken(uid, auth.RoleUser, time.Now())
	if err != nil {
		t.Fatalf("IssueAccessToken: %v", err)
	}

	handler := auth.Authenticate(jwtMgr, res)(auth.RequireAnyPermission(
		fakePermissionChecker{granted: map[string]bool{"role:assign": true}},
		res,
		"permission:read", "role:read", "role:assign",
	)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		httpx.NoContent(w)
	})))

	// Holding any one of the listed permissions is sufficient.
	allowedReq := httptest.NewRequest(http.MethodGet, "/permissions/tree", nil)
	allowedReq.Header.Set("Authorization", "Bearer "+tok)
	allowedRec := httptest.NewRecorder()
	handler.ServeHTTP(allowedRec, allowedReq)
	if allowedRec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 for allowed role:assign, got %d: %s", allowedRec.Code, allowedRec.Body.String())
	}

	// Holding none of the listed permissions is forbidden.
	forbiddenHandler := auth.Authenticate(jwtMgr, res)(auth.RequireAnyPermission(
		fakePermissionChecker{granted: map[string]bool{"user:read": true}},
		res,
		"permission:read", "role:read", "role:assign",
	)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		httpx.NoContent(w)
	})))
	forbiddenReq := httptest.NewRequest(http.MethodGet, "/permissions/tree", nil)
	forbiddenReq.Header.Set("Authorization", "Bearer "+tok)
	forbiddenRec := httptest.NewRecorder()
	forbiddenHandler.ServeHTTP(forbiddenRec, forbiddenReq)
	if forbiddenRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when no listed permission matches, got %d: %s", forbiddenRec.Code, forbiddenRec.Body.String())
	}

	// Unauthenticated requests are rejected with 401.
	unauthRec := httptest.NewRecorder()
	handler.ServeHTTP(unauthRec, httptest.NewRequest(http.MethodGet, "/permissions/tree", nil))
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", unauthRec.Code)
	}
}
