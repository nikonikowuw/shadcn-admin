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

	"tianshu/server/internal/modules"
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
	moduleBundles, err := modules.LocaleBundles("auth")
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

func TestAuthenticate(t *testing.T) {
	jwtMgr, res := newTestDeps(t)
	uid, err := security.NewID()
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}

	protected := auth.Authenticate(jwtMgr, res)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := security.PrincipalFromContext(r.Context())
		if !ok || p.UserID != uid || p.Role != "super_admin" {
			t.Fatalf("unexpected principal: ok=%v p=%+v", ok, p)
		}
		httpx.NoContent(w)
	}))

	// Missing Authorization header -> 401 AUTH_TOKEN_INVALID.
	rec := httptest.NewRecorder()
	protected.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/me", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	// Expired token -> 401 AUTH_TOKEN_EXPIRED.
	expired, err := jwtMgr.IssueAccessToken(uid, "super_admin", time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatalf("IssueAccessToken expired: %v", err)
	}
	expReq := httptest.NewRequest(http.MethodGet, "/me", nil)
	expReq.Header.Set("Authorization", "Bearer "+expired)
	expReq = expReq.WithContext(i18n.WithLocale(expReq.Context(), i18n.LocaleZhCN))
	expRec := httptest.NewRecorder()
	protected.ServeHTTP(expRec, expReq)
	var expBody apperr.AppError
	_ = json.Unmarshal(expRec.Body.Bytes(), &expBody)
	if expRec.Code != http.StatusUnauthorized || expBody.Code != auth.CodeTokenExpired {
		t.Fatalf("expected 401 AUTH_TOKEN_EXPIRED, got %d %+v", expRec.Code, expBody)
	}
	if expBody.Message != "访问令牌已过期" {
		t.Fatalf("expected zh-CN AUTH_TOKEN_EXPIRED message, got %q", expBody.Message)
	}

	// Valid token -> 204 with principal populated.
	tok, err := jwtMgr.IssueAccessToken(uid, "super_admin", time.Now())
	if err != nil {
		t.Fatalf("IssueAccessToken: %v", err)
	}
	okReq := httptest.NewRequest(http.MethodGet, "/me", nil)
	okReq.Header.Set("Authorization", "Bearer "+tok)
	okRec := httptest.NewRecorder()
	protected.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 for valid token, got %d", okRec.Code)
	}
}

type fakePermissionChecker struct {
	granted map[string]bool
}

func (f fakePermissionChecker) HasPermission(_ context.Context, _ uuid.UUID, code string) (bool, error) {
	return f.granted[code], nil
}

func (f fakePermissionChecker) HasAnyPermission(_ context.Context, _ uuid.UUID, codes ...string) (bool, error) {
	for _, code := range codes {
		if f.granted[code] {
			return true, nil
		}
	}
	return false, nil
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

func TestAuthenticateWithActiveCheckRejectsDisabledUser(t *testing.T) {
	jwtMgr, res := newTestDeps(t)
	uid, err := security.NewID()
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}
	tok, err := jwtMgr.IssueAccessToken(uid, auth.RoleUser, time.Now())
	if err != nil {
		t.Fatalf("IssueAccessToken: %v", err)
	}

	active := false
	mw := auth.AuthenticateWithActiveCheck(jwtMgr, res, func(_ context.Context, got uuid.UUID) (bool, error) {
		if got != uid {
			t.Fatalf("unexpected user id %s", got)
		}
		return active, nil
	})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		httpx.NoContent(w)
	}))

	req := httptest.NewRequest(http.MethodGet, "/files", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for disabled user, got %d", rec.Code)
	}

	active = true
	okReq := httptest.NewRequest(http.MethodGet, "/files", nil)
	okReq.Header.Set("Authorization", "Bearer "+tok)
	okRec := httptest.NewRecorder()
	mw.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 for active user, got %d", okRec.Code)
	}
}
