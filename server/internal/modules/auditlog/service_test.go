package auditlog

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"tianshu/server/internal/modules"
	"tianshu/server/internal/modules/auditlog/internal/auditlogdb"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/i18n"
	"tianshu/server/internal/platform/metrics"
)

type scriptedAuditWriter struct {
	calls    atomic.Int32
	failures int32
}

func (w *scriptedAuditWriter) InsertOperationLog(_ context.Context, _ *auditlogdb.InsertOperationLogParams) error {
	if w.calls.Add(1) <= w.failures {
		return errors.New("transient audit storage failure")
	}
	return nil
}

func (w *scriptedAuditWriter) InsertLoginLog(_ context.Context, _ *auditlogdb.InsertLoginLogParams) error {
	if w.calls.Add(1) <= w.failures {
		return errors.New("transient audit storage failure")
	}
	return nil
}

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

func (s *stubStore) ListLoginLogs(_ context.Context, f *LoginLogFilter) ([]LoginLogDTO, int64, error) {
	s.lastLoginFilter = *f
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
	mod, err := modules.LocaleBundles("auditlog")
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
	if opResp.Pagination.Page != maxAuditPage || opResp.Pagination.PageSize != 20 {
		t.Fatalf("expected clamped page=%d page_size=20, got page=%d page_size=%d", maxAuditPage, opResp.Pagination.Page, opResp.Pagination.PageSize)
	}
	if store.lastOpFilter.Method != "POST" || store.lastOpFilter.Status != "success" || store.lastOpFilter.Search != "/users" {
		t.Fatalf("unexpected normalized op filter: %+v", store.lastOpFilter)
	}

	loginResp, err := svc.ListLoginLogs(ctx, &LoginLogFilter{
		Search: " alice ",
		Event:  "LOGIN",
		Status: "FAILED",
		Page:   0,
		Limit:  0,
	})
	if err != nil {
		t.Fatalf("ListLoginLogs: %v", err)
	}
	if loginResp.Pagination.Page != 1 || loginResp.Pagination.PageSize != 20 {
		t.Fatalf("expected page=1 page_size=20, got page=%d page_size=%d", loginResp.Pagination.Page, loginResp.Pagination.PageSize)
	}
	if store.lastLoginFilter.Event != "login" || store.lastLoginFilter.Status != "failed" {
		t.Fatalf("unexpected normalized login filter: %+v", store.lastLoginFilter)
	}

	if _, err := svc.GetOperationLog(ctx, uuid.New()); !apperr.HasCode(err, CodeOperationLogNotFound) {
		t.Fatalf("expected %s, got %v", CodeOperationLogNotFound, err)
	}
	if _, err := svc.GetLoginLog(ctx, uuid.New()); !apperr.HasCode(err, CodeLoginLogNotFound) {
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

func TestTimeRangeValidationAndNormalization(t *testing.T) {
	store := &stubStore{
		opItem:    OperationLogDTO{ID: uuid.New(), Method: "POST", Path: "/api/v1/users"},
		loginItem: LoginLogDTO{ID: uuid.New(), Event: "login", Status: "success"},
	}
	svc := NewService(store)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	res := httpx.NewResponder(log, newTestCatalog(t))
	pass := func(next http.Handler) http.Handler { return next }
	h := NewHandler(svc, res, pass, func(string) func(http.Handler) http.Handler { return pass })
	r := chi.NewRouter()
	h.RegisterRoutes(r)

	// Invalid RFC3339 or reversed/equal ranges must return 422 VALIDATION_FAILED.
	badTargets := []string{
		"/audit-logs/operations?start_at=not-a-date",
		"/audit-logs/operations?end_at=2026-01-01",
		"/audit-logs/operations?start_at=2026-01-02T00:00:00Z&end_at=2026-01-02T00:00:00Z",
		"/audit-logs/operations?start_at=2026-01-03T00:00:00Z&end_at=2026-01-02T00:00:00Z",
		"/audit-logs/logins?start_at=bad",
		"/audit-logs/logins?start_at=2026-01-03T00:00:00Z&end_at=2026-01-02T00:00:00Z",
	}
	for _, target := range badTargets {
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

	// Offset and fractional timestamps normalize to UTC.
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(
		http.MethodGet,
		"/audit-logs/operations?start_at=2026-01-01T08:00:00%2B08:00&end_at=2026-01-02T00:00:00.500Z",
		nil,
	))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	wantStart := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	wantEnd := time.Date(2026, 1, 2, 0, 0, 0, 500_000_000, time.UTC)
	if store.lastOpFilter.StartAt == nil || !store.lastOpFilter.StartAt.Equal(wantStart) {
		t.Fatalf("expected op start_at=%v, got %v", wantStart, store.lastOpFilter.StartAt)
	}
	if store.lastOpFilter.EndAt == nil || !store.lastOpFilter.EndAt.Equal(wantEnd) {
		t.Fatalf("expected op end_at=%v, got %v", wantEnd, store.lastOpFilter.EndAt)
	}

	loginRec := httptest.NewRecorder()
	r.ServeHTTP(loginRec, httptest.NewRequest(
		http.MethodGet,
		"/audit-logs/logins?start_at=2026-01-01T00:00:00Z&end_at=2026-01-02T00:00:00Z",
		nil,
	))
	if loginRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", loginRec.Code, loginRec.Body.String())
	}
	if store.lastLoginFilter.StartAt == nil || !store.lastLoginFilter.StartAt.Equal(wantStart) {
		t.Fatalf("expected login start_at=%v, got %v", wantStart, store.lastLoginFilter.StartAt)
	}
	if store.lastLoginFilter.EndAt == nil || store.lastLoginFilter.EndAt.UTC() != time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC) {
		t.Fatalf("expected login end_at=2026-01-02T00:00:00Z, got %v", store.lastLoginFilter.EndAt)
	}

	// Direct service call also rejects inverted range.
	start := time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	if _, err := svc.ListOperationLogs(context.Background(), &OperationLogFilter{StartAt: &start, EndAt: &end}); !apperr.HasCode(err, apperr.CodeValidationFailed) {
		t.Fatalf("expected VALIDATION_FAILED from ListOperationLogs, got %v", err)
	}
	if _, err := svc.ListLoginLogs(context.Background(), &LoginLogFilter{StartAt: &start, EndAt: &end}); !apperr.HasCode(err, apperr.CodeValidationFailed) {
		t.Fatalf("expected VALIDATION_FAILED from ListLoginLogs, got %v", err)
	}
}

