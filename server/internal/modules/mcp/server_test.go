package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"tianshu/server/internal/modules/apikey"
	"tianshu/server/internal/modules/auditlog"
	"tianshu/server/internal/modules/role"
	"tianshu/server/internal/modules/user"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/security"
)

type stubPermChecker struct {
	checked []string
	allow   bool
	allowFn func(userID uuid.UUID, code string) (bool, error)
	err     error
}

func (s *stubPermChecker) HasPermission(_ context.Context, userID uuid.UUID, code string) (bool, error) {
	s.checked = append(s.checked, code)
	if s.allowFn != nil {
		return s.allowFn(userID, code)
	}
	if s.err != nil {
		return false, s.err
	}
	return s.allow, nil
}

type stubUserLister struct {
	gotQuery user.ListQuery
	resp     user.ListResponse
	err      error
}

func (s *stubUserLister) List(_ context.Context, query user.ListQuery) (user.ListResponse, error) {
	s.gotQuery = query
	if s.err != nil {
		return user.ListResponse{}, s.err
	}
	return s.resp, nil
}

type stubRoleLister struct {
	resp []role.DTO
	err  error
}

func (s *stubRoleLister) List(_ context.Context) ([]role.DTO, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.resp, nil
}

type stubAuditLogLister struct {
	gotFilter *auditlog.OperationLogFilter
	resp      auditlog.OperationLogListResponse
	err       error
}

func (s *stubAuditLogLister) ListOperationLogs(_ context.Context, f *auditlog.OperationLogFilter) (auditlog.OperationLogListResponse, error) {
	s.gotFilter = f
	if s.err != nil {
		return auditlog.OperationLogListResponse{}, s.err
	}
	return s.resp, nil
}

func connectInMemoryTestClient(t *testing.T, deps Deps, userID uuid.UUID, scopes []string) (*mcp.ClientSession, func()) {
	t.Helper()
	ctx := context.Background()
	srv := newServer(deps)
	srv.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			ctx = security.WithPrincipal(ctx, security.Principal{
				UserID: userID,
				Role:   security.RoleAdmin,
			})
			if scopes != nil {
				ctx = withScopes(ctx, scopes)
			}
			return next(ctx, method, req)
		}
	})

	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := srv.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatalf("srv.Connect: %v", err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		serverSession.Close()
		t.Fatalf("client.Connect: %v", err)
	}
	return clientSession, func() {
		_ = clientSession.Close()
		_ = serverSession.Close()
	}
}

func toolResultText(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	if len(res.Content) == 0 {
		t.Fatal("expected non-empty Content in CallToolResult")
	}
	tc, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("expected *mcp.TextContent, got %T", res.Content[0])
	}
	return tc.Text
}

func TestNewHTTPHandlerPanicsOnNilDeps(t *testing.T) {
	base := Deps{
		Users:     &stubUserLister{},
		Roles:     &stubRoleLister{},
		AuditLogs: &stubAuditLogLister{},
		Perms:     &stubPermChecker{allow: true},
	}

	for _, tc := range []struct {
		name   string
		mutate func(*Deps)
	}{
		{"nil Users", func(d *Deps) { d.Users = nil }},
		{"nil Roles", func(d *Deps) { d.Roles = nil }},
		{"nil AuditLogs", func(d *Deps) { d.AuditLogs = nil }},
		{"nil Perms", func(d *Deps) { d.Perms = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			deps := base
			tc.mutate(&deps)
			defer func() {
				if r := recover(); r == nil {
					t.Fatalf("expected panic for %s", tc.name)
				}
			}()
			NewHTTPHandler(deps)
		})
	}
}

