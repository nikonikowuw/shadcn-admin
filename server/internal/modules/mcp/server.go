package mcp

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"tianshu/server/internal/modules/auditlog"
	"tianshu/server/internal/modules/item"
	"tianshu/server/internal/modules/role"
	"tianshu/server/internal/modules/user"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/security"
)

// Deps bundles the read-only business services exposed through MCP tools.
type Deps struct {
	Items     *item.Service
	Users     *user.Service
	Roles     *role.Service
	AuditLogs *auditlog.Service
	Perms     PermissionChecker
}

// NewHTTPHandler constructs a Streamable HTTP handler for the MCP server.
func NewHTTPHandler(deps Deps) http.Handler {
	srv := mcp.NewServer(&mcp.Implementation{
		Name:    "tianshu-admin-mcp",
		Version: "1.0.0",
	}, nil)

	registerItemTools(srv, deps)
	registerUserTools(srv, deps)
	registerRoleTools(srv, deps)
	registerAuditLogTools(srv, deps)

	return mcp.NewStreamableHTTPHandler(func(_ *http.Request) *mcp.Server {
		return srv
	}, nil)
}

type listItemsInput struct {
	Page   int    `json:"page,omitempty" jsonschema:"Page number (1-based, default 1)"`
	Limit  int    `json:"limit,omitempty" jsonschema:"Page size (default 20, max 100)"`
	Search string `json:"search,omitempty" jsonschema:"Search keyword in item title or description"`
	Status string `json:"status,omitempty" jsonschema:"Filter by status: draft, active, or archived"`
}

type getByIDInput struct {
	ID string `json:"id" jsonschema:"UUID of the record to fetch"`
}

type listUsersInput struct {
	Page   int    `json:"page,omitempty" jsonschema:"Page number (1-based, default 1)"`
	Limit  int    `json:"limit,omitempty" jsonschema:"Page size (default 20, max 100)"`
	Search string `json:"search,omitempty" jsonschema:"Search keyword in username, email, or nickname"`
	Status string `json:"status,omitempty" jsonschema:"Filter by user status: active or disabled"`
}

type emptyInput struct{}

type listAuditLogsInput struct {
	Page   int    `json:"page,omitempty" jsonschema:"Page number (1-based, default 1)"`
	Limit  int    `json:"limit,omitempty" jsonschema:"Page size (default 20, max 100)"`
	Search string `json:"search,omitempty" jsonschema:"Search keyword in path, action, or error message"`
	Module string `json:"module,omitempty" jsonschema:"Filter by module name"`
	Method string `json:"method,omitempty" jsonschema:"Filter by HTTP method (GET, POST, PUT, PATCH, DELETE)"`
	Status string `json:"status,omitempty" jsonschema:"Filter by status (e.g. 2xx, 4xx, 5xx)"`
}

func registerItemTools(srv *mcp.Server, deps Deps) {
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_items",
		Description: "List items with optional pagination, search keyword, and status filter.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listItemsInput) (*mcp.CallToolResult, any, error) {
		if err := checkToolPermission(ctx, deps.Perms, "item:read"); err != nil {
			return nil, nil, err
		}
		principal, _ := security.PrincipalFromContext(ctx)
		resp, err := deps.Items.List(ctx, principal, &item.ListQuery{
			Page:     in.Page,
			PageSize: in.Limit,
			Status:   in.Status,
		})
		if err != nil {
			return nil, nil, err
		}
		return jsonTextResult(resp)
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "get_item",
		Description: "Get a single item by its UUID.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in getByIDInput) (*mcp.CallToolResult, any, error) {
		if err := checkToolPermission(ctx, deps.Perms, "item:read"); err != nil {
			return nil, nil, err
		}
		id, err := uuid.Parse(in.ID)
		if err != nil {
			return nil, nil, apperr.BadRequest(apperr.CodeValidationFailed, "invalid item id")
		}
		principal, _ := security.PrincipalFromContext(ctx)
		resp, err := deps.Items.Get(ctx, principal, id)
		if err != nil {
			return nil, nil, err
		}
		return jsonTextResult(resp)
	})
}

func registerUserTools(srv *mcp.Server, deps Deps) {
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_users",
		Description: "List admin users with optional pagination, search keyword, and status filter.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listUsersInput) (*mcp.CallToolResult, any, error) {
		if err := checkToolPermission(ctx, deps.Perms, "user:read"); err != nil {
			return nil, nil, err
		}
		resp, err := deps.Users.List(ctx, user.ListQuery{
			Search:   in.Search,
			Status:   in.Status,
			Page:     in.Page,
			PageSize: in.Limit,
		})
		if err != nil {
			return nil, nil, err
		}
		return jsonTextResult(resp)
	})
}

func registerRoleTools(srv *mcp.Server, deps Deps) {
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_roles",
		Description: "List all RBAC roles configured in the system.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, any, error) {
		if err := checkToolPermission(ctx, deps.Perms, "role:read"); err != nil {
			return nil, nil, err
		}
		resp, err := deps.Roles.List(ctx)
		if err != nil {
			return nil, nil, err
		}
		return jsonTextResult(resp)
	})
}

func registerAuditLogTools(srv *mcp.Server, deps Deps) {
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_audit_logs",
		Description: "List operation audit logs with optional pagination, username, HTTP method, and status filters.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listAuditLogsInput) (*mcp.CallToolResult, any, error) {
		if err := checkToolPermission(ctx, deps.Perms, "auditlog:read"); err != nil {
			return nil, nil, err
		}
		resp, err := deps.AuditLogs.ListOperationLogs(ctx, &auditlog.OperationLogFilter{
			Page:   in.Page,
			Limit:  in.Limit,
			Search: in.Search,
			Module: in.Module,
			Method: in.Method,
			Status: in.Status,
		})
		if err != nil {
			return nil, nil, err
		}
		return jsonTextResult(resp)
	})
}

func jsonTextResult(v any) (*mcp.CallToolResult, any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, nil, err
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: string(b)},
		},
	}, nil, nil
}
