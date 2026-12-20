package auditlog

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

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

type trackingBody struct {
	io.Reader
	closed bool
}

func (b *trackingBody) Close() error {
	b.closed = true
	return nil
}

func TestMiddlewareRedactsOversizedNonJSONAndPreservesUTF8AndClose(t *testing.T) {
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

	handler := Middleware(recorder, ipResolver)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		_, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusBadRequest)
		longErr := strings.Repeat("错", 300)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"code":    "ERR",
			"message": longErr,
		})
	}))

	oversizedJSON := `{"password":"super-secret-value","padding":"` + strings.Repeat("a", 9000) + `"}`
	tb1 := &trackingBody{Reader: strings.NewReader(oversizedJSON)}
	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/users", tb1)
	req1.Header.Set("User-Agent", strings.Repeat("中", 300))
	handler.ServeHTTP(httptest.NewRecorder(), req1)
	if !tb1.closed {
		t.Fatal("expected restored request body Close() to close original body")
	}

	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/users", strings.NewReader("email=a@b.com&password=form-secret-password"))
	handler.ServeHTTP(httptest.NewRecorder(), req2)

	validLarge := map[string]any{
		"raw_key":       "sk_admin_123456",
		"clientSecret":  "top-secret",
		"client_secret": "top-secret-2",
		"notes":         strings.Repeat("汉", 1500),
	}
	rawValidLarge, _ := json.Marshal(validLarge)
	req3 := httptest.NewRequest(http.MethodPost, "/api/v1/apikeys/1/revoke", bytes.NewReader(rawValidLarge))
	handler.ServeHTTP(httptest.NewRecorder(), req3)

	setupUserID := uuid.New()
	setupHandler := Middleware(recorder, ipResolver)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":    setupUserID.String(),
			"email": "admin@example.com",
		})
	}))
	setupReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/setup", strings.NewReader(`{"email":"admin@example.com","password":"Password123!"}`))
	setupHandler.ServeHTTP(httptest.NewRecorder(), setupReq)

	cancel()
	<-done

	writer.mu.Lock()
	defer writer.mu.Unlock()

	if len(writer.ops) != 3 {
		t.Fatalf("expected 3 operation logs, got %d", len(writer.ops))
	}

	for i, op := range writer.ops {
		if !utf8.ValidString(op.UserAgent) {
			t.Fatalf("op[%d] UserAgent is invalid UTF-8", i)
		}
		if !utf8.ValidString(op.ErrorMessage) {
			t.Fatalf("op[%d] ErrorMessage is invalid UTF-8", i)
		}
		if !utf8.ValidString(op.RequestBody) {
			t.Fatalf("op[%d] RequestBody is invalid UTF-8", i)
		}
	}

	if strings.Contains(writer.ops[0].RequestBody, "super-secret-value") {
		t.Fatalf("oversized JSON leaked password: %s", writer.ops[0].RequestBody)
	}
	if writer.ops[0].RequestBody != redactedUnparsableBodyText {
		t.Fatalf("expected redacted marker for oversized JSON, got %q", writer.ops[0].RequestBody)
	}
	if strings.Contains(writer.ops[1].RequestBody, "form-secret-password") {
		t.Fatalf("non-JSON payload leaked password: %s", writer.ops[1].RequestBody)
	}
	if strings.Contains(writer.ops[2].RequestBody, "sk_admin_123456") || strings.Contains(writer.ops[2].RequestBody, "top-secret-2") {
		t.Fatalf("api key / client_secret leaked: %s", writer.ops[2].RequestBody)
	}
	if writer.ops[2].Action != "revoke" {
		t.Fatalf("expected action revoke, got %q", writer.ops[2].Action)
	}

	if len(writer.logins) != 1 {
		t.Fatalf("expected 1 login log, got %d", len(writer.logins))
	}
	if writer.logins[0].UserID == nil || *writer.logins[0].UserID != setupUserID {
		t.Fatalf("expected setup user_id %s, got %v", setupUserID, writer.logins[0].UserID)
	}
}