func TestMCPToolsPermissionsValidationAndAnnotations(t *testing.T) {
	ctx := context.Background()
	userID := uuid.New()
	roleID := uuid.New()
	logID := uuid.New()

	users := &stubUserLister{
		resp: user.ListResponse{
			Items: []user.DTO{{
				ID:          userID,
				Email:       "alice@example.com",
				DisplayName: "Alice",
				Role:        security.RoleAdmin,
				Status:      user.StatusActive,
			}},
			Pagination: user.PaginationMeta{Total: 1, Page: 2, PageSize: 10},
		},
	}
	roles := &stubRoleLister{
		resp: []role.DTO{{
			ID:     roleID,
			Code:   "auditor",
			Name:   "Auditor",
			Status: "active",
		}},
	}
	auditLogs := &stubAuditLogLister{
		resp: auditlog.OperationLogListResponse{
			Items: []auditlog.OperationLogDTO{{
				ID:     logID,
				Module: "user",
				Method: http.MethodPost,
			}},
			Pagination: auditlog.PaginationMeta{
				Total:    1,
				Page:     1,
				PageSize: 10,
			},
		},
	}
	checker := &stubPermChecker{allow: true}

	cs, cleanup := connectInMemoryTestClient(t, Deps{
		Users:     users,
		Roles:     roles,
		AuditLogs: auditLogs,
		Perms:     checker,
		Log:       slog.New(slog.NewTextHandler(io.Discard, nil)),
	}, userID, nil)
	defer cleanup()

	// 1. All tools must advertise ReadOnlyHint=true and OpenWorldHint=false.
	listed, err := cs.ListTools(ctx, &mcp.ListToolsParams{})
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(listed.Tools) != 3 {
		t.Fatalf("expected 3 tools, got %d", len(listed.Tools))
	}
	for _, tool := range listed.Tools {
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Fatalf("tool %q missing ReadOnlyHint=true: %+v", tool.Name, tool.Annotations)
		}
		if tool.Annotations.OpenWorldHint == nil || *tool.Annotations.OpenWorldHint {
			t.Fatalf("tool %q expected OpenWorldHint=false: %+v", tool.Name, tool.Annotations)
		}
	}

	// 2. list_users forwards normalized inputs and checks user:read.
	userRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "list_users",
		Arguments: map[string]any{
			"page":   2,
			"limit":  10,
			"search": "  alice  ",
			"status": " ACTIVE ",
		},
	})
	if err != nil || userRes.IsError {
		t.Fatalf("list_users failed: err=%v res=%+v", err, userRes)
	}
	if users.gotQuery.Search != "alice" || users.gotQuery.Status != user.StatusActive || users.gotQuery.Page != 2 || users.gotQuery.PageSize != 10 {
		t.Fatalf("unexpected user query forwarded: %+v", users.gotQuery)
	}
	if !strings.Contains(toolResultText(t, userRes), "alice@example.com") {
		t.Fatalf("unexpected list_users payload: %s", toolResultText(t, userRes))
	}

	// 3. list_roles checks role:read and returns roles JSON.
	roleRes, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_roles"})
	if err != nil || roleRes.IsError {
		t.Fatalf("list_roles failed: err=%v res=%+v", err, roleRes)
	}
	if !strings.Contains(toolResultText(t, roleRes), "auditor") {
		t.Fatalf("unexpected list_roles payload: %s", toolResultText(t, roleRes))
	}

	// 4. list_audit_logs normalizes method/status and checks audit_log:read.
	auditRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "list_audit_logs",
		Arguments: map[string]any{
			"page":   1,
			"limit":  10,
			"search": " /api/v1/users ",
			"module": " user ",
			"method": "post",
			"status": "FAILED",
		},
	})
	if err != nil || auditRes.IsError {
		t.Fatalf("list_audit_logs failed: err=%v res=%+v", err, auditRes)
	}
	if auditLogs.gotFilter.Search != "/api/v1/users" ||
		auditLogs.gotFilter.Module != "user" ||
		auditLogs.gotFilter.Method != http.MethodPost ||
		auditLogs.gotFilter.Status != "failed" {
		t.Fatalf("unexpected audit filter forwarded: %+v", auditLogs.gotFilter)
	}

	wantPerms := []string{"user:read", "role:read", "audit_log:read"}
	if len(checker.checked) != len(wantPerms) {
		t.Fatalf("checked permissions = %v, want %v", checker.checked, wantPerms)
	}
	for i, want := range wantPerms {
		if checker.checked[i] != want {
			t.Fatalf("checked[%d] = %q, want %q", i, checker.checked[i], want)
		}
	}

	// 5. Invalid inputs return validation tool errors instead of passing through.
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"list_users", map[string]any{"page": 10001}},
		{"list_users", map[string]any{"limit": 101}},
		{"list_users", map[string]any{"search": strings.Repeat("a", 101)}},
		{"list_users", map[string]any{"status": "deleted"}},
		{"list_audit_logs", map[string]any{"page": -1}},
		{"list_audit_logs", map[string]any{"limit": 101}},
		{"list_audit_logs", map[string]any{"module": strings.Repeat("m", 65)}},
		{"list_audit_logs", map[string]any{"method": "CONNECT"}},
		{"list_audit_logs", map[string]any{"status": "unknown"}},
	} {
		res, callErr := cs.CallTool(ctx, &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
		if callErr != nil {
			t.Fatalf("unexpected protocol error for %s(%v): %v", tc.tool, tc.args, callErr)
		}
		if !res.IsError || !strings.Contains(toolResultText(t, res), apperr.CodeValidationFailed) {
			t.Fatalf("expected VALIDATION_FAILED tool error for %s(%v), got IsError=%v text=%q",
				tc.tool, tc.args, res.IsError, toolResultText(t, res))
		}
	}
}

