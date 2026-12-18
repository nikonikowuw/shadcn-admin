package database_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/database"
)

func TestMapError(t *testing.T) {
	cases := []struct {
		name       string
		input      error
		wantStatus int
		wantCode   string
	}{
		{
			name:       "no rows maps to 404",
			input:      pgx.ErrNoRows,
			wantStatus: http.StatusNotFound,
			wantCode:   apperr.CodeNotFound,
		},
		{
			name:       "unique violation maps to 409",
			input:      &pgconn.PgError{Code: "23505", ConstraintName: "users_email_idx"},
			wantStatus: http.StatusConflict,
			wantCode:   apperr.CodeConflict,
		},
		{
			name:       "foreign key violation maps to 409",
			input:      &pgconn.PgError{Code: "23503"},
			wantStatus: http.StatusConflict,
			wantCode:   apperr.CodeConflict,
		},
		{
			name:       "check constraint violation maps to 422",
			input:      &pgconn.PgError{Code: "23514"},
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   apperr.CodeValidationFailed,
		},
		{
			name:       "invalid uuid syntax maps to 400",
			input:      &pgconn.PgError{Code: "22P02"},
			wantStatus: http.StatusBadRequest,
			wantCode:   apperr.CodeBadRequest,
		},
		{
			name:       "unknown error maps to 500",
			input:      errors.New("unexpected driver timeout"),
			wantStatus: http.StatusInternalServerError,
			wantCode:   apperr.CodeInternal,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mapped := database.MapError(tc.input)
			appErr, ok := apperr.As(mapped)
			if !ok {
				t.Fatalf("expected AppError, got %T", mapped)
			}
			if appErr.HTTPStatus != tc.wantStatus || appErr.Code != tc.wantCode {
				t.Fatalf("got (%d, %s), want (%d, %s)", appErr.HTTPStatus, appErr.Code, tc.wantStatus, tc.wantCode)
			}
		})
	}
}

func TestWhereBuilderAndOrderByAllowlist(t *testing.T) {
	wb := database.NewWhereBuilder()
	if wb.SQL() != "" {
		t.Fatalf("expected empty SQL, got %q", wb.SQL())
	}

	wb.And("user_id = @user_id", "user_id", "u1").
		And("status = @status", "status", "active")

	if wb.SQL() != "WHERE user_id = @user_id AND status = @status" {
		t.Fatalf("unexpected WHERE clause: %q", wb.SQL())
	}
	if wb.Args()["status"] != "active" {
		t.Fatalf("unexpected args: %+v", wb.Args())
	}

	allow := map[string]string{
		"created_at": "created_at",
		"title":      "title",
	}

	// Malicious SQL injection payload falls back to safe default.
	gotInject := database.ResolveOrderBy("title; DROP TABLE users;--", "asc", allow, "created_at DESC, id DESC")
	if gotInject != "created_at DESC, id DESC" {
		t.Fatalf("expected fallback default order, got %q", gotInject)
	}

	gotValid := database.ResolveOrderBy("title", "asc", allow, "created_at DESC")
	if gotValid != "title ASC" {
		t.Fatalf("expected 'title ASC', got %q", gotValid)
	}
}

func TestNormalizePagination(t *testing.T) {
	p, s, o := database.NormalizePagination(0, 999)
	if p != 1 || s != database.MaxPageSize || o != 0 {
		t.Fatalf("got (%d, %d, %d), want (1, %d, 0)", p, s, o, database.MaxPageSize)
	}
	p, s, o = database.NormalizePagination(3, 0)
	if p != 3 || s != database.DefaultPageSize || o != 40 {
		t.Fatalf("got (%d, %d, %d), want (3, %d, 40)", p, s, o, database.DefaultPageSize)
	}
}

func TestEscapeLikePattern(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{in: "plain", want: "plain"},
		{in: "100%", want: `100\%`},
		{in: "a_b", want: `a\_b`},
		{in: `a\b%c_d`, want: `a\\b\%c\_d`},
	}
	for _, tc := range cases {
		if got := database.EscapeLikePattern(tc.in); got != tc.want {
			t.Errorf("EscapeLikePattern(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
