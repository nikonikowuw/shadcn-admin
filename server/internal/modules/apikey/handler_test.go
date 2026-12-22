package apikey

import (
	"context"
	"encoding/json"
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

type stubPermLister struct {
	perms []string
}

func (s stubPermLister) ListUserPermissionCodes(_ context.Context, _ uuid.UUID) ([]string, error) {
	return s.perms, nil
}

type handlerTestStore struct {
	stubStore
	revokeRows int64
}

func (s *handlerTestStore) Revoke(_ context.Context, _, _ uuid.UUID) (int64, error) {
	return s.revokeRows, nil
}

func TestHandlerRoutesAndValidation(t *testing.T) {
	bundles, err := i18n.DefaultBundles()
	if err != nil {
		t.Fatalf("DefaultBundles: %v", err)
	}
	modBundles, err := modules.LocaleBundles("apikey")
	if err != nil {
		t.Fatalf("LocaleBundles: %v", err)
	}
	catalog, err := i18n.NewCatalog(append(bundles, modBundles...)...)
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}

	userID := uuid.Must(uuid.NewV7())
	authMW := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := security.WithPrincipal(r.Context(), security.Principal{UserID: userID})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}

	store := &handlerTestStore{revokeRows: 1}
	res := httpx.NewResponder(slog.Default(), catalog)
	h := NewHandler(NewService(store), stubPermLister{perms: []string{"user:read"}}, res, authMW)

	r := chi.NewRouter()
	h.RegisterRoutes(r)

	// GET /api-keys returns named empty object.
	listRec := httptest.NewRecorder()
	r.ServeHTTP(listRec, httptest.NewRequest(http.MethodGet, "/api-keys", nil))
	if listRec.Code != http.StatusOK || strings.TrimSpace(listRec.Body.String()) != `{"items":[]}` {
		t.Fatalf(`expected 200 {"items":[]}, got %d: %s`, listRec.Code, listRec.Body.String())
	}

	// DELETE /api-keys/{invalid} returns 422 VALIDATION_FAILED with field detail.
	badRec := httptest.NewRecorder()
	r.ServeHTTP(badRec, httptest.NewRequest(http.MethodDelete, "/api-keys/not-a-uuid", nil))
	if badRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for invalid UUID, got %d: %s", badRec.Code, badRec.Body.String())
	}
	var errBody apperr.AppError
	if err := json.Unmarshal(badRec.Body.Bytes(), &errBody); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	if errBody.Code != apperr.CodeValidationFailed || len(errBody.Details) != 1 || errBody.Details[0].Field != "id" || errBody.Details[0].Tag != "uuid" {
		t.Fatalf("unexpected validation error body: %+v", errBody)
	}

	// DELETE /api-keys/{valid} returns 204 No Content.
	okRec := httptest.NewRecorder()
	r.ServeHTTP(okRec, httptest.NewRequest(http.MethodDelete, "/api-keys/"+uuid.Must(uuid.NewV7()).String(), nil))
	if okRec.Code != http.StatusNoContent || okRec.Body.Len() != 0 {
		t.Fatalf("expected empty 204, got %d: %q", okRec.Code, okRec.Body.String())
	}
}
