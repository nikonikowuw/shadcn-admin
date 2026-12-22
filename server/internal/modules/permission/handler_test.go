package permission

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
	"tianshu/server/internal/modules/permission/internal/permissiondb"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/i18n"
)

func newTestPermissionCatalog(t *testing.T) *i18n.Catalog {
	t.Helper()
	platformBundles, err := i18n.DefaultBundles()
	if err != nil {
		t.Fatalf("DefaultBundles: %v", err)
	}
	moduleBundles, err := modules.LocaleBundles("permission")
	if err != nil {
		t.Fatalf("LocaleBundles: %v", err)
	}
	cat, err := i18n.NewCatalog(append(platformBundles, moduleBundles...)...)
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}
	return cat
}

func newTestPermissionRouter(t *testing.T, store Store) chi.Router {
	t.Helper()
	res := httpx.NewResponder(slog.New(slog.NewTextHandler(io.Discard, nil)), newTestPermissionCatalog(t))
	pass := func(next http.Handler) http.Handler { return next }
	passPerm := func(_ string) func(http.Handler) http.Handler { return pass }
	passAny := func(_ ...string) func(http.Handler) http.Handler { return pass }

	h := NewHandler(NewService(store), res, pass, passPerm, passAny)
	r := chi.NewRouter()
	h.RegisterRoutes(r)
	return r
}

func TestHandlerUUIDAndBodyValidation(t *testing.T) {
	store := newStubPermissionStore()
	r := newTestPermissionRouter(t, store)

	// Invalid UUID path parameter -> 422 VALIDATION_FAILED.
	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPatch, "/permissions/not-a-uuid", `{"name":"x","type":"menu","status":"active"}`},
		{http.MethodDelete, "/permissions/not-a-uuid", ""},
	} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)))
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s %s: expected 422, got %d: %s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
		var errBody apperr.AppError
		_ = json.Unmarshal(rec.Body.Bytes(), &errBody)
		if errBody.Code != apperr.CodeValidationFailed {
			t.Fatalf("expected %s, got %+v", apperr.CodeValidationFailed, errBody)
		}
	}

	// Whitespace-only code/name, invalid code chars, and uuid.Nil parent_id -> 422.
	for _, payload := range []string{
		`{"code":"   ","name":"Users","type":"menu"}`,
		`{"code":" a ","name":"Users","type":"menu"}`,
		`{"code":"bad code","name":"Users","type":"menu"}`,
		`{"code":"valid_code","name":"   ","type":"menu"}`,
		`{"parent_id":"00000000-0000-0000-0000-000000000000","code":"valid_code","name":"Users","type":"menu"}`,
	} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/permissions", strings.NewReader(payload)))
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("POST /permissions %s: expected 422, got %d: %s", payload, rec.Code, rec.Body.String())
		}
	}

	// Whitespace-only name on Update -> 422.
	permID := uuid.Must(uuid.NewV7())
	updRec := httptest.NewRecorder()
	r.ServeHTTP(updRec, httptest.NewRequest(http.MethodPatch, "/permissions/"+permID.String(), strings.NewReader(`{"name":"   ","type":"menu","status":"active"}`)))
	if updRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("PATCH /permissions whitespace name: expected 422, got %d: %s", updRec.Code, updRec.Body.String())
	}
}

func TestHandlerCRUDAndLocalizedErrors(t *testing.T) {
	store := newStubPermissionStore()
	r := newTestPermissionRouter(t, store)

	// Empty tree returns {"items":[]}, not null.
	emptyRec := httptest.NewRecorder()
	r.ServeHTTP(emptyRec, httptest.NewRequest(http.MethodGet, "/permissions/tree", nil))
	if emptyRec.Code != http.StatusOK || strings.TrimSpace(emptyRec.Body.String()) != `{"items":[]}` {
		t.Fatalf(`expected 200 {"items":[]}, got %d: %s`, emptyRec.Code, emptyRec.Body.String())
	}

	// Create root -> 201.
	createRec := httptest.NewRecorder()
	r.ServeHTTP(createRec, httptest.NewRequest(http.MethodPost, "/permissions", strings.NewReader(`{"code":"system:perm","name":"Permissions","type":"menu","sort_order":1}`)))
	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", createRec.Code, createRec.Body.String())
	}
	var created DTO
	_ = json.Unmarshal(createRec.Body.Bytes(), &created)

	// Update -> 200.
	patchRec := httptest.NewRecorder()
	r.ServeHTTP(patchRec, httptest.NewRequest(http.MethodPatch, "/permissions/"+created.ID.String(), strings.NewReader(`{"name":"Perm Tree","type":"menu","sort_order":2,"status":"active"}`)))
	if patchRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", patchRec.Code, patchRec.Body.String())
	}

	// Delete -> 204.
	delRec := httptest.NewRecorder()
	r.ServeHTTP(delRec, httptest.NewRequest(http.MethodDelete, "/permissions/"+created.ID.String(), nil))
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", delRec.Code, delRec.Body.String())
	}

	// Localized zh-CN error for missing permission.
	missReq := httptest.NewRequest(http.MethodDelete, "/permissions/"+uuid.Must(uuid.NewV7()).String(), nil)
	missReq = missReq.WithContext(i18n.WithLocale(missReq.Context(), i18n.LocaleZhCN))
	missRec := httptest.NewRecorder()
	r.ServeHTTP(missRec, missReq)
	if missRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", missRec.Code, missRec.Body.String())
	}
	var errBody apperr.AppError
	if err := json.Unmarshal(missRec.Body.Bytes(), &errBody); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	if errBody.Code != CodeNotFound || errBody.Message != "权限节点不存在。" {
		t.Fatalf("unexpected localized error: %+v", errBody)
	}
}

