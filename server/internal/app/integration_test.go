//go:build integration

package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/app"
	"tianshu/server/internal/modules/auth"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/config"
	"tianshu/server/internal/platform/database"
	"tianshu/server/internal/platform/middleware"
	"tianshu/server/migrations"
)

func setupIntegrationApp(t *testing.T) (*app.App, *pgxpool.Pool) {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping real PostgreSQL integration test")
	}

	ctx := context.Background()
	cfg := config.Default()
	cfg.App.Env = "test"
	cfg.Database.DSN = dsn
	cfg.Database.AutoMigrate = true
	cfg.Auth.JWTSecret = "integration-test-secret-must-be-at-least-32-bytes"
	cfg.Auth.CookieSecure = false
	cfg.Server.RateLimitRPS = 1000
	cfg.Server.RateLimitBurst = 1000
	cfg.Server.CSRFAllowedOrigins = []string{"http://localhost:5173"}

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	application, err := app.New(ctx, &cfg, log)
	if err != nil {
		t.Fatalf("app.New failed: %v", err)
	}
	t.Cleanup(application.Close)

	pool, err := database.NewPool(ctx, cfg.Database)
	if err != nil {
		t.Fatalf("database.NewPool failed: %v", err)
	}
	t.Cleanup(pool.Close)

	if err := database.MigrateUp(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("database.MigrateUp failed: %v", err)
	}

	cleanTables := func() {
		if _, execErr := pool.Exec(ctx, "TRUNCATE TABLE refresh_tokens, users CASCADE"); execErr != nil {
			t.Fatalf("truncate tables failed: %v", execErr)
		}
	}
	cleanTables()
	t.Cleanup(cleanTables)

	return application, pool
}

func doJSON(t *testing.T, handler http.Handler, method, target string, body any, headers map[string]string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode request body: %v", err)
		}
	}
	req := httptest.NewRequest(method, target, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func findCookie(t *testing.T, rec *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestIntegrationAuthLifecycleRotationReuseAndCSRF(t *testing.T) {
	application, pool := setupIntegrationApp(t)
	h := application.Handler()

	// 1. Register user -> 201 + HttpOnly refresh cookie + X-Request-ID.
	regRec := doJSON(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":        "Alice@Example.com",
		"password":     "Str0ngPass!123",
		"display_name": "Alice",
	}, nil)
	if regRec.Code != http.StatusCreated {
		t.Fatalf("expected register 201, got %d: %s", regRec.Code, regRec.Body.String())
	}
	if regRec.Header().Get(middleware.HeaderRequestID) == "" {
		t.Fatal("expected X-Request-ID header on register")
	}

	var regResp auth.Response
	if err := json.Unmarshal(regRec.Body.Bytes(), &regResp); err != nil {
		t.Fatalf("decode register response: %v", err)
	}
	if regResp.AccessToken == "" || regResp.User.Email != "alice@example.com" || regResp.User.Role != auth.RoleUser {
		t.Fatalf("unexpected register response: %+v", regResp)
	}
	if regResp.User.CreatedAt.Location() != time.UTC {
		t.Fatalf("expected UTC timestamp, got %v", regResp.User.CreatedAt.Location())
	}

	refreshCookie1 := findCookie(t, regRec, auth.RefreshCookieName)
	if refreshCookie1 == nil || !refreshCookie1.HttpOnly || refreshCookie1.Value == "" {
		t.Fatalf("expected HttpOnly refresh cookie, got %+v", refreshCookie1)
	}

	// 2. Case-insensitive duplicate email -> 409 AUTH_EMAIL_ALREADY_EXISTS in zh-CN.
	dupRec := doJSON(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":        "alice@example.com",
		"password":     "AnotherPass!123",
		"display_name": "Alice2",
	}, map[string]string{"Accept-Language": "zh-CN"})
	if dupRec.Code != http.StatusConflict {
		t.Fatalf("expected duplicate email 409, got %d: %s", dupRec.Code, dupRec.Body.String())
	}
	var dupErr apperr.AppError
	_ = json.Unmarshal(dupRec.Body.Bytes(), &dupErr)
	if dupErr.Code != auth.CodeEmailAlreadyExists || dupErr.Message != "该邮箱已被注册" {
		t.Fatalf("unexpected duplicate email error: %+v", dupErr)
	}

	// 3. Invalid password login -> 401 AUTH_INVALID_CREDENTIALS.
	badLogin := doJSON(t, h, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    "alice@example.com",
		"password": "WrongPassword!",
	}, nil)
	if badLogin.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on wrong password, got %d", badLogin.Code)
	}

	// 4. GET /me & PATCH /me with Bearer token.
	meRec := doJSON(t, h, http.MethodGet, "/api/v1/auth/me", nil, map[string]string{
		"Authorization": "Bearer " + regResp.AccessToken,
	})
	if meRec.Code != http.StatusOK {
		t.Fatalf("expected GET /me 200, got %d: %s", meRec.Code, meRec.Body.String())
	}

	patchMeRec := doJSON(t, h, http.MethodPatch, "/api/v1/auth/me", map[string]string{
		"display_name": "Alice Updated",
	}, map[string]string{
		"Authorization": "Bearer " + regResp.AccessToken,
	})
	if patchMeRec.Code != http.StatusOK {
		t.Fatalf("expected PATCH /me 200, got %d: %s", patchMeRec.Code, patchMeRec.Body.String())
	}
	var updatedUser auth.UserResponse
	_ = json.Unmarshal(patchMeRec.Body.Bytes(), &updatedUser)
	if updatedUser.DisplayName != "Alice Updated" {
		t.Fatalf("expected updated display_name, got %q", updatedUser.DisplayName)
	}

	// 5. Cross-site CSRF attempt against /auth/refresh must be rejected with 403.
	csrfRec := doJSON(t, h, http.MethodPost, "/api/v1/auth/refresh", nil, map[string]string{
		"Origin": "https://attacker.example",
	}, refreshCookie1)
	if csrfRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 CSRF rejection, got %d", csrfRec.Code)
	}

	// 6. Valid Refresh rotates cookie1 -> cookie2.
	refRec := doJSON(t, h, http.MethodPost, "/api/v1/auth/refresh", nil, map[string]string{
		"Origin": "http://localhost:5173",
	}, refreshCookie1)
	if refRec.Code != http.StatusOK {
		t.Fatalf("expected refresh 200, got %d: %s", refRec.Code, refRec.Body.String())
	}
	refreshCookie2 := findCookie(t, refRec, auth.RefreshCookieName)
	if refreshCookie2 == nil || refreshCookie2.Value == "" || refreshCookie2.Value == refreshCookie1.Value {
		t.Fatalf("expected rotated refresh cookie, got %+v", refreshCookie2)
	}

	// Age rotated token revocations beyond the refresh grace window so replaying cookie1 counts as reuse.
	if _, err := pool.Exec(context.Background(), "UPDATE refresh_tokens SET revoked_at = NOW() - INTERVAL '1 minute' WHERE revoked_at IS NOT NULL"); err != nil {
		t.Fatalf("age revoked refresh tokens failed: %v", err)
	}

	// 7. Replay old revoked cookie1 -> 401 AUTH_REFRESH_REUSED AND revokes entire family!
	reuseRec := doJSON(t, h, http.MethodPost, "/api/v1/auth/refresh", nil, map[string]string{
		"Origin":          "http://localhost:5173",
		"Accept-Language": "zh-CN",
	}, refreshCookie1)
	if reuseRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on refresh token reuse, got %d: %s", reuseRec.Code, reuseRec.Body.String())
	}
	var reuseErr apperr.AppError
	_ = json.Unmarshal(reuseRec.Body.Bytes(), &reuseErr)
	if reuseErr.Code != auth.CodeRefreshReused {
		t.Fatalf("expected AUTH_REFRESH_REUSED, got %+v", reuseErr)
	}

	// 8. Subsequent refresh with cookie2 MUST ALSO fail because the whole family was revoked!
	afterReuseRec := doJSON(t, h, http.MethodPost, "/api/v1/auth/refresh", nil, map[string]string{
		"Origin": "http://localhost:5173",
	}, refreshCookie2)
	if afterReuseRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected cookie2 to be revoked after family reuse detection, got %d", afterReuseRec.Code)
	}

	// 9. Fresh login -> Logout returns 204 and revokes cookie.
	loginRec := doJSON(t, h, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    "alice@example.com",
		"password": "Str0ngPass!123",
	}, nil)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("expected login 200, got %d", loginRec.Code)
	}
	cookie3 := findCookie(t, loginRec, auth.RefreshCookieName)

	logoutRec := doJSON(t, h, http.MethodPost, "/api/v1/auth/logout", nil, map[string]string{
		"Origin": "http://localhost:5173",
	}, cookie3)
	if logoutRec.Code != http.StatusNoContent {
		t.Fatalf("expected logout 204, got %d", logoutRec.Code)
	}
	afterLogout := doJSON(t, h, http.MethodPost, "/api/v1/auth/refresh", nil, map[string]string{
		"Origin": "http://localhost:5173",
	}, cookie3)
	if afterLogout.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after logout, got %d", afterLogout.Code)
	}
}

