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

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"tianshu/server/internal/app"
	"tianshu/server/internal/modules/apikey"
	"tianshu/server/internal/modules/auditlog"
	"tianshu/server/internal/modules/auth"
	"tianshu/server/internal/modules/permission"
	"tianshu/server/internal/modules/role"
	"tianshu/server/internal/modules/user"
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
	cfg.Server.AuthRateLimitRPS = 1000
	cfg.Server.AuthRateLimitBurst = 1000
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

type bearerRoundTripper struct {
	base  http.RoundTripper
	token func() string
}

func (rt *bearerRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	if tok := rt.token(); tok != "" {
		clone.Header.Set("Authorization", "Bearer "+tok)
	}
	return rt.base.RoundTrip(clone)
}

func findPermissionIDs(nodes []*permission.Node, codes ...string) map[string]uuid.UUID {
	want := make(map[string]struct{}, len(codes))
	for _, c := range codes {
		want[c] = struct{}{}
	}
	found := make(map[string]uuid.UUID, len(codes))
	var walk func(list []*permission.Node)
	walk = func(list []*permission.Node) {
		for _, n := range list {
			if _, ok := want[n.Code]; ok {
				found[n.Code] = n.ID
			}
			walk(n.Children)
		}
	}
	walk(nodes)
	return found
}

func mcpToolText(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	if len(res.Content) == 0 {
		t.Fatal("expected non-empty MCP tool result content")
	}
	tc, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("expected *mcp.TextContent, got %T", res.Content[0])
	}
	return tc.Text
}