func TestRecorderRetriesAuditWritesAndCountsOnlyFinalFailure(t *testing.T) {
	t.Run("transient failure succeeds within retry budget", func(t *testing.T) {
		writer := &scriptedAuditWriter{failures: 2}
		recorder := NewRecorder(writer, slog.New(slog.NewTextHandler(io.Discard, nil)), 1)
		if !recorder.write(context.Background(), auditEvent{op: &auditlogdb.InsertOperationLogParams{Path: "/transient"}}) {
			t.Fatal("expected retry to persist the operation log")
		}
		if got := writer.calls.Load(); got != auditWriteMaxAttempts {
			t.Fatalf("write attempts = %d, want %d", got, auditWriteMaxAttempts)
		}
		if got := recorder.Dropped(); got != 0 {
			t.Fatalf("Dropped() = %d, want 0", got)
		}
	})

	t.Run("final failure is counted and logged once", func(t *testing.T) {
		writer := &scriptedAuditWriter{failures: auditWriteMaxAttempts}
		var logBuffer bytes.Buffer
		log := slog.New(slog.NewTextHandler(&logBuffer, nil))
		reg := metrics.New()
		recorder := NewRecorder(writer, log, 1).WithMetrics(reg)
		recorder.persistFallback(context.Background(), auditEvent{op: &auditlogdb.InsertOperationLogParams{Path: "/final-failure"}})

		if got := writer.calls.Load(); got != auditWriteMaxAttempts {
			t.Fatalf("write attempts = %d, want %d", got, auditWriteMaxAttempts)
		}
		if got := recorder.Dropped(); got != 1 {
			t.Fatalf("Dropped() = %d, want 1", got)
		}
		if got := strings.Count(logBuffer.String(), "failed to persist operation log"); got != 1 {
			t.Fatalf("final failure log count = %d, want 1", got)
		}

		rec := httptest.NewRecorder()
		reg.Handler("").ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
		if !strings.Contains(rec.Body.String(), "tianshu_audit_log_write_failures_total 1") {
			t.Fatalf("expected one write failure metric, got:\n%s", rec.Body.String())
		}
	})
}

