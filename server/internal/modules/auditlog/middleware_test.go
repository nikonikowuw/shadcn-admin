package auditlog

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/auditlog/internal/auditlogdb"
	"tianshu/server/internal/platform/middleware"
	"tianshu/server/internal/platform/security"
)

type memoryWriter struct {
	mu     sync.Mutex
	ops    []auditlogdb.InsertOperationLogParams
	logins []auditlogdb.InsertLoginLogParams
}

func (m *memoryWriter) InsertOperationLog(_ context.Context, arg *auditlogdb.InsertOperationLogParams) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ops = append(m.ops, *arg)
	return nil
}

func (m *memoryWriter) InsertLoginLog(_ context.Context, arg *auditlogdb.InsertLoginLogParams) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.logins = append(m.logins, *arg)
	return nil
}

func TestMiddlewareCapturesWriteAndScrubsSecrets(t *testing.T) {
	writer := &memoryWriter{}
	recorder := NewRecorder(writer, nil, 16)

	workerCtx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		recorder.Worker()(workerCtx)
		close(done)
	}()

	ipResolver, err := middleware.NewIPResolver(nil)
	if err != nil {
		t.Fatalf("new ip resolver: %v", err)
	}

	actorID := uuid.New()
	handler := Middleware(recorder, ipResolver)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.WithContext(security.WithPrincipal(r.Context(), security.Principal{
			UserID: actorID,
			Role:   "admin",
		}))
		_ = r
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))

	// GET should be ignored.
	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/users", http.NoBody)
	handler.ServeHTTP(httptest.NewRecorder(), getReq)

	// POST should be recorded with password redacted.
	postReq := httptest.NewRequest(http.MethodPost, "/api/v1/users", bytes.NewBufferString(`{"email":"a@b.com","password":"secret123"}`))
	postReq.RemoteAddr = "127.0.0.1:12345"
	handler.ServeHTTP(httptest.NewRecorder(), postReq)

	// Login failure should be recorded into login_logs.
	loginHandler := Middleware(recorder, ipResolver)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"code":"INVALID_CREDENTIALS","message":"invalid email or password"}`))
	}))
	loginReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(`{"email":"a@b.com","password":"wrong"}`))
	loginReq.RemoteAddr = "127.0.0.1:12345"
	loginHandler.ServeHTTP(httptest.NewRecorder(), loginReq)

	// Cancel worker and verify graceful drain persists all queued records.
	cancel()
	<-done

	writer.mu.Lock()
	defer writer.mu.Unlock()

	if len(writer.ops) != 1 {
		t.Fatalf("expected 1 operation log, got %d", len(writer.ops))
	}
	op := writer.ops[0]
	if op.UserID == nil || *op.UserID != actorID {
		t.Fatalf("expected actor user id %s, got %v", actorID, op.UserID)
	}
	if op.Module != "users" || op.Action != "create" {
		t.Fatalf("unexpected module/action: %s/%s", op.Module, op.Action)
	}
	if bytes.Contains([]byte(op.RequestBody), []byte("secret123")) {
		t.Fatalf("expected password to be redacted, got %s", op.RequestBody)
	}
	if !bytes.Contains([]byte(op.RequestBody), []byte("[REDACTED]")) {
		t.Fatalf("expected [REDACTED] marker in request body, got %s", op.RequestBody)
	}

	if len(writer.logins) != 1 {
		t.Fatalf("expected 1 login log, got %d", len(writer.logins))
	}
	lg := writer.logins[0]
	if lg.Event != "login" || lg.Status != "failed" || lg.Email != "a@b.com" {
		t.Fatalf("unexpected login log: %+v", lg)
	}
	if lg.FailReason != "invalid email or password" {
		t.Fatalf("unexpected fail reason: %q", lg.FailReason)
	}
}
