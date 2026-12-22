package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"tianshu/server/internal/modules/auditlog"
	"tianshu/server/internal/modules/role"
	"tianshu/server/internal/modules/user"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/security"
)

const (
	maxMCPPage         = 10000
	maxMCPPageSize     = 100
	maxMCPSearchLength = 100
	maxMCPModuleLength = 64
)

// UserLister lists admin users for MCP read-only tools.
type UserLister interface {
	List(ctx context.Context, query user.ListQuery) (user.ListResponse, error)
}

// RoleLister lists RBAC roles for MCP read-only tools.
type RoleLister interface {
	List(ctx context.Context) ([]role.DTO, error)
}

// AuditLogLister lists operation audit logs for MCP read-only tools.
type AuditLogLister interface {
	ListOperationLogs(ctx context.Context, f *auditlog.OperationLogFilter) (auditlog.OperationLogListResponse, error)
}

// Deps bundles the read-only business services exposed through MCP tools.
type Deps struct {
	Users     UserLister
	Roles     RoleLister
	AuditLogs AuditLogLister
	Perms     security.PermissionChecker
	Log       *slog.Logger
}

// NewHTTPHandler constructs a stateless Streamable HTTP handler for the MCP server.
// Stateless mode binds each tool call to the originating HTTP request's auth context,
// preventing cross-request session hijacking and long-lived SSE WriteTimeout conflicts.
func NewHTTPHandler(deps Deps) http.Handler {
	validateDeps(&deps)
	if deps.Log == nil {
		deps.Log = slog.Default()
	}

	srv := newServer(deps)

	return mcp.NewStreamableHTTPHandler(func(_ *http.Request) *mcp.Server {
		return srv
	}, &mcp.StreamableHTTPOptions{
		Stateless:    true,
		JSONResponse: true,
		Logger:       deps.Log,
		// Reverse proxies and localhost sidecars connect over 127.0.0.1 with a public Host header;
		// AuthenticateMCP enforces Bearer token auth ahead of this handler so DNS rebinding cannot bypass auth.
		DisableLocalhostProtection: true,
	})
}

func newServer(deps Deps) *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{
		Name:    "tianshu-admin-mcp",
		Version: "1.0.0",
	}, nil)

	registerUserTools(srv, deps)
	registerRoleTools(srv, deps)
	registerAuditLogTools(srv, deps)

	return srv
}

func validateDeps(deps *Deps) {
	if deps.Users == nil {
		panic("mcp: Users dependency must not be nil")
	}
	if deps.Roles == nil {
		panic("mcp: Roles dependency must not be nil")
	}
	if deps.AuditLogs == nil {
		panic("mcp: AuditLogs dependency must not be nil")
	}
	if deps.Perms == nil {
		panic("mcp: Perms dependency must not be nil")
	}
}

type listUsersInput struct {
	Page   int    `json:"page,omitempty" jsonschema:"Page number (1-10000, default 1)"`
	Limit  int    `json:"limit,omitempty" jsonschema:"Page size (1-100, default 20)"`
	Search string `json:"search,omitempty" jsonschema:"Search keyword in email or display_name (max 100 chars)"`
	Status string `json:"status,omitempty" jsonschema:"Filter by user status: active or disabled"`
}

type emptyInput struct{}

type listAuditLogsInput struct {
	Page   int    `json:"page,omitempty" jsonschema:"Page number (1-10000, default 1)"`
	Limit  int    `json:"limit,omitempty" jsonschema:"Page size (1-100, default 20)"`
	Search string `json:"search,omitempty" jsonschema:"Search keyword in path, request_id, client_ip, or error_message (max 100 chars)"`
	Module string `json:"module,omitempty" jsonschema:"Filter by module name (max 64 chars)"`
	Method string `json:"method,omitempty" jsonschema:"Filter by HTTP method (GET, POST, PUT, PATCH, DELETE)"`
	Status string `json:"status,omitempty" jsonschema:"Filter by status: success or failed"`
}

func readOnlyToolAnnotations() *mcp.ToolAnnotations {
	openWorld := false
	return &mcp.ToolAnnotations{
		ReadOnlyHint:  true,
		OpenWorldHint: &openWorld,
	}
}

func registerUserTools(srv *mcp.Server, deps Deps) {
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_users",
		Description: "List admin users with optional pagination, search keyword (email or display_name), and status filter.",
		Annotations: readOnlyToolAnnotations(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listUsersInput) (*mcp.CallToolResult, any, error) {
		if err := checkToolPermission(ctx, deps.Perms, "user:read"); err != nil {
			return nil, nil, sanitizeToolError(ctx, deps.Log, err)
		}
		query, err := validateListUsersInput(in)
		if err != nil {
			return nil, nil, sanitizeToolError(ctx, deps.Log, err)
		}
		resp, err := deps.Users.List(ctx, query)
		if err != nil {
			return nil, nil, sanitizeToolError(ctx, deps.Log, err)
		}
		return jsonTextResult(ctx, deps.Log, resp)
	})
}

