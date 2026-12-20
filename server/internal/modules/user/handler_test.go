package user

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/security"
)

func TestHandlerListValidation(t *testing.T) {
	h := NewHandler(nil, httpx.NewResponder(nil, nil), nil, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/users?status=invalid&page=0", nil)
	rec := httptest.NewRecorder()

	err := h.List(rec, req)
	if err == nil {
		t.Fatal("expected validation error, got nil")
	}
	if !isAppErrCode(err, apperr.CodeValidationFailed) {
		t.Fatalf("expected %s, got %v", apperr.CodeValidationFailed, err)
	}

	badSortReq := httptest.NewRequest(http.MethodGet, "/api/v1/users?sort=password_hash&order=sideways", nil)
	if err := h.List(httptest.NewRecorder(), badSortReq); !isAppErrCode(err, apperr.CodeValidationFailed) {
		t.Fatalf("expected %s for invalid sort/order, got %v", apperr.CodeValidationFailed, err)
	}
}

func TestHandlerDeleteRejectsSelf(t *testing.T) {
	selfID := uuid.New()
	h := NewHandler(NewService(&stubUserStore{}), httpx.NewResponder(nil, nil), nil, nil)

	r := chi.NewRouter()
	r.Delete("/users/{id}", func(w http.ResponseWriter, req *http.Request) {
		err := h.Delete(w, req)
		if !isAppErrCode(err, CodeSelfOperationForbidden) {
			t.Fatalf("expected %s, got %v", CodeSelfOperationForbidden, err)
		}
	})

	req := httptest.NewRequest(http.MethodDelete, "/users/"+selfID.String(), nil)
	req = req.WithContext(security.WithPrincipal(req.Context(), security.Principal{UserID: selfID}))
	r.ServeHTTP(httptest.NewRecorder(), req)
}

func TestHandlerUUIDValidation(t *testing.T) {
	h := NewHandler(nil, httpx.NewResponder(nil, nil), nil, nil)

	r := chi.NewRouter()
	r.Get("/users/{id}/roles", func(w http.ResponseWriter, req *http.Request) {
		err := h.GetRoles(w, req)
		if err == nil {
			t.Fatal("expected validation error for invalid uuid")
		}
		if !isAppErrCode(err, apperr.CodeValidationFailed) {
			t.Fatalf("expected %s, got %v", apperr.CodeValidationFailed, err)
		}
	})

	req := httptest.NewRequest(http.MethodGet, "/users/not-a-uuid/roles", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
}