func TestIntegrationHTTPMethodAndPayloadContracts(t *testing.T) {
	application, _ := setupIntegrationApp(t)
	h := application.Handler()

	regRec := doJSON(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":        "contracts@example.com",
		"password":     "Password!123",
		"display_name": "Contracts",
	}, nil)
	var authResp auth.Response
	_ = json.Unmarshal(regRec.Body.Bytes(), &authResp)
	hdr := map[string]string{"Authorization": "Bearer " + authResp.AccessToken}

	// HTTP contract: 405 JSON with X-Request-ID.
	methodRec := doJSON(t, h, http.MethodPut, "/api/v1/auth/me", nil, hdr)
	if methodRec.Code != http.StatusMethodNotAllowed || methodRec.Header().Get(middleware.HeaderRequestID) == "" {
		t.Fatalf("expected 405 with request id, got %d headers=%v", methodRec.Code, methodRec.Header())
	}
	var methodErr apperr.AppError
	_ = json.Unmarshal(methodRec.Body.Bytes(), &methodErr)
	if methodErr.Code != apperr.CodeMethodNotAllowed {
		t.Fatalf("expected %s, got %+v", apperr.CodeMethodNotAllowed, methodErr)
	}

	// HTTP contract: 413 PAYLOAD_TOO_LARGE for oversized JSON body.
	oversized := doJSON(t, h, http.MethodPatch, "/api/v1/auth/me", map[string]string{
		"display_name": strings.Repeat("x", 2<<20),
	}, hdr)
	if oversized.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for oversized payload, got %d", oversized.Code)
	}
	var largeErr apperr.AppError
	_ = json.Unmarshal(oversized.Body.Bytes(), &largeErr)
	if largeErr.Code != apperr.CodePayloadTooLarge {
		t.Fatalf("expected %s, got %+v", apperr.CodePayloadTooLarge, largeErr)
	}
}