func TestIntegrationAPIKeyAndMCPLifecycle(t *testing.T) {
	application, pool := setupIntegrationApp(t)
	h := application.Handler()
	ctx := context.Background()

	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM roles WHERE code = 'mcp_operator'")
		_, _ = pool.Exec(context.Background(), "TRUNCATE TABLE operation_logs, login_logs")
	})

	// 1. Bootstrap super_admin and sign in.
	setupRec := doJSON(t, h, http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"email":        "root-mcp@example.com",
		"password":     "Str0ngPass!123",
		"display_name": "Root Admin",
	}, nil)
	if setupRec.Code != http.StatusCreated {
		t.Fatalf("expected setup 201, got %d: %s", setupRec.Code, setupRec.Body.String())
	}
	adminLoginRec := doJSON(t, h, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    "root-mcp@example.com",
		"password": "Str0ngPass!123",
	}, nil)
	if adminLoginRec.Code != http.StatusOK {
		t.Fatalf("expected admin login 200, got %d: %s", adminLoginRec.Code, adminLoginRec.Body.String())
	}
	var adminAuth auth.Response
	_ = json.Unmarshal(adminLoginRec.Body.Bytes(), &adminAuth)
	adminHdr := map[string]string{"Authorization": "Bearer " + adminAuth.AccessToken}

	// 2. Register an operator user.
	opRegRec := doJSON(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":        "mcp-op@example.com",
		"password":     "Str0ngPass!123",
		"display_name": "MCP Operator",
	}, nil)
	if opRegRec.Code != http.StatusCreated {
		t.Fatalf("expected operator register 201, got %d: %s", opRegRec.Code, opRegRec.Body.String())
	}
	var opAuth auth.Response
	_ = json.Unmarshal(opRegRec.Body.Bytes(), &opAuth)
	opHdr := map[string]string{"Authorization": "Bearer " + opAuth.AccessToken}

	// 3. Grant user:read and role:read (not audit_log:read) to operator via RBAC APIs.
	treeRec := doJSON(t, h, http.MethodGet, "/api/v1/permissions/tree", nil, adminHdr)
	if treeRec.Code != http.StatusOK {
		t.Fatalf("expected permissions tree 200, got %d: %s", treeRec.Code, treeRec.Body.String())
	}
	var permTree permission.TreeResponse
	if err := json.Unmarshal(treeRec.Body.Bytes(), &permTree); err != nil {
		t.Fatalf("decode permission tree: %v", err)
	}
	permIDs := findPermissionIDs(permTree.Items, "user:read", "role:read")
	if len(permIDs) != 2 {
		t.Fatalf("expected user:read and role:read in seeded permissions, got %+v", permIDs)
	}

	roleRec := doJSON(t, h, http.MethodPost, "/api/v1/roles", role.CreateRequest{
		Code:   "mcp_operator",
		Name:   "MCP Operator",
		Status: "active",
	}, adminHdr)
	if roleRec.Code != http.StatusCreated {
		t.Fatalf("expected create role 201, got %d: %s", roleRec.Code, roleRec.Body.String())
	}
	var createdRole role.DTO
	_ = json.Unmarshal(roleRec.Body.Bytes(), &createdRole)

	setPermsRec := doJSON(t, h, http.MethodPut, "/api/v1/roles/"+createdRole.ID.String()+"/permissions", role.SetPermissionsRequest{
		PermissionIDs: []uuid.UUID{permIDs["user:read"], permIDs["role:read"]},
	}, adminHdr)
	if setPermsRec.Code != http.StatusNoContent {
		t.Fatalf("expected set role permissions 204, got %d: %s", setPermsRec.Code, setPermsRec.Body.String())
	}

	assignRoleRec := doJSON(t, h, http.MethodPut, "/api/v1/users/"+opAuth.User.ID.String()+"/roles", user.SetRolesRequest{
		RoleIDs: []uuid.UUID{createdRole.ID},
	}, adminHdr)
	if assignRoleRec.Code != http.StatusNoContent {
		t.Fatalf("expected assign user roles 204, got %d: %s", assignRoleRec.Code, assignRoleRec.Body.String())
	}

	// 4. Operator cannot escalate scopes beyond RBAC when creating an API key.
	escalateRec := doJSON(t, h, http.MethodPost, "/api/v1/api-keys", apikey.CreateRequest{
		Name:   "Escalated Key",
		Scopes: []string{"audit_log:read"},
	}, opHdr)
	if escalateRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 API_KEY_INVALID_SCOPE, got %d: %s", escalateRec.Code, escalateRec.Body.String())
	}

	// 5. Operator creates a scoped key holding only user:read.
	key1Rec := doJSON(t, h, http.MethodPost, "/api/v1/api-keys", apikey.CreateRequest{
		Name:   "Users Read Key",
		Scopes: []string{"user:read"},
	}, opHdr)
	if key1Rec.Code != http.StatusCreated {
		t.Fatalf("expected create API key 201, got %d: %s", key1Rec.Code, key1Rec.Body.String())
	}
	var key1 apikey.CreateResponse
	_ = json.Unmarshal(key1Rec.Body.Bytes(), &key1)
	if !strings.HasPrefix(key1.RawKey, apikey.KeyPrefix) || key1.LastUsedAt != nil {
		t.Fatalf("unexpected created key1: %+v", key1)
	}

	// 6. Connect real StreamableClientTransport to /mcp on the full HTTP router.
	srv := httptest.NewServer(h)
	defer srv.Close()

	activeToken := key1.RawKey
	httpClient := &http.Client{
		Transport: &bearerRoundTripper{
			base:  http.DefaultTransport,
			token: func() string { return activeToken },
		},
	}

	client := mcp.NewClient(&mcp.Implementation{Name: "integration-client", Version: "1.0.0"}, nil)
	cs, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:             srv.URL + "/mcp",
		HTTPClient:           httpClient,
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatalf("MCP client.Connect with sk_ key failed: %v", err)
	}
	defer cs.Close()

	// 6a. list_users succeeds against real PostgreSQL.
	usersRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "list_users",
		Arguments: map[string]any{"search": "mcp-op@example.com"},
	})
	if err != nil || usersRes.IsError {
		t.Fatalf("MCP list_users failed: err=%v res=%+v", err, usersRes)
	}
	var usersOut user.ListResponse
	if err := json.Unmarshal([]byte(mcpToolText(t, usersRes)), &usersOut); err != nil {
		t.Fatalf("decode MCP list_users response: %v", err)
	}
	if len(usersOut.Items) != 1 || usersOut.Items[0].Email != "mcp-op@example.com" {
		t.Fatalf("unexpected MCP list_users items: %+v", usersOut.Items)
	}

	// 6b. list_roles is blocked by key1 scope even though operator holds role:read in RBAC.
	rolesBlocked, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_roles"})
	if err != nil {
		t.Fatalf("unexpected protocol error on blocked list_roles: %v", err)
	}
	if !rolesBlocked.IsError || !strings.Contains(mcpToolText(t, rolesBlocked), apperr.CodeForbidden) {
		t.Fatalf("expected FORBIDDEN for list_roles outside key1 scopes, got IsError=%v text=%q",
			rolesBlocked.IsError, mcpToolText(t, rolesBlocked))
	}

	// 6c. list_audit_logs is also blocked.
	auditBlocked, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_audit_logs"})
	if err != nil {
		t.Fatalf("unexpected protocol error on blocked list_audit_logs: %v", err)
	}
	if !auditBlocked.IsError || !strings.Contains(mcpToolText(t, auditBlocked), apperr.CodeForbidden) {
		t.Fatalf("expected FORBIDDEN for list_audit_logs, got IsError=%v text=%q",
			auditBlocked.IsError, mcpToolText(t, auditBlocked))
	}

	// 7. Verify PostgreSQL last_used_at was updated via GET /api/v1/api-keys.
	listKeysRec := doJSON(t, h, http.MethodGet, "/api/v1/api-keys", nil, opHdr)
	if listKeysRec.Code != http.StatusOK {
		t.Fatalf("expected list api-keys 200, got %d", listKeysRec.Code)
	}
	var listedKeys apikey.ListResponse
	_ = json.Unmarshal(listKeysRec.Body.Bytes(), &listedKeys)
	if len(listedKeys.Items) != 1 || listedKeys.Items[0].LastUsedAt == nil {
		t.Fatalf("expected key1 last_used_at to be populated, got %+v", listedKeys)
	}

	// 8. Revoking key1 immediately rejects /mcp requests with 401.
	revokeRec := doJSON(t, h, http.MethodDelete, "/api/v1/api-keys/"+key1.ID.String(), nil, opHdr)
	if revokeRec.Code != http.StatusNoContent {
		t.Fatalf("expected revoke api-key 204, got %d: %s", revokeRec.Code, revokeRec.Body.String())
	}
	revokedHTTPResp := doJSON(t, h, http.MethodPost, "/mcp", map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/list",
	}, map[string]string{
		"Authorization": "Bearer " + key1.RawKey,
		"Accept":        "application/json, text/event-stream",
	})
	if revokedHTTPResp.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for revoked API key on /mcp, got %d: %s", revokedHTTPResp.Code, revokedHTTPResp.Body.String())
	}

	// 9. Issue key2 with user:read + role:read, confirm list_roles passes, then disable user.
	key2Rec := doJSON(t, h, http.MethodPost, "/api/v1/api-keys", apikey.CreateRequest{
		Name:   "Roles Read Key",
		Scopes: []string{"user:read", "role:read"},
	}, opHdr)
	if key2Rec.Code != http.StatusCreated {
		t.Fatalf("expected create key2 201, got %d: %s", key2Rec.Code, key2Rec.Body.String())
	}
	var key2 apikey.CreateResponse
	_ = json.Unmarshal(key2Rec.Body.Bytes(), &key2)

	activeToken = key2.RawKey
	rolesOK, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_roles"})
	if err != nil || rolesOK.IsError {
		t.Fatalf("expected list_roles to succeed with key2, err=%v res=%+v", err, rolesOK)
	}
	if !strings.Contains(mcpToolText(t, rolesOK), "mcp_operator") {
		t.Fatalf("expected mcp_operator in list_roles output, got %s", mcpToolText(t, rolesOK))
	}

	// Disabling operator triggers DisableHook -> RevokeAllByUser in PostgreSQL.
	opDisplayName := "MCP Operator"
	disableRec := doJSON(t, h, http.MethodPatch, "/api/v1/users/"+opAuth.User.ID.String(), user.UpdateRequest{
		DisplayName: &opDisplayName,
		Status:      user.StatusDisabled,
	}, adminHdr)
	if disableRec.Code != http.StatusOK {
		t.Fatalf("expected disable user 200, got %d: %s", disableRec.Code, disableRec.Body.String())
	}

	disabledHTTPResp := doJSON(t, h, http.MethodPost, "/mcp", map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/list",
	}, map[string]string{
		"Authorization": "Bearer " + key2.RawKey,
		"Accept":        "application/json, text/event-stream",
	})
	if disabledHTTPResp.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after user disabled, got %d: %s", disabledHTTPResp.Code, disabledHTTPResp.Body.String())
	}

	// Re-enabling the user must NOT resurrect keys revoked by DisableHook.
	reenableRec := doJSON(t, h, http.MethodPatch, "/api/v1/users/"+opAuth.User.ID.String(), user.UpdateRequest{
		DisplayName: &opDisplayName,
		Status:      user.StatusActive,
	}, adminHdr)
	if reenableRec.Code != http.StatusOK {
		t.Fatalf("expected re-enable user 200, got %d: %s", reenableRec.Code, reenableRec.Body.String())
	}
	afterReenableResp := doJSON(t, h, http.MethodPost, "/mcp", map[string]any{
		"jsonrpc": "2.0",
		"id":      3,
		"method":  "tools/list",
	}, map[string]string{
		"Authorization": "Bearer " + key2.RawKey,
		"Accept":        "application/json, text/event-stream",
	})
	if afterReenableResp.Code != http.StatusUnauthorized {
		t.Fatalf("expected key2 to stay revoked after user re-enable, got %d", afterReenableResp.Code)
	}

	// 10. Super admin JWT can query operation audit logs via /mcp against real PostgreSQL.
	seededLogID := uuid.Must(uuid.NewV7())
	if _, err := pool.Exec(ctx, `
		INSERT INTO operation_logs (id, request_id, user_id, user_role, module, action, method, path, status_code, latency_ms, client_ip, created_at)
		VALUES ($1, 'req-mcp-int', $2, 'super_admin', 'api-keys', 'create', 'POST', '/api/v1/api-keys', 201, 5, '127.0.0.1', NOW())
	`, seededLogID, opAuth.User.ID); err != nil {
		t.Fatalf("seed operation_logs row: %v", err)
	}

	activeToken = adminAuth.AccessToken
	auditOK, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "list_audit_logs",
		Arguments: map[string]any{"module": "api-keys", "method": "POST", "status": "success", "limit": 10},
	})
	if err != nil || auditOK.IsError {
		t.Fatalf("expected admin JWT list_audit_logs to succeed, err=%v res=%+v", err, auditOK)
	}
	var auditOut auditlog.OperationLogListResponse
	if err := json.Unmarshal([]byte(mcpToolText(t, auditOK)), &auditOut); err != nil {
		t.Fatalf("decode MCP list_audit_logs response: %v", err)
	}
	if auditOut.Pagination.Total != 1 || len(auditOut.Items) != 1 || auditOut.Items[0].ID != seededLogID {
		t.Fatalf("expected seeded operation log %s, got total=%d items=%+v", seededLogID, auditOut.Pagination.Total, auditOut.Items)
	}
}
