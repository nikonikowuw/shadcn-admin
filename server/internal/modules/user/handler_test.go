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
	if !apperr.HasCode(err, apperr.CodeValidationFailed) {
		t.Fatalf("expected %s, got %v", apperr.CodeValidationFailed, err)
	}

	for _, badSort := range []string{"password_hash", "display_name", "status", "updated_at"} {
		badSortReq := httptest.NewRequest(http.MethodGet, "/api/v1/users?sort="+badSort+"&order=asc", nil)
		if err := h.List(httptest.NewRecorder(), badSortReq); !apperr.HasCode(err, apperr.CodeValidationFailed) {
			t.Fatalf("expected %s for invalid sort=%q, got %v", apperr.CodeValidationFailed, badSort, err)
		}
	}

	badOrderReq := httptest.NewRequest(http.MethodGet, "/api/v1/users?sort=email&order=sideways", nil)
	if err := h.List(httptest.NewRecorder(), badOrderReq); !apperr.HasCode(err, apperr.CodeValidationFailed) {
		t.Fatalf("expected %s for invalid order, got %v", apperr.CodeValidationFailed, err)
	}
}

func TestResolveUserListOrder(t *testing.T) {
	tests := []struct {
		name     string
		sort     string
		order    string
		wantExpr string
		wantDir  string
	}{
		{name: "default", sort: "", order: "", wantExpr: "u.created_at", wantDir: "DESC"},
		{name: "created_at asc", sort: "created_at", order: "asc", wantExpr: "u.created_at", wantDir: "ASC"},
		{name: "email uses lower index expression", sort: " EMAIL ", order: "ASC", wantExpr: "lower(u.email)", wantDir: "ASC"},
		{name: "email desc", sort: "email", order: "desc", wantExpr: "lower(u.email)", wantDir: "DESC"},
		{name: "disallowed column falls back to created_at", sort: "display_name", order: "asc", wantExpr: "u.created_at", wantDir: "ASC"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			expr, dir := resolveUserListOrder(tc.sort, tc.order)
			if expr != tc.wantExpr || dir != tc.wantDir {
				t.Fatalf("resolveUserListOrder(%q, %q) = (%q, %q), want (%q, %q)", tc.sort, tc.order, expr, dir, tc.wantExpr, tc.wantDir)
			}
		})
	}
}

func TestHandlerDeleteRejectsSelf(t *testing.T) {
	selfID := uuid.New()
	h := NewHandler(NewService(&stubUserStore{}), httpx.NewResponder(nil, nil), nil, nil)

	r := chi.NewRouter()
	r.Delete("/users/{id}", func(w http.ResponseWriter, req *http.Request) {
		err := h.Delete(w, req)
		if !apperr.HasCode(err, CodeSelfOperationForbidden) {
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
		if !apperr.HasCode(err, apperr.CodeValidationFailed) {
			t.Fatalf("expected %s, got %v", apperr.CodeValidationFailed, err)
		}
	})

	req := httptest.NewRequest(http.MethodGet, "/users/not-a-uuid/roles", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
}
