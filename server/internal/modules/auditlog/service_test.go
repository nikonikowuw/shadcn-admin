package auditlog

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"tianshu/server/internal/modules/auditlog/internal/auditlogdb"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/i18n"
)

type stubStore struct {
	lastOpFilter    *OperationLogFilter
	lastLoginFilter LoginLogFilter
	opItem          OperationLogDTO
	opErr           error
	loginItem       LoginLogDTO
	loginErr        error
}

func (s *stubStore) ListOperationLogs(_ context.Context, f *OperationLogFilter) ([]OperationLogDTO, int64, error) {
	cp := *f
	s.lastOpFilter = &cp
	return []OperationLogDTO{s.opItem}, 1, nil
}

func (s *stubStore) GetOperationLogByID(_ context.Context, _ uuid.UUID) (OperationLogDTO, error) {
	if s.opErr != nil {
		return OperationLogDTO{}, s.opErr
	}
	return s.opItem, nil
}

func (s *stubStore) ListLoginLogs(_ context.Context, f LoginLogFilter) ([]LoginLogDTO, int64, error) {
	s.lastLoginFilter = f
	return []LoginLogDTO{s.loginItem}, 1, nil
}

func (s *stubStore) GetLoginLogByID(_ context.Context, _ uuid.UUID) (LoginLogDTO, error) {
	if s.loginErr != nil {
		return LoginLogDTO{}, s.loginErr
	}
	return s.loginItem, nil
}

func newTestCatalog(t *testing.T) *i18n.Catalog {
	t.Helper()
	def, err := i18n.DefaultBundles()
	if err != nil {
		t.Fatalf("DefaultBundles: %v", err)
	}
	mod, err := LocaleBundles()
	if err != nil {
		t.Fatalf("LocaleBundles: %v", err)
	}
	cat, err := i18n.NewCatalog(append(def, mod...)...)
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}
	return cat
}

func TestServiceNormalizationAndNotFoundMapping(t *testing.T) {
	ctx := context.Background()
	store := &stubStore{
		opErr:    apperr.NotFound(apperr.CodeNotFound, "not found"),
		loginErr: apperr.NotFound(apperr.CodeNotFound, "not found"),
	}
	svc := NewService(store)

	opResp, err := svc.ListOperationLogs(ctx, &OperationLogFilter{
		Search: "  /users  ",
		Module: "  users ",
		Method: "post",
		Status: "SUCCESS",
		Page:   999999,
		Limit:  500,
	})
	if err != nil {
		t.Fatalf("ListOperationLogs: %v", err)
	}
	if opResp.Page != maxAuditPage || opResp.Limit != 20 {
		t.Fatalf("expected clamped page=%d limit=20, got page=%d limit=%d", maxAuditPage, opResp.Page, opResp.Limit)
	}
	if store.lastOpFilter.Method != "POST" || store.lastOpFilter.Status != "success" || store.lastOpFilter.Search != "/users" {
		t.Fatalf("unexpected normalized op filter: %+v", store.lastOpFilter)
	}

	loginResp, err := svc.ListLoginLogs(ctx, LoginLogFilter{
		Search: " alice ",
		Event:  "LOGIN",
		Status: "FAILED",
		Page:   0,
		Limit:  0,
	})
	if err != nil {
		t.Fatalf("ListLoginLogs: %v", err)
	}
	if loginResp.Page != 1 || loginResp.Limit != 20 {
		t.Fatalf("expected page=1 limit=20, got page=%d limit=%d", loginResp.Page, loginResp.Limit)
	}
	if store.lastLoginFilter.Event != "login" || store.lastLoginFilter.Status != "failed" {
		t.Fatalf("unexpected normalized login filter: %+v", store.lastLoginFilter)
	}

	if _, err := svc.GetOperationLog(ctx, uuid.New()); !isAppErrCode(err, CodeOperationLogNotFound) {
		t.Fatalf("expected %s, got %v", CodeOperationLogNotFound, err)
	}
	if _, err := svc.GetLoginLog(ctx, uuid.New()); !isAppErrCode(err, CodeLoginLogNotFound) {
		t.Fatalf("expected %s, got %v", CodeLoginLogNotFound, err)
	}
}

