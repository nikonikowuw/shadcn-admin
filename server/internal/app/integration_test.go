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

	// Cross-user isolation: User B gets 404 ITEM_NOT_FOUND for read/update/delete to prevent ID enumeration.
	crossUserCalls := []struct {
		method string
		body   any
	}{
		{method: http.MethodGet},
		{method: http.MethodPatch, body: map[string]string{"title": "Hijacked"}},
		{method: http.MethodDelete},
	}
	for _, call := range crossUserCalls {
		rec := doJSON(t, h, call.method, "/api/v1/items/"+item1.ID.String(), call.body, hdrB)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404 for cross-user %s, got %d: %s", call.method, rec.Code, rec.Body.String())
		}
		var crossErr apperr.AppError
		if err := json.Unmarshal(rec.Body.Bytes(), &crossErr); err != nil {
			t.Fatalf("decode cross-user %s error: %v", call.method, err)
		}
		if crossErr.Code != item.CodeNotFound {
			t.Fatalf("expected %s for cross-user %s, got %+v", item.CodeNotFound, call.method, crossErr)
		}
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

func createIntegrationItem(t *testing.T, h http.Handler, headers map[string]string, body map[string]string) item.Response {
	t.Helper()
	rec := doJSON(t, h, http.MethodPost, "/api/v1/items", body, headers)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create item %q failed: %d %s", body["title"], rec.Code, rec.Body.String())
	}
	var created item.Response
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode created item: %v", err)
	}
	return created
}

func assertItemListTitle(t *testing.T, h http.Handler, headers map[string]string, target, wantTitle string) {
	t.Helper()
	rec := doJSON(t, h, http.MethodGet, target, nil, headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("list %s failed: %d %s", target, rec.Code, rec.Body.String())
	}
	var resp item.ListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode list response: %v", err)
	}
	if resp.Pagination.Total != 1 || len(resp.Items) != 1 || resp.Items[0].Title != wantTitle {
		t.Fatalf("list %s expected exactly %q, got %+v", target, wantTitle, resp)
	}
}

