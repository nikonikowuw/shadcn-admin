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
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/app"
	"tianshu/server/internal/modules/auth"
	"tianshu/server/internal/modules/item"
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
		if _, execErr := pool.Exec(ctx, "TRUNCATE TABLE items, refresh_tokens, users CASCADE"); execErr != nil {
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
	application, _ := setupIntegrationApp(t)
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

func TestIntegrationItemsCRUDDynamicQueryAndIsolation(t *testing.T) {
	application, pool := setupIntegrationApp(t)
	h := application.Handler()

	// Register User A and User B.
	regA := doJSON(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email": "usera@example.com", "password": "Password!123", "display_name": "User A",
	}, nil)
	var authA auth.Response
	_ = json.Unmarshal(regA.Body.Bytes(), &authA)

	regB := doJSON(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email": "userb@example.com", "password": "Password!123", "display_name": "User B",
	}, nil)
	var authB auth.Response
	_ = json.Unmarshal(regB.Body.Bytes(), &authB)

	hdrA := map[string]string{"Authorization": "Bearer " + authA.AccessToken}
	hdrB := map[string]string{"Authorization": "Bearer " + authB.AccessToken}

	// Create 3 items for User A.
	c1 := doJSON(t, h, http.MethodPost, "/api/v1/items", map[string]string{
		"title": "Alpha Design", "description": "first", "status": "active",
	}, hdrA)
	if c1.Code != http.StatusCreated {
		t.Fatalf("create item 1 failed: %d %s", c1.Code, c1.Body.String())
	}
	var item1 item.Response
	_ = json.Unmarshal(c1.Body.Bytes(), &item1)

	doJSON(t, h, http.MethodPost, "/api/v1/items", map[string]string{
		"title": "Beta Draft", "description": "second", "status": "draft",
	}, hdrA)
	doJSON(t, h, http.MethodPost, "/api/v1/items", map[string]string{
		"title": "Gamma Active", "description": "third", "status": "active",
	}, hdrA)

	// Dynamic filter + keyword + sort + pagination.
	listRec := doJSON(t, h, http.MethodGet, "/api/v1/items?status=active&keyword=gamma&sort_by=title&sort_dir=asc&page=1&page_size=10", nil, hdrA)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list items failed: %d %s", listRec.Code, listRec.Body.String())
	}
	var listResp item.ListResponse
	if err := json.Unmarshal(listRec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode list response: %v", err)
	}
	if listResp.Pagination.Total != 1 || len(listResp.Items) != 1 || listResp.Items[0].Title != "Gamma Active" {
		t.Fatalf("unexpected filtered list: %+v", listResp)
	}

	// SQL injection attempt in sort_by safely falls back to default ordering.
	injRec := doJSON(t, h, http.MethodGet, "/api/v1/items?sort_by=title;DROP+TABLE+items;--", nil, hdrA)
	if injRec.Code != http.StatusOK {
		t.Fatalf("expected allowlist fallback 200 on invalid sort_by, got %d: %s", injRec.Code, injRec.Body.String())
	}

	// Cross-user isolation: User B cannot read or delete User A's item -> 403 ITEM_FORBIDDEN.
	forbRec := doJSON(t, h, http.MethodGet, "/api/v1/items/"+item1.ID.String(), nil, hdrB)
	if forbRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-user access, got %d: %s", forbRec.Code, forbRec.Body.String())
	}

	// Promote User B to admin directly in DB, re-login, verify admin can read User A's item.
	if _, err := pool.Exec(context.Background(), "UPDATE users SET role = 'admin' WHERE id = $1", authB.User.ID); err != nil {
		t.Fatalf("promote admin failed: %v", err)
	}
	adminLogin := doJSON(t, h, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email": "userb@example.com", "password": "Password!123",
	}, nil)
	var adminAuth auth.Response
	_ = json.Unmarshal(adminLogin.Body.Bytes(), &adminAuth)
	adminGet := doJSON(t, h, http.MethodGet, "/api/v1/items/"+item1.ID.String(), nil, map[string]string{
		"Authorization": "Bearer " + adminAuth.AccessToken,
	})
	if adminGet.Code != http.StatusOK {
		t.Fatalf("expected admin GET 200, got %d: %s", adminGet.Code, adminGet.Body.String())
	}

	// User A updates and deletes item1.
	updRec := doJSON(t, h, http.MethodPatch, "/api/v1/items/"+item1.ID.String(), map[string]string{
		"status": "archived",
	}, hdrA)
	if updRec.Code != http.StatusOK {
		t.Fatalf("expected update 200, got %d: %s", updRec.Code, updRec.Body.String())
	}
	var updated item.Response
	_ = json.Unmarshal(updRec.Body.Bytes(), &updated)
	if updated.Status != item.StatusArchived || updated.Title != "Alpha Design" {
		t.Fatalf("unexpected partial update result: %+v", updated)
	}

	delRec := doJSON(t, h, http.MethodDelete, "/api/v1/items/"+item1.ID.String(), nil, hdrA)
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("expected delete 204, got %d", delRec.Code)
	}

	goneRec := doJSON(t, h, http.MethodGet, "/api/v1/items/"+item1.ID.String(), nil, hdrA)
	if goneRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after delete, got %d", goneRec.Code)
	}
}
