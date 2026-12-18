package item

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/i18n"
	"tianshu/server/internal/platform/security"
)

func newTestItemCatalog(t *testing.T) *i18n.Catalog {
	t.Helper()
	platformBundles, err := i18n.DefaultBundles()
	if err != nil {
		t.Fatalf("DefaultBundles: %v", err)
	}
	moduleBundles, err := LocaleBundles()
	if err != nil {
		t.Fatalf("LocaleBundles: %v", err)
	}
	cat, err := i18n.NewCatalog(append(platformBundles, moduleBundles...)...)
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}
	return cat
}

func newTestItemRouter(t *testing.T, store Store, principal *security.Principal) chi.Router {
	t.Helper()
	res := httpx.NewResponder(slog.New(slog.NewTextHandler(io.Discard, nil)), newTestItemCatalog(t))
	injectPrincipal := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if principal != nil {
				r = r.WithContext(security.WithPrincipal(r.Context(), *principal))
			}
			next.ServeHTTP(w, r)
		})
	}

	h := NewHandler(NewService(store), res, injectPrincipal)
	r := chi.NewRouter()
	h.RegisterRoutes(r)
	return r
}

func TestHandlerValidationAndBadUUID(t *testing.T) {
	uid, _ := security.NewID()
	p := security.Principal{UserID: uid, Role: security.RoleUser}
	r := newTestItemRouter(t, &stubItemStore{}, &p)

	// Invalid UUID path parameter -> 400 BAD_REQUEST.
	badIDRec := httptest.NewRecorder()
	r.ServeHTTP(badIDRec, httptest.NewRequest(http.MethodGet, "/items/not-a-uuid", nil))
	if badIDRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid UUID, got %d", badIDRec.Code)
	}

	// Missing required title -> 422 VALIDATION_FAILED.
	badBodyReq := httptest.NewRequest(http.MethodPost, "/items", strings.NewReader(`{"title":""}`))
	badBodyRec := httptest.NewRecorder()
	r.ServeHTTP(badBodyRec, badBodyReq)
	if badBodyRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for empty title, got %d: %s", badBodyRec.Code, badBodyRec.Body.String())
	}
	var errBody apperr.AppError
	_ = json.Unmarshal(badBodyRec.Body.Bytes(), &errBody)
	if errBody.Code != apperr.CodeValidationFailed || len(errBody.Details) != 1 || errBody.Details[0].Field != "title" {
		t.Fatalf("unexpected validation error body: %+v", errBody)
	}

	// Invalid status query parameter -> 422 VALIDATION_FAILED.
	badQueryRec := httptest.NewRecorder()
	r.ServeHTTP(badQueryRec, httptest.NewRequest(http.MethodGet, "/items?status=bogus", nil))
	if badQueryRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for invalid status query, got %d", badQueryRec.Code)
	}

	// Whitespace-only title passes struct validation but is rejected by Service -> 422 required.
	blankTitleRec := httptest.NewRecorder()
	r.ServeHTTP(blankTitleRec, httptest.NewRequest(http.MethodPost, "/items", strings.NewReader(`{"title":"   "}`)))
	if blankTitleRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for whitespace-only title, got %d: %s", blankTitleRec.Code, blankTitleRec.Body.String())
	}
	var blankTitleErr apperr.AppError
	if err := json.Unmarshal(blankTitleRec.Body.Bytes(), &blankTitleErr); err != nil {
		t.Fatalf("decode blank title error: %v", err)
	}
	if blankTitleErr.Code != apperr.CodeValidationFailed || len(blankTitleErr.Details) != 1 ||
		blankTitleErr.Details[0].Field != "title" || blankTitleErr.Details[0].Tag != "required" {
		t.Fatalf("unexpected blank title error body: %+v", blankTitleErr)
	}

	// Page beyond the sanity cap -> 422 VALIDATION_FAILED.
	pageCapRec := httptest.NewRecorder()
	r.ServeHTTP(pageCapRec, httptest.NewRequest(http.MethodGet, "/items?page=10001", nil))
	if pageCapRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for page > 10000, got %d: %s", pageCapRec.Code, pageCapRec.Body.String())
	}
	var pageCapErr apperr.AppError
	if err := json.Unmarshal(pageCapRec.Body.Bytes(), &pageCapErr); err != nil {
		t.Fatalf("decode page cap error: %v", err)
	}
	if pageCapErr.Code != apperr.CodeValidationFailed || len(pageCapErr.Details) != 1 || pageCapErr.Details[0].Field != "page" {
		t.Fatalf("unexpected page cap error body: %+v", pageCapErr)
	}
}