func TestMCPToolInternalErrorsAreRedacted(t *testing.T) {
	ctx := context.Background()
	secretCause := "pgx: password authentication failed for postgres://admin:secret@10.0.0.5/prod"
	deps := Deps{
		Users:     &stubUserLister{err: apperr.Internal(errors.New(secretCause))},
		Roles:     &stubRoleLister{err: errors.New(secretCause)},
		AuditLogs: &stubAuditLogLister{},
		Perms:     &stubPermChecker{allow: true},
		Log:       slog.New(slog.NewTextHandler(io.Discard, nil)),
	}

	cs, cleanup := connectInMemoryTestClient(t, deps, uuid.New(), nil)
	defer cleanup()

	for _, toolName := range []string{"list_users", "list_roles"} {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: toolName})
		if err != nil {
			t.Fatalf("CallTool(%s) returned protocol error: %v", toolName, err)
		}
		text := toolResultText(t, res)
		if !res.IsError {
			t.Fatalf("expected IsError=true for %s", toolName)
		}
		if strings.Contains(text, secretCause) || strings.Contains(text, "10.0.0.5") {
			t.Fatalf("tool %s leaked internal error cause: %q", toolName, text)
		}
		if !strings.Contains(text, apperr.CodeInternal) {
			t.Fatalf("expected INTERNAL_ERROR in redacted error, got %q", text)
		}
	}
}

type headerRoundTripper struct {
	base   http.RoundTripper
	header func() string
}

func (rt *headerRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	if authz := rt.header(); authz != "" {
		clone.Header.Set("Authorization", authz)
	}
	return rt.base.RoundTrip(clone)
}