func TestRecorderSyncFallbackAndCleanupWorker(t *testing.T) {
	writer := &memoryWriter{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	recorder := NewRecorder(writer, log, 1)

	// Fill capacity=1 without running the worker; events beyond capacity must be
	// persisted synchronously instead of dropped.
	recorder.RecordOperation(context.Background(), &auditlogdb.InsertOperationLogParams{Path: "/1", Action: "create", Method: "POST"})
	recorder.RecordOperation(context.Background(), &auditlogdb.InsertOperationLogParams{Path: "/2", Action: "create", Method: "POST"})
	recorder.RecordLogin(context.Background(), &auditlogdb.InsertLoginLogParams{Event: "login", Status: "failed"})

	if got := recorder.Dropped(); got != 0 {
		t.Fatalf("expected Dropped() == 0 after synchronous fallback, got %d", got)
	}
	if got := len(writer.ops); got != 1 {
		t.Fatalf("expected overflow operation log to be written synchronously, got %d", got)
	}
	if got := len(writer.logins); got != 1 {
		t.Fatalf("expected overflow login log to be written synchronously, got %d", got)
	}

	var purged atomic.Int64
	purger := retentionPurgerFunc(func(_ context.Context, _ time.Time) (int64, error) {
		purged.Add(1)
		return 5, nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		NewCleanupWorkerDynamic(purger, log, 10*time.Millisecond, func(context.Context) time.Duration { return 24 * time.Hour })(ctx)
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

func TestRecorderFallbackCountsMetrics(t *testing.T) {
	writer := &memoryWriter{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	reg := metrics.New()
	recorder := NewRecorder(writer, log, 1).WithMetrics(reg)

	recorder.RecordOperation(context.Background(), &auditlogdb.InsertOperationLogParams{Path: "/1", Action: "create", Method: "POST"})
	recorder.RecordOperation(context.Background(), &auditlogdb.InsertOperationLogParams{Path: "/2", Action: "create", Method: "POST"})

	rec := httptest.NewRecorder()
	reg.Handler("").ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	body := rec.Body.String()
	for _, want := range []string{
		"tianshu_audit_log_sync_fallbacks_total 1",
		"tianshu_audit_log_write_failures_total 0",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("expected %q in metrics output, got:\n%s", want, body)
		}
	}
}

func TestCleanupWorkerDynamicClampsAndSkipsZero(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	// Zero retention must skip purging instead of deleting all logs.
	var zeroCalled atomic.Int32
	zeroCtx, zeroCancel := context.WithCancel(context.Background())
	doneZero := make(chan struct{})
	go func() {
		defer close(doneZero)
		NewCleanupWorkerDynamic(retentionPurgerFunc(func(_ context.Context, _ time.Time) (int64, error) {
			zeroCalled.Add(1)
			return 0, nil
		}), log, 10*time.Millisecond, func(context.Context) time.Duration {
			return 0
		})(zeroCtx)
	}()
	time.Sleep(35 * time.Millisecond)
	zeroCancel()
	<-doneZero
	if zeroCalled.Load() != 0 {
		t.Fatalf("expected 0 purge calls for zero retention, got %d", zeroCalled.Load())
	}

	// Sub-30d retention must be clamped up to 30 days.
	cutoffCh := make(chan time.Time, 1)
	clampCtx, clampCancel := context.WithCancel(context.Background())
	doneClamp := make(chan struct{})
	start := time.Now().UTC()
	go func() {
		defer close(doneClamp)
		NewCleanupWorkerDynamic(retentionPurgerFunc(func(_ context.Context, cutoff time.Time) (int64, error) {
			select {
			case cutoffCh <- cutoff:
			default:
			}
			return 0, nil
		}), log, 10*time.Millisecond, func(context.Context) time.Duration {
			return 24 * time.Hour
		})(clampCtx)
	}()
	select {
	case cutoff := <-cutoffCh:
		age := start.Sub(cutoff)
		if age < 30*24*time.Hour-time.Minute {
			t.Fatalf("expected audit retention clamped to >=30d, got age=%v", age)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for cleanup worker tick")
	}
	clampCancel()
	<-doneClamp
}

func TestAuditLogSortValidationAndOrder(t *testing.T) {
	store := &stubStore{}
	svc := NewService(store)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	res := httpx.NewResponder(log, newTestCatalog(t))
	h := NewHandler(svc, res, func(next http.Handler) http.Handler { return next }, func(string) func(http.Handler) http.Handler {
		return func(next http.Handler) http.Handler { return next }
	})

	// Operation logs reject unknown sort_by / sort_order values.
	for _, query := range []string{
		"sort_by=path&sort_order=asc",
		"sort_by=status_code&sort_order=desc",
		"sort_by=latency_ms&sort_order=sideways",
	} {
		req := httptest.NewRequest(http.MethodGet, "/audit-logs/operations?"+query, nil)
		err := h.ListOperations(httptest.NewRecorder(), req)
		if !apperr.HasCode(err, apperr.CodeValidationFailed) {
			t.Fatalf("ListOperations(%s): expected %s, got %v", query, apperr.CodeValidationFailed, err)
		}
	}

	// Operation logs accept latency_ms and created_at.
	for _, query := range []string{
		"sort_by=latency_ms&sort_order=desc",
		"sort_by=created_at&sort_order=asc",
	} {
		req := httptest.NewRequest(http.MethodGet, "/audit-logs/operations?"+query, nil)
		if err := h.ListOperations(httptest.NewRecorder(), req); err != nil {
			t.Fatalf("ListOperations(%s): unexpected error: %v", query, err)
		}
	}
	if store.lastOpFilter == nil || store.lastOpFilter.SortBy != "created_at" || store.lastOpFilter.SortOrder != "asc" {
		t.Fatalf("unexpected operation filter: %+v", store.lastOpFilter)
	}

	// Login logs only accept created_at.
	for _, query := range []string{
		"sort_by=latency_ms&sort_order=desc",
		"sort_by=email&sort_order=asc",
		"sort_by=created_at&sort_order=up",
	} {
		req := httptest.NewRequest(http.MethodGet, "/audit-logs/logins?"+query, nil)
		err := h.ListLogins(httptest.NewRecorder(), req)
		if !apperr.HasCode(err, apperr.CodeValidationFailed) {
			t.Fatalf("ListLogins(%s): expected %s, got %v", query, apperr.CodeValidationFailed, err)
		}
	}
	req := httptest.NewRequest(http.MethodGet, "/audit-logs/logins?sort_by=created_at&sort_order=asc", nil)
	if err := h.ListLogins(httptest.NewRecorder(), req); err != nil {
		t.Fatalf("ListLogins valid sort failed: %v", err)
	}
	if store.lastLoginFilter.SortBy != "created_at" || store.lastLoginFilter.SortOrder != "asc" {
		t.Fatalf("unexpected login filter: %+v", store.lastLoginFilter)
	}

	// Verify static SQL allowlist expressions match index scan directions.
	opCases := []struct {
		sortBy    string
		sortOrder string
		want      string
	}{
		{"", "", "created_at DESC, id DESC"},
		{"created_at", "asc", "created_at ASC, id ASC"},
		{"created_at", "desc", "created_at DESC, id DESC"},
		{"latency_ms", "desc", "latency_ms DESC, created_at DESC, id DESC"},
		{"latency_ms", "asc", "latency_ms ASC, created_at ASC, id ASC"},
		{"invalid", "asc", "created_at ASC, id ASC"},
	}
	for _, tc := range opCases {
		if got := resolveOperationLogOrder(tc.sortBy, tc.sortOrder); got != tc.want {
			t.Errorf("resolveOperationLogOrder(%q, %q) = %q, want %q", tc.sortBy, tc.sortOrder, got, tc.want)
		}
	}

	loginCases := []struct {
		sortBy    string
		sortOrder string
		want      string
	}{
		{"", "", "created_at DESC, id DESC"},
		{"created_at", "asc", "created_at ASC, id ASC"},
		{"created_at", "desc", "created_at DESC, id DESC"},
		{"latency_ms", "asc", "created_at DESC, id DESC"},
	}
	for _, tc := range loginCases {
		if got := resolveLoginLogOrder(tc.sortBy, tc.sortOrder); got != tc.want {
			t.Errorf("resolveLoginLogOrder(%q, %q) = %q, want %q", tc.sortBy, tc.sortOrder, got, tc.want)
		}
	}
}