func TestHandlerUnauthorizedAndCreateSuccess(t *testing.T) {
	// Missing principal in context -> 401 UNAUTHORIZED.
	noAuthRouter := newTestItemRouter(t, &stubItemStore{}, nil)
	noAuthRec := httptest.NewRecorder()
	noAuthRouter.ServeHTTP(noAuthRec, httptest.NewRequest(http.MethodGet, "/items", nil))
	if noAuthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when principal missing, got %d", noAuthRec.Code)
	}

	// Valid create -> 201 Created returning pure item JSON.
	uid, _ := security.NewID()
	p := security.Principal{UserID: uid, Role: security.RoleUser}
	r := newTestItemRouter(t, &stubItemStore{}, &p)
	req := httptest.NewRequest(http.MethodPost, "/items", strings.NewReader(`{"title":"Ship Phase 2","status":"active"}`))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d: %s", rec.Code, rec.Body.String())
	}
	var created Response
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if created.Title != "Ship Phase 2" || created.Status != StatusActive || created.OwnerID != uid {
		t.Fatalf("unexpected created payload: %+v", created)
	}
}

func TestHandlerLocalizesModuleError(t *testing.T) {
	uid, _ := security.NewID()
	p := security.Principal{UserID: uid, Role: security.RoleUser}
	r := newTestItemRouter(t, &stubItemStore{getErr: errNotFound()}, &p)

	req := httptest.NewRequest(http.MethodGet, "/items/01900000-0000-7000-8000-000000000001", nil)
	req = req.WithContext(i18n.WithLocale(req.Context(), i18n.LocaleZhCN))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
	var errBody apperr.AppError
	if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	if errBody.Code != CodeNotFound || errBody.Message != "目标条目不存在" {
		t.Fatalf("unexpected localized item error: %+v", errBody)
	}
}

func TestHandlerBatchUnauthorizedAndValidation(t *testing.T) {
	noAuthRouter := newTestItemRouter(t, &stubItemStore{}, nil)

	delRec := httptest.NewRecorder()
	noAuthRouter.ServeHTTP(delRec, httptest.NewRequest(http.MethodPost, "/items/batch-delete", strings.NewReader(`{"ids":[]}`)))
	if delRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for batch-delete without principal, got %d", delRec.Code)
	}
	var delErr apperr.AppError
	_ = json.Unmarshal(delRec.Body.Bytes(), &delErr)
	if delErr.Code != apperr.CodeUnauthorized {
		t.Fatalf("expected UNAUTHORIZED code for batch-delete, got %+v", delErr)
	}

	statusRec := httptest.NewRecorder()
	noAuthRouter.ServeHTTP(statusRec, httptest.NewRequest(http.MethodPost, "/items/batch-status", strings.NewReader(`{"ids":[],"status":"active"}`)))
	if statusRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for batch-status without principal, got %d", statusRec.Code)
	}
	var statusErr apperr.AppError
	_ = json.Unmarshal(statusRec.Body.Bytes(), &statusErr)
	if statusErr.Code != apperr.CodeUnauthorized {
		t.Fatalf("expected UNAUTHORIZED code for batch-status, got %+v", statusErr)
	}
}