func TestHTTPHandlerStatelessPerRequestAuthAndNoSessionHijacking(t *testing.T) {
	ctx := context.Background()
	jwtMgr := newMCPTestJWTManager(t)
	res := newMCPTestResponder(t)
	userA := uuid.New()
	userB := uuid.New()

	kv := &stubKeyValidator{
		fn: func(_ context.Context, rawKey string) (apikey.ValidatedKey, error) {
			switch rawKey {
			case "sk_userA_full":
				return apikey.ValidatedKey{KeyID: uuid.New(), UserID: userA, Scopes: []string{"*"}}, nil
			case "sk_userA_roles_only":
				return apikey.ValidatedKey{KeyID: uuid.New(), UserID: userA, Scopes: []string{"role:read"}}, nil
			case "sk_userB_roles_only":
				return apikey.ValidatedKey{KeyID: uuid.New(), UserID: userB, Scopes: []string{"role:read"}}, nil
			default:
				return apikey.ValidatedKey{}, apperr.Unauthorized(apikey.CodeInvalidKey, "invalid api key")
			}
		},
	}

	checker := &stubPermChecker{
		allowFn: func(uid uuid.UUID, code string) (bool, error) {
			// Only userA has user:read; both have role:read.
			if code == "role:read" {
				return true, nil
			}
			return uid == userA && code == "user:read", nil
		},
	}

	mcpHandler := NewHTTPHandler(Deps{
		Users: &stubUserLister{resp: user.ListResponse{
			Items: []user.DTO{{ID: userA, Email: "a@example.com"}},
		}},
		Roles:     &stubRoleLister{resp: []role.DTO{{ID: uuid.New(), Code: "viewer", Name: "Viewer"}}},
		AuditLogs: &stubAuditLogLister{},
		Perms:     checker,
		Log:       slog.New(slog.NewTextHandler(io.Discard, nil)),
	})

	srv := httptest.NewServer(AuthenticateMCP(jwtMgr, kv, res)(mcpHandler))
	defer srv.Close()

	// 1. Unauthenticated requests are rejected with 401 JSON.
	unauthReq, err := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL, strings.NewReader(`{}`))
	if err != nil {
		t.Fatalf("NewRequestWithContext: %v", err)
	}
	unauthResp, err := http.DefaultClient.Do(unauthReq)
	if err != nil {
		t.Fatalf("unauthenticated request failed: %v", err)
	}
	unauthResp.Body.Close()
	if unauthResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for missing auth, got %d", unauthResp.StatusCode)
	}

	// 2. Standalone SSE GET is rejected with 405 in Stateless mode (no WriteTimeout conflict).
	getReq, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatalf("NewRequestWithContext GET: %v", err)
	}
	getReq.Header.Set("Authorization", "Bearer sk_userA_full")
	getReq.Header.Set("Accept", "text/event-stream")
	getResp, err := http.DefaultClient.Do(getReq)
	if err != nil {
		t.Fatalf("GET request failed: %v", err)
	}
	getResp.Body.Close()
	if getResp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for GET in stateless mode, got %d", getResp.StatusCode)
	}

	// 2a. Requests arriving via loopback with a reverse-proxied public Host header are accepted.
	proxiedReq, err := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	if err != nil {
		t.Fatalf("NewRequestWithContext proxied: %v", err)
	}
	proxiedReq.Host = "console.example.com"
	proxiedReq.Header.Set("Authorization", "Bearer sk_userA_full")
	proxiedReq.Header.Set("Content-Type", "application/json")
	proxiedReq.Header.Set("Accept", "application/json, text/event-stream")
	proxiedResp, err := http.DefaultClient.Do(proxiedReq)
	if err != nil {
		t.Fatalf("proxied request failed: %v", err)
	}
	proxiedResp.Body.Close()
	if proxiedResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for reverse-proxied Host header over loopback, got %d", proxiedResp.StatusCode)
	}

	// 3. Dynamic token client: initialize with sk_userA_full, then downgrade token per-request.
	currentToken := "Bearer sk_userA_full"
	httpClient := &http.Client{
		Transport: &headerRoundTripper{
			base:   http.DefaultTransport,
			header: func() string { return currentToken },
		},
	}

	client := mcp.NewClient(&mcp.Implementation{Name: "http-client", Version: "1.0.0"}, nil)
	cs, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:             srv.URL,
		HTTPClient:           httpClient,
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatalf("StreamableClientTransport Connect: %v", err)
	}
	defer cs.Close()

	// Session must be stateless (no Mcp-Session-Id retained).
	if cs.ID() != "" {
		t.Fatalf("expected empty stateless session ID, got %q", cs.ID())
	}

	// Full scope succeeds on list_users.
	okRes, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_users"})
	if err != nil || okRes.IsError {
		t.Fatalf("list_users with full scope failed: err=%v res=%+v", err, okRes)
	}

	// Switch to restricted API key: must NOT inherit initialize's ["*"] scope!
	currentToken = "Bearer sk_userA_roles_only"
	deniedRes, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_users"})
	if err != nil {
		t.Fatalf("unexpected protocol error: %v", err)
	}
	if !deniedRes.IsError || !strings.Contains(toolResultText(t, deniedRes), apperr.CodeForbidden) {
		t.Fatalf("expected FORBIDDEN when downgraded to role:read key, got IsError=%v text=%q",
			deniedRes.IsError, toolResultText(t, deniedRes))
	}

	// Switch to userB: even if userB tries list_users with a forged Mcp-Session-Id,
	// stateless per-request auth evaluates userB's identity and scopes, never userA's.
	currentToken = "Bearer sk_userB_roles_only"
	hijackRes, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_users"})
	if err != nil {
		t.Fatalf("unexpected protocol error: %v", err)
	}
	if !hijackRes.IsError || !strings.Contains(toolResultText(t, hijackRes), apperr.CodeForbidden) {
		t.Fatalf("expected FORBIDDEN for userB, got IsError=%v text=%q", hijackRes.IsError, toolResultText(t, hijackRes))
	}

	// Valid JWT works on list_roles as well.
	jwtToken, err := jwtMgr.IssueAccessToken(userB, security.RoleUser, time.Now().UTC())
	if err != nil {
		t.Fatalf("IssueAccessToken: %v", err)
	}
	currentToken = "Bearer " + jwtToken
	roleRes, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_roles"})
	if err != nil || roleRes.IsError {
		t.Fatalf("list_roles with JWT failed: err=%v res=%+v", err, roleRes)
	}
	var rolesOut []role.DTO
	if err := json.Unmarshal([]byte(toolResultText(t, roleRes)), &rolesOut); err != nil {
		t.Fatalf("unmarshal list_roles result: %v", err)
	}
	if len(rolesOut) != 1 || rolesOut[0].Code != "viewer" {
		t.Fatalf("unexpected list_roles output: %+v", rolesOut)
	}
}
