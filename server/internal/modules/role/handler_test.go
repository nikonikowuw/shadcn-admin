package role

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"tianshu/server/internal/modules"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/i18n"
	"tianshu/server/internal/platform/security"
)

func newTestRoleCatalog(t *testing.T) *i18n.Catalog {
	t.Helper()
	platformBundles, err := i18n.DefaultBundles()
	if err != nil {
		t.Fatalf("DefaultBundles: %v", err)
	}
	moduleBundles, err := modules.LocaleBundles("role")
	if err != nil {
		t.Fatalf("LocaleBundles: %v", err)
	}
	cat, err := i18n.NewCatalog(append(platformBundles, moduleBundles...)...)
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}
	return cat
}

func newTestRoleRouter(t *testing.T, store Store) chi.Router {
	t.Helper()
	res := httpx.NewResponder(slog.New(slog.NewTextHandler(io.Discard, nil)), newTestRoleCatalog(t))
	pass := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := security.WithPrincipal(r.Context(), security.Principal{
				UserID: uuid.Must(uuid.NewV7()),
				Role:   "admin",
			})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
	passPerm := func(_ string) func(http.Handler) http.Handler { return pass }

	h := NewHandler(NewService(store), res, pass, passPerm)
	r := chi.NewRouter()
	h.RegisterRoutes(r)
	return r
}

func TestHandlerUUIDAndBodyValidation(t *testing.T) {
	store := newStubRoleStore()
	r := newTestRoleRouter(t, store)

	// Invalid UUID path parameter on Update / Delete / GetPermissions / SetPermissions -> 422 VALIDATION_FAILED.
	endpoints := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPatch, "/roles/not-a-uuid", `{"name":"x","status":"active"}`},
		{http.MethodDelete, "/roles/not-a-uuid", ""},
		{http.MethodGet, "/roles/not-a-uuid/permissions", ""},
		{http.MethodPut, "/roles/not-a-uuid/permissions", `{"permission_ids":[]}`},
	}
	for _, ep := range endpoints {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(ep.method, ep.path, strings.NewReader(ep.body))
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s %s: expected 422, got %d: %s", ep.method, ep.path, rec.Code, rec.Body.String())
		}
		var errBody apperr.AppError
		_ = json.Unmarshal(rec.Body.Bytes(), &errBody)
		if errBody.Code != apperr.CodeValidationFailed {
			t.Fatalf("%s %s: expected %s, got %+v", ep.method, ep.path, apperr.CodeValidationFailed, errBody)
		}
	}

	// Whitespace-only code/name and invalid characters in code -> 422.
	badCreates := []string{
		`{"code":"   ","name":"Admin"}`,
		`{"code":" a ","name":"Admin"}`,
		`{"code":"bad code","name":"Admin"}`,
		`{"code":"valid_code","name":"   "}`,
	}
	for _, payload := range badCreates {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/roles", strings.NewReader(payload)))
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("POST /roles %s: expected 422, got %d: %s", payload, rec.Code, rec.Body.String())
		}
	}

	// Whitespace-only name on Update -> 422.
	roleID := uuid.Must(uuid.NewV7())
	updRec := httptest.NewRecorder()
	r.ServeHTTP(updRec, httptest.NewRequest(http.MethodPatch, "/roles/"+roleID.String(), strings.NewReader(`{"name":"   ","status":"active"}`)))
	if updRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("PATCH /roles whitepace name: expected 422, got %d: %s", updRec.Code, updRec.Body.String())
	}
}

func TestHandlerSetPermissionsValidationAndEmptyClear(t *testing.T) {
	store := newStubRoleStore()
	r := newTestRoleRouter(t, store)

	// Create a non-system role first.
	createRec := httptest.NewRecorder()
	r.ServeHTTP(createRec, httptest.NewRequest(http.MethodPost, "/roles", strings.NewReader(`{"code":"reviewer","name":"Reviewer"}`)))
	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", createRec.Code, createRec.Body.String())
	}
	var created DTO
	_ = json.Unmarshal(createRec.Body.Bytes(), &created)

	// Missing permission_ids -> 422.
	missingRec := httptest.NewRecorder()
	r.ServeHTTP(missingRec, httptest.NewRequest(http.MethodPut, "/roles/"+created.ID.String()+"/permissions", strings.NewReader(`{}`)))
	if missingRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for missing permission_ids, got %d", missingRec.Code)
	}

	// uuid.Nil inside permission_ids -> 422.
	nilPermRec := httptest.NewRecorder()
	r.ServeHTTP(nilPermRec, httptest.NewRequest(http.MethodPut, "/roles/"+created.ID.String()+"/permissions", strings.NewReader(`{"permission_ids":["00000000-0000-0000-0000-000000000000"]}`)))
	if nilPermRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for uuid.Nil in permission_ids, got %d: %s", nilPermRec.Code, nilPermRec.Body.String())
	}

	// Empty array [] is allowed to clear permissions -> 204.
	clearRec := httptest.NewRecorder()
	r.ServeHTTP(clearRec, httptest.NewRequest(http.MethodPut, "/roles/"+created.ID.String()+"/permissions", strings.NewReader(`{"permission_ids":[]}`)))
	if clearRec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 for empty permission_ids clear, got %d: %s", clearRec.Code, clearRec.Body.String())
	}

	// GET permissions returns {"permission_ids":[]}, not null.
	getRec := httptest.NewRecorder()
	r.ServeHTTP(getRec, httptest.NewRequest(http.MethodGet, "/roles/"+created.ID.String()+"/permissions", nil))
	if getRec.Code != http.StatusOK || strings.TrimSpace(getRec.Body.String()) != `{"permission_ids":[]}` {
		t.Fatalf(`expected 200 {"permission_ids":[]}, got %d: %s`, getRec.Code, getRec.Body.String())
	}
}

func TestHandlerLocalizesModuleError(t *testing.T) {
	store := newStubRoleStore()
	r := newTestRoleRouter(t, store)

	req := httptest.NewRequest(http.MethodDelete, "/roles/"+uuid.Must(uuid.NewV7()).String(), nil)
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
	if errBody.Code != CodeNotFound || errBody.Message != "角色不存在。" {
		t.Fatalf("unexpected localized error: %+v", errBody)
	}
}