func TestMiddlewareRedactsSensitiveConfigValues(t *testing.T) {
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

	secretID := uuid.New()
	publicID := uuid.New()
	lookup := func(_ context.Context, id uuid.UUID) (string, bool) {
		switch id {
		case secretID:
			return "smtp.password", true
		case publicID:
			return "site.name", true
		default:
			return "", false
		}
	}
	isSensitive := func(key string) bool {
		return strings.Contains(strings.ToLower(key), "password") || strings.Contains(strings.ToLower(key), "secret")
	}

	handler := Middleware(recorder, ipResolver, WithConfigRedaction(lookup, isSensitive))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// POST sensitive key must redact value.
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/v1/configs", strings.NewReader(`{"key":"auth.jwt_secret","value":"top-secret-123"}`)))
	// POST non-sensitive key preserves value.
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/v1/configs", strings.NewReader(`{"key":"site.name","value":"Tianshu"}`)))
	// PATCH sensitive ID must redact value.
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPatch, "/api/v1/configs/"+secretID.String(), strings.NewReader(`{"value":"hunter2"}`)))
	// PATCH non-sensitive ID preserves value.
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPatch, "/api/v1/configs/"+publicID.String(), strings.NewReader(`{"value":"Acme"}`)))
	// PATCH unknown ID fails closed and redacts value.
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPatch, "/api/v1/configs/"+uuid.New().String(), strings.NewReader(`{"value":"maybe-secret"}`)))
	// Case-insensitive "Value" / "VALUE" variants must also be redacted.
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/v1/configs", strings.NewReader(`{"Key":"auth.jwt_secret","Value":"case-bypass-secret","VALUE":"upper-secret"}`)))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPatch, "/api/v1/configs/"+secretID.String(), strings.NewReader(`{"Value":"patch-case-secret"}`)))
	// PUT /configs/batch preserves non-sensitive items, redacts when any item is sensitive, and fails closed on invalid JSON.
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPut, "/api/v1/configs/batch", strings.NewReader(`{"items":[{"key":"storage.max_upload_bytes","value":"10485760"}]}`)))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPut, "/api/v1/configs/batch", strings.NewReader(`{"items":[{"key":"site.name","value":"Acme"},{"key":"auth.jwt_secret","value":"batch-secret-xyz"}]}`)))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPut, "/api/v1/configs/batch", strings.NewReader(`{invalid`)))

	cancel()
	<-done

	writer.mu.Lock()
	defer writer.mu.Unlock()

	if len(writer.ops) != 10 {
		t.Fatalf("expected 10 operation logs, got %d", len(writer.ops))
	}
	if strings.Contains(writer.ops[0].RequestBody, "top-secret-123") || !strings.Contains(writer.ops[0].RequestBody, "[REDACTED]") {
		t.Fatalf("POST sensitive config leaked value: %s", writer.ops[0].RequestBody)
	}
	if !strings.Contains(writer.ops[1].RequestBody, "Tianshu") {
		t.Fatalf("POST public config should preserve value: %s", writer.ops[1].RequestBody)
	}
	if strings.Contains(writer.ops[2].RequestBody, "hunter2") || !strings.Contains(writer.ops[2].RequestBody, "[REDACTED]") {
		t.Fatalf("PATCH sensitive config leaked value: %s", writer.ops[2].RequestBody)
	}
	if !strings.Contains(writer.ops[3].RequestBody, "Acme") {
		t.Fatalf("PATCH public config should preserve value: %s", writer.ops[3].RequestBody)
	}
	if strings.Contains(writer.ops[4].RequestBody, "maybe-secret") || !strings.Contains(writer.ops[4].RequestBody, "[REDACTED]") {
		t.Fatalf("PATCH unknown config should fail closed: %s", writer.ops[4].RequestBody)
	}
	if strings.Contains(writer.ops[5].RequestBody, "case-bypass-secret") || strings.Contains(writer.ops[5].RequestBody, "upper-secret") || !strings.Contains(writer.ops[5].RequestBody, "[REDACTED]") {
		t.Fatalf("POST sensitive config leaked case-variant value: %s", writer.ops[5].RequestBody)
	}
	if strings.Contains(writer.ops[6].RequestBody, "patch-case-secret") || !strings.Contains(writer.ops[6].RequestBody, "[REDACTED]") {
		t.Fatalf("PATCH sensitive config leaked case-variant value: %s", writer.ops[6].RequestBody)
	}
	if !strings.Contains(writer.ops[7].RequestBody, "10485760") {
		t.Fatalf("PUT batch non-sensitive configs should preserve value: %s", writer.ops[7].RequestBody)
	}
	if strings.Contains(writer.ops[8].RequestBody, "batch-secret-xyz") || !strings.Contains(writer.ops[8].RequestBody, "[REDACTED]") {
		t.Fatalf("PUT batch with sensitive config leaked value: %s", writer.ops[8].RequestBody)
	}
	if writer.ops[9].RequestBody != redactedUnparsableBodyText {
		t.Fatalf("PUT batch malformed JSON should fail closed: %s", writer.ops[9].RequestBody)
	}
}

func TestMiddlewareSkipsConfigLookupOnUnauthorizedPatch(t *testing.T) {
	writer := &memoryWriter{}
	recorder := NewRecorder(writer, nil, 8)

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

	lookupCalls := 0
	lookup := func(_ context.Context, _ uuid.UUID) (string, bool) {
		lookupCalls++
		return "site.name", true
	}
	isSensitive := func(_ string) bool { return false }

	authFailHandler := Middleware(recorder, ipResolver, WithConfigRedaction(lookup, isSensitive))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	authFailHandler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPatch, "/api/v1/configs/"+uuid.New().String(), strings.NewReader(`{"value":"secret-probe"}`)))

	forbiddenHandler := Middleware(recorder, ipResolver, WithConfigRedaction(lookup, isSensitive))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	forbiddenHandler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPatch, "/api/v1/configs/"+uuid.New().String(), strings.NewReader(`{"value":"forbidden-probe"}`)))

	cancel()
	<-done

	if lookupCalls != 0 {
		t.Fatalf("expected zero DB lookups for 401/403 PATCH requests, got %d", lookupCalls)
	}

	writer.mu.Lock()
	defer writer.mu.Unlock()
	if len(writer.ops) != 2 {
		t.Fatalf("expected 2 operation logs, got %d", len(writer.ops))
	}
	for i, op := range writer.ops {
		if !strings.Contains(op.RequestBody, "[REDACTED]") {
			t.Fatalf("op[%d] expected fail-closed redaction, got %s", i, op.RequestBody)
		}
	}
}

func TestSanitizeRawQuery(t *testing.T) {
	redacted := sanitizeRawQuery("page=2&api_key=sk_live_secret&TOKEN=abc123&sort=desc", 512)
	if strings.Contains(redacted, "sk_live_secret") || strings.Contains(redacted, "abc123") {
		t.Fatalf("expected sensitive query params to be redacted, got %q", redacted)
	}
	if !strings.Contains(redacted, "page=2") || !strings.Contains(redacted, "sort=desc") {
		t.Fatalf("expected benign query params to remain intact, got %q", redacted)
	}
	if got := sanitizeRawQuery("bad=%ZZ", 512); got != redactedUnparsableBodyText {
		t.Fatalf("expected fail-closed marker on malformed query, got %q", got)
	}
	if got := sanitizeRawQuery("   ", 512); got != "" {
		t.Fatalf("expected empty string for blank query, got %q", got)
	}
}