func registerRoleTools(srv *mcp.Server, deps Deps) {
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_roles",
		Description: "List all RBAC roles configured in the system.",
		Annotations: readOnlyToolAnnotations(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, any, error) {
		if err := checkToolPermission(ctx, deps.Perms, "role:read"); err != nil {
			return nil, nil, sanitizeToolError(ctx, deps.Log, err)
		}
		resp, err := deps.Roles.List(ctx)
		if err != nil {
			return nil, nil, sanitizeToolError(ctx, deps.Log, err)
		}
		return jsonTextResult(ctx, deps.Log, resp)
	})
}

func registerAuditLogTools(srv *mcp.Server, deps Deps) {
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_audit_logs",
		Description: "List operation audit logs with optional pagination, search keyword (path, request_id, client_ip, or error_message), module, HTTP method, and status filters.",
		Annotations: readOnlyToolAnnotations(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listAuditLogsInput) (*mcp.CallToolResult, any, error) {
		if err := checkToolPermission(ctx, deps.Perms, "audit_log:read"); err != nil {
			return nil, nil, sanitizeToolError(ctx, deps.Log, err)
		}
		filter, err := validateListAuditLogsInput(&in)
		if err != nil {
			return nil, nil, sanitizeToolError(ctx, deps.Log, err)
		}
		resp, err := deps.AuditLogs.ListOperationLogs(ctx, filter)
		if err != nil {
			return nil, nil, sanitizeToolError(ctx, deps.Log, err)
		}
		return jsonTextResult(ctx, deps.Log, resp)
	})
}

func validateListArgs(page, limit int, rawSearch string) (string, error) {
	if page < 0 || page > maxMCPPage {
		return "", apperr.BadRequest(apperr.CodeValidationFailed, fmt.Sprintf("page must be between 1 and %d", maxMCPPage))
	}
	if limit < 0 || limit > maxMCPPageSize {
		return "", apperr.BadRequest(apperr.CodeValidationFailed, fmt.Sprintf("limit must be between 1 and %d", maxMCPPageSize))
	}
	search := strings.TrimSpace(rawSearch)
	if utf8.RuneCountInString(search) > maxMCPSearchLength {
		return "", apperr.BadRequest(apperr.CodeValidationFailed, fmt.Sprintf("search must not exceed %d characters", maxMCPSearchLength))
	}
	return search, nil
}

func validateListUsersInput(in listUsersInput) (user.ListQuery, error) {
	search, err := validateListArgs(in.Page, in.Limit, in.Search)
	if err != nil {
		return user.ListQuery{}, err
	}
	status := strings.ToLower(strings.TrimSpace(in.Status))
	if status != "" && status != user.StatusActive && status != user.StatusDisabled {
		return user.ListQuery{}, apperr.BadRequest(apperr.CodeValidationFailed, "status must be active or disabled")
	}
	return user.ListQuery{
		Search:   search,
		Status:   status,
		Page:     in.Page,
		PageSize: in.Limit,
	}, nil
}

func validateListAuditLogsInput(in *listAuditLogsInput) (*auditlog.OperationLogFilter, error) {
	search, err := validateListArgs(in.Page, in.Limit, in.Search)
	if err != nil {
		return nil, err
	}
	module := strings.TrimSpace(in.Module)
	if utf8.RuneCountInString(module) > maxMCPModuleLength {
		return nil, apperr.BadRequest(apperr.CodeValidationFailed, fmt.Sprintf("module must not exceed %d characters", maxMCPModuleLength))
	}
	method := strings.ToUpper(strings.TrimSpace(in.Method))
	switch method {
	case "", http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return nil, apperr.BadRequest(apperr.CodeValidationFailed, "method must be one of GET, POST, PUT, PATCH, DELETE")
	}
	status := strings.ToLower(strings.TrimSpace(in.Status))
	if status != "" && status != "success" && status != "failed" {
		return nil, apperr.BadRequest(apperr.CodeValidationFailed, "status must be success or failed")
	}
	return &auditlog.OperationLogFilter{
		Page:   in.Page,
		Limit:  in.Limit,
		Search: search,
		Module: module,
		Method: method,
		Status: status,
	}, nil
}

func jsonTextResult(ctx context.Context, log *slog.Logger, v any) (*mcp.CallToolResult, any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, nil, sanitizeToolError(ctx, log, err)
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: string(b)},
		},
	}, nil, nil
}

// sanitizeToolError prevents internal error causes (such as raw SQL errors) from being
// serialized into CallToolResult.Content by the MCP SDK.
func sanitizeToolError(ctx context.Context, log *slog.Logger, err error) error {
	if err == nil {
		return nil
	}
	if appErr, ok := apperr.As(err); ok && appErr.HTTPStatus >= 400 && appErr.HTTPStatus < 500 {
		return fmt.Errorf("%s: %s", appErr.Code, appErr.Message)
	}
	if log == nil {
		log = slog.Default()
	}
	log.ErrorContext(ctx, "mcp tool execution failed", slog.Any("error", err))
	return fmt.Errorf("%s: internal server error", apperr.CodeInternal)
}
