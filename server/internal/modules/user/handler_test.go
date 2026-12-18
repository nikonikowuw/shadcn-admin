package user

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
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