func TestIntegrationItemHardeningAdminBatchAndContracts(t *testing.T) {
	application, pool := setupIntegrationApp(t)
	h := application.Handler()

	regA := doJSON(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email": "hardeninga@example.com", "password": "Password!123", "display_name": "Hardening A",
	}, nil)
	var authA auth.Response
	_ = json.Unmarshal(regA.Body.Bytes(), &authA)
	regB := doJSON(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email": "hardeningb@example.com", "password": "Password!123", "display_name": "Hardening B",
	}, nil)
	var authB auth.Response
	_ = json.Unmarshal(regB.Body.Bytes(), &authB)
	hdrA := map[string]string{"Authorization": "Bearer " + authA.AccessToken}
	hdrB := map[string]string{"Authorization": "Bearer " + authB.AccessToken}

	percentItem := createIntegrationItem(t, h, hdrA, map[string]string{"title": "Percent 100% Real"})
	createIntegrationItem(t, h, hdrA, map[string]string{"title": "Percent 1000 Real"})
	underscoreItem := createIntegrationItem(t, h, hdrA, map[string]string{"title": "Under a_b Score"})
	createIntegrationItem(t, h, hdrA, map[string]string{"title": "Under axb Score"})
	bItem := createIntegrationItem(t, h, hdrB, map[string]string{"title": "B Owned Item"})

	// LIKE special characters must match literally, not as wildcards.
	assertItemListTitle(t, h, hdrA, "/api/v1/items?keyword=%25", "Percent 100% Real")
	assertItemListTitle(t, h, hdrA, "/api/v1/items?keyword=_", "Under a_b Score")

	// Whitespace-only title is rejected with 422 on create and update.
	blankCreate := doJSON(t, h, http.MethodPost, "/api/v1/items", map[string]string{"title": "   "}, hdrA)
	if blankCreate.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for blank create title, got %d: %s", blankCreate.Code, blankCreate.Body.String())
	}
	var blankErr apperr.AppError
	_ = json.Unmarshal(blankCreate.Body.Bytes(), &blankErr)
	if blankErr.Code != apperr.CodeValidationFailed || len(blankErr.Details) != 1 ||
		blankErr.Details[0].Field != "title" || blankErr.Details[0].Tag != "required" {
		t.Fatalf("unexpected blank title error: %+v", blankErr)
	}
	blankUpdate := doJSON(t, h, http.MethodPatch, "/api/v1/items/"+percentItem.ID.String(), map[string]string{"title": "   "}, hdrA)
	if blankUpdate.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for blank update title, got %d: %s", blankUpdate.Code, blankUpdate.Body.String())
	}

	// Page sanity cap returns 422.
	pageCap := doJSON(t, h, http.MethodGet, "/api/v1/items?page=10001", nil, hdrA)
	if pageCap.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for page > 10000, got %d: %s", pageCap.Code, pageCap.Body.String())
	}

	// Regular user batch operations cannot affect another user's items.
	mixedStatus := doJSON(t, h, http.MethodPost, "/api/v1/items/batch-status", map[string]any{
		"ids":    []string{underscoreItem.ID.String(), bItem.ID.String()},
		"status": "active",
	}, hdrA)
	if mixedStatus.Code != http.StatusOK {
		t.Fatalf("expected user batch-status 200, got %d: %s", mixedStatus.Code, mixedStatus.Body.String())
	}
	var mixedResult item.BatchResultResponse
	_ = json.Unmarshal(mixedStatus.Body.Bytes(), &mixedResult)
	if mixedResult.Affected != 1 {
		t.Fatalf("expected only own item affected, got %+v", mixedResult)
	}
	userDeleteOther := doJSON(t, h, http.MethodPost, "/api/v1/items/batch-delete", map[string]any{
		"ids": []string{bItem.ID.String()},
	}, hdrA)
	var userDeleteResult item.BatchResultResponse
	_ = json.Unmarshal(userDeleteOther.Body.Bytes(), &userDeleteResult)
	if userDeleteOther.Code != http.StatusOK || userDeleteResult.Affected != 0 {
		t.Fatalf("expected other user's item untouched by batch-delete, got %d %+v", userDeleteOther.Code, userDeleteResult)
	}
	bCheck := doJSON(t, h, http.MethodGet, "/api/v1/items/"+bItem.ID.String(), nil, hdrB)
	if bCheck.Code != http.StatusOK {
		t.Fatalf("expected B item still readable, got %d", bCheck.Code)
	}
	var bAfter item.Response
	_ = json.Unmarshal(bCheck.Body.Bytes(), &bAfter)
	if bAfter.Status != item.StatusDraft {
		t.Fatalf("expected B item status draft, got %q", bAfter.Status)
	}

	// Promote B to admin: batch status/delete across owners succeed.
	if _, err := pool.Exec(context.Background(), "UPDATE users SET role = 'admin' WHERE id = $1", authB.User.ID); err != nil {
		t.Fatalf("promote admin failed: %v", err)
	}
	adminLogin := doJSON(t, h, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email": "hardeningb@example.com", "password": "Password!123",
	}, nil)
	var adminAuth auth.Response
	_ = json.Unmarshal(adminLogin.Body.Bytes(), &adminAuth)
	hdrAdmin := map[string]string{"Authorization": "Bearer " + adminAuth.AccessToken}

	adminStatus := doJSON(t, h, http.MethodPost, "/api/v1/items/batch-status", map[string]any{
		"ids":    []string{percentItem.ID.String(), underscoreItem.ID.String()},
		"status": "archived",
	}, hdrAdmin)
	var adminStatusResult item.BatchResultResponse
	_ = json.Unmarshal(adminStatus.Body.Bytes(), &adminStatusResult)
	if adminStatus.Code != http.StatusOK || adminStatusResult.Affected != 2 {
		t.Fatalf("expected admin batch-status to affect 2 items, got %d %+v", adminStatus.Code, adminStatusResult)
	}
	archivedCheck := doJSON(t, h, http.MethodGet, "/api/v1/items/"+percentItem.ID.String(), nil, hdrA)
	var archivedItem item.Response
	_ = json.Unmarshal(archivedCheck.Body.Bytes(), &archivedItem)
	if archivedCheck.Code != http.StatusOK || archivedItem.Status != item.StatusArchived {
		t.Fatalf("expected item archived by admin, got %d %+v", archivedCheck.Code, archivedItem)
	}

	adminDelete := doJSON(t, h, http.MethodPost, "/api/v1/items/batch-delete", map[string]any{
		"ids": []string{percentItem.ID.String(), underscoreItem.ID.String()},
	}, hdrAdmin)
	var adminDeleteResult item.BatchResultResponse
	_ = json.Unmarshal(adminDelete.Body.Bytes(), &adminDeleteResult)
	if adminDelete.Code != http.StatusOK || adminDeleteResult.Affected != 2 {
		t.Fatalf("expected admin batch-delete to affect 2 items, got %d %+v", adminDelete.Code, adminDeleteResult)
	}
	for _, id := range []string{percentItem.ID.String(), underscoreItem.ID.String()} {
		gone := doJSON(t, h, http.MethodGet, "/api/v1/items/"+id, nil, hdrA)
		if gone.Code != http.StatusNotFound {
			t.Fatalf("expected 404 after admin batch delete, got %d", gone.Code)
		}
	}

	// HTTP contract: 405 JSON and 413 PAYLOAD_TOO_LARGE for API requests.
	methodRec := doJSON(t, h, http.MethodPut, "/api/v1/items", nil, hdrA)
	if methodRec.Code != http.StatusMethodNotAllowed || methodRec.Header().Get(middleware.HeaderRequestID) == "" {
		t.Fatalf("expected 405 with request id, got %d headers=%v", methodRec.Code, methodRec.Header())
	}
	var methodErr apperr.AppError
	_ = json.Unmarshal(methodRec.Body.Bytes(), &methodErr)
	if methodErr.Code != apperr.CodeMethodNotAllowed {
		t.Fatalf("expected %s, got %+v", apperr.CodeMethodNotAllowed, methodErr)
	}

	oversized := doJSON(t, h, http.MethodPost, "/api/v1/items", map[string]string{
		"title": strings.Repeat("x", 2<<20),
	}, hdrA)
	if oversized.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for oversized payload, got %d", oversized.Code)
	}
	var largeErr apperr.AppError
	_ = json.Unmarshal(oversized.Body.Bytes(), &largeErr)
	if largeErr.Code != apperr.CodePayloadTooLarge {
		t.Fatalf("expected %s, got %+v", apperr.CodePayloadTooLarge, largeErr)
	}
}