func TestHandlerQueryValidationAndRBAC(t *testing.T) {
	store := &stubStore{
		opItem: OperationLogDTO{ID: uuid.New(), Method: "POST", Path: "/api/v1/users"},
	}
	svc := NewService(store)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	res := httpx.NewResponder(log, newTestCatalog(t))

	var requiredPerm string
	allowPerm := true
	authMW := func(next http.Handler) http.Handler { return next }
	permMW := func(code string) func(http.Handler) http.Handler {
		requiredPerm = code
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !allowPerm {
					res.WriteError(w, r, apperr.Forbidden(apperr.CodeForbidden, "forbidden"))
					return
				}
				next.ServeHTTP(w, r)
			})
		}
	}

	h := NewHandler(svc, res, authMW, permMW)
	r := chi.NewRouter()
	h.RegisterRoutes(r)

	if requiredPerm != "audit_log:read" {
		t.Fatalf("expected permission code audit_log:read, got %q", requiredPerm)
	}

	// Unparsable query type must return 400 BAD_REQUEST.
	badParseRec := httptest.NewRecorder()
	r.ServeHTTP(badParseRec, httptest.NewRequest(http.MethodGet, "/audit-logs/operations?page=abc", nil))
	if badParseRec.Code != http.StatusBadRequest {
		t.Fatalf("GET ?page=abc expected 400, got %d: %s", badParseRec.Code, badParseRec.Body.String())
	}

	// Constraint violations must return 422 VALIDATION_FAILED via BindQuery.
	badCases := []string{
		"/audit-logs/operations?page=10001",
		"/audit-logs/operations?limit=101",
		"/audit-logs/operations?method=TRACE",
		"/audit-logs/operations?status=unknown",
		"/audit-logs/logins?event=hack",
		"/audit-logs/logins?status=200",
	}
	for _, target := range badCases {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("GET %s expected 422, got %d: %s", target, rec.Code, rec.Body.String())
		}
		var errBody apperr.AppError
		if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil {
			t.Fatalf("decode 422 body: %v", err)
		}
		if errBody.Code != apperr.CodeValidationFailed {
			t.Fatalf("GET %s expected %s, got %+v", target, apperr.CodeValidationFailed, errBody)
		}
	}

	// Valid query succeeds.
	okRec := httptest.NewRecorder()
	r.ServeHTTP(okRec, httptest.NewRequest(http.MethodGet, "/audit-logs/operations?method=post&status=success&page=2&limit=50", nil))
	if okRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", okRec.Code, okRec.Body.String())
	}

	// Missing permission returns 403.
	allowPerm = false
	forbidRec := httptest.NewRecorder()
	r.ServeHTTP(forbidRec, httptest.NewRequest(http.MethodGet, "/audit-logs/operations", nil))
	if forbidRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", forbidRec.Code)
	}
}

func TestRecorderDropCounterAndCleanupWorker(t *testing.T) {
	writer := &memoryWriter{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	recorder := NewRecorder(writer, log, 1)

	// Fill capacity=1 without running worker, second and third records must drop cleanly.
	recorder.RecordOperation(&auditlogdb.InsertOperationLogParams{Path: "/1", Action: "create", Method: "POST"})
	recorder.RecordOperation(&auditlogdb.InsertOperationLogParams{Path: "/2", Action: "create", Method: "POST"})
	recorder.RecordLogin(&auditlogdb.InsertLoginLogParams{Event: "login", Status: "failed"})

	if got := recorder.Dropped(); got != 2 {
		t.Fatalf("expected Dropped() == 2, got %d", got)
	}

	var purged atomic.Int64
	purger := retentionPurgerFunc(func(_ context.Context, _ time.Time) (int64, error) {
		purged.Add(1)
		return 5, nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		NewCleanupWorker(purger, log, 10*time.Millisecond, 24*time.Hour)(ctx)
		close(done)
	}()

	deadline := time.Now().Add(500 * time.Millisecond)
	for purged.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done

	if purged.Load() == 0 {
		t.Fatal("expected cleanup worker to invoke purger")
	}
}

type retentionPurgerFunc func(ctx context.Context, cutoff time.Time) (int64, error)

func (f retentionPurgerFunc) PurgeBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	return f(ctx, cutoff)
}