func TestHandlerPartialPatchMissingParentAndNormalization(t *testing.T) {
	store := newStubPermissionStore()
	r := newTestPermissionRouter(t, store)

	// Create root and child.
	rootRec := httptest.NewRecorder()
	r.ServeHTTP(rootRec, httptest.NewRequest(http.MethodPost, "/permissions", strings.NewReader(`{"code":"system","name":"System","type":"menu"}`)))
	if rootRec.Code != http.StatusCreated {
		t.Fatalf("create root: expected 201, got %d: %s", rootRec.Code, rootRec.Body.String())
	}
	var root DTO
	_ = json.Unmarshal(rootRec.Body.Bytes(), &root)

	childBody := `{"parent_id":"` + root.ID.String() + `","code":"system:users","name":"Users","type":"menu","path":"/system/users","sort_order":5}`
	childRec := httptest.NewRecorder()
	r.ServeHTTP(childRec, httptest.NewRequest(http.MethodPost, "/permissions", strings.NewReader(childBody)))
	if childRec.Code != http.StatusCreated {
		t.Fatalf("create child: expected 201, got %d: %s", childRec.Code, childRec.Body.String())
	}
	var child DTO
	_ = json.Unmarshal(childRec.Body.Bytes(), &child)

	// PATCH with only name must preserve parent_id, type, path, sort_order, and status.
	patchRec := httptest.NewRecorder()
	r.ServeHTTP(patchRec, httptest.NewRequest(http.MethodPatch, "/permissions/"+child.ID.String(), strings.NewReader(`{"name":"Members"}`)))
	if patchRec.Code != http.StatusOK {
		t.Fatalf("partial patch: expected 200, got %d: %s", patchRec.Code, patchRec.Body.String())
	}
	var patched DTO
	_ = json.Unmarshal(patchRec.Body.Bytes(), &patched)
	if patched.Name != "Members" || patched.ParentID == nil || *patched.ParentID != root.ID || patched.Type != TypeMenu || patched.Path != "/system/users" || patched.SortOrder != 5 || patched.Status != StatusActive {
		t.Fatalf("partial patch wiped omitted fields: %+v", patched)
	}

	// POST referencing an unknown parent returns 400 PERMISSION_PARENT_NOT_FOUND.
	missingParent := uuid.Must(uuid.NewV7())
	missBody := `{"parent_id":"` + missingParent.String() + `","code":"orphan:child","name":"Orphan","type":"button"}`
	missRec := httptest.NewRecorder()
	r.ServeHTTP(missRec, httptest.NewRequest(http.MethodPost, "/permissions", strings.NewReader(missBody)))
	if missRec.Code != http.StatusBadRequest {
		t.Fatalf("missing parent: expected 400, got %d: %s", missRec.Code, missRec.Body.String())
	}
	var missErr apperr.AppError
	_ = json.Unmarshal(missRec.Body.Bytes(), &missErr)
	if missErr.Code != CodeParentNotFound {
		t.Fatalf("expected %s, got %+v", CodeParentNotFound, missErr)
	}

	// Uppercase permission code is normalized to lowercase on create.
	upperRec := httptest.NewRecorder()
	r.ServeHTTP(upperRec, httptest.NewRequest(http.MethodPost, "/permissions", strings.NewReader(`{"code":" SYSTEM:Audit.Read ","name":"Audit","type":"menu"}`)))
	if upperRec.Code != http.StatusCreated {
		t.Fatalf("uppercase code: expected 201, got %d: %s", upperRec.Code, upperRec.Body.String())
	}
	var normalized DTO
	_ = json.Unmarshal(upperRec.Body.Bytes(), &normalized)
	if normalized.Code != "system:audit.read" {
		t.Fatalf("expected normalized lowercase code, got %q", normalized.Code)
	}
}

func TestHandlerSystemPermissionImmutable(t *testing.T) {
	store := newStubPermissionStore()
	r := newTestPermissionRouter(t, store)

	sysID := uuid.Must(uuid.NewV7())
	store.perms[sysID] = permissiondb.Permission{
		ID:       sysID,
		Code:     "permission:read",
		Name:     "Read Permissions",
		Type:     TypeButton,
		Status:   StatusActive,
		IsSystem: true,
	}

	disableRec := httptest.NewRecorder()
	r.ServeHTTP(disableRec, httptest.NewRequest(http.MethodPatch, "/permissions/"+sysID.String(), strings.NewReader(`{"status":"disabled"}`)))
	if disableRec.Code != http.StatusForbidden {
		t.Fatalf("disable system permission: expected 403, got %d: %s", disableRec.Code, disableRec.Body.String())
	}
	var disableErr apperr.AppError
	_ = json.Unmarshal(disableRec.Body.Bytes(), &disableErr)
	if disableErr.Code != CodeSystemImmutable {
		t.Fatalf("expected %s, got %+v", CodeSystemImmutable, disableErr)
	}

	delRec := httptest.NewRecorder()
	r.ServeHTTP(delRec, httptest.NewRequest(http.MethodDelete, "/permissions/"+sysID.String(), nil))
	if delRec.Code != http.StatusForbidden {
		t.Fatalf("delete system permission: expected 403, got %d: %s", delRec.Code, delRec.Body.String())
	}
	var delErr apperr.AppError
	_ = json.Unmarshal(delRec.Body.Bytes(), &delErr)
	if delErr.Code != CodeSystemImmutable {
		t.Fatalf("expected %s, got %+v", CodeSystemImmutable, delErr)
	}
}
