package mcp

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"tianshu/server/internal/modules/auditlog"
	"tianshu/server/internal/platform/security"
)

type stubPermChecker struct {
	checked []string
	allow   bool
}

func (s *stubPermChecker) HasPermission(_ context.Context, _ uuid.UUID, code string) (bool, error) {
	s.checked = append(s.checked, code)
	return s.allow, nil
}

type stubAuditStore struct{}

func (s *stubAuditStore) ListOperationLogs(_ context.Context, _ *auditlog.OperationLogFilter) ([]auditlog.OperationLogDTO, int64, error) {
	return []auditlog.OperationLogDTO{}, 0, nil
}

func (s *stubAuditStore) GetOperationLogByID(_ context.Context, _ uuid.UUID) (auditlog.OperationLogDTO, error) {
	return auditlog.OperationLogDTO{}, nil
}

func (s *stubAuditStore) ListLoginLogs(_ context.Context, _ auditlog.LoginLogFilter) ([]auditlog.LoginLogDTO, int64, error) {
	return []auditlog.LoginLogDTO{}, 0, nil
}

func (s *stubAuditStore) GetLoginLogByID(_ context.Context, _ uuid.UUID) (auditlog.LoginLogDTO, error) {
	return auditlog.LoginLogDTO{}, nil
}

func TestListAuditLogsToolChecksAuditLogReadPermission(t *testing.T) {
	ctx := context.Background()
	checker := &stubPermChecker{allow: true}
	auditSvc := auditlog.NewService(&stubAuditStore{})

	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1.0.0"}, nil)
	srv.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			ctx = security.WithPrincipal(ctx, security.Principal{
				UserID: uuid.New(),
				Role:   "auditor",
			})
			return next(ctx, method, req)
		}
	})
	registerAuditLogTools(srv, Deps{
		AuditLogs: auditSvc,
		Perms:     checker,
	})

	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := srv.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatalf("srv.Connect: %v", err)
	}
	defer serverSession.Close()

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("client.Connect: %v", err)
	}
	defer clientSession.Close()

	res, err := clientSession.CallTool(ctx, &mcp.CallToolParams{
		Name:      "list_audit_logs",
		Arguments: map[string]any{"page": 1, "limit": 10},
	})
	if err != nil {
		t.Fatalf("CallTool list_audit_logs error: %v", err)
	}
	if res.IsError {
		t.Fatalf("expected non-error tool result, got error: %+v", res.Content)
	}
	if len(checker.checked) != 1 || checker.checked[0] != "audit_log:read" {
		t.Fatalf("expected permission check for audit_log:read, got %v", checker.checked)
	}
}
