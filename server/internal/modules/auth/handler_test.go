package auth

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"tianshu/server/internal/modules/auth/internal/authdb"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/config"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/i18n"
	"tianshu/server/internal/platform/security"
)

func newRefreshTestHandler(t *testing.T, store *stubAuthStore) http.HandlerFunc {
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

	svc, _ := newUnitAuthService(t, store)
	cfg := config.AuthConfig{RefreshTokenTTL: 24 * time.Hour}
	res := httpx.NewResponder(slog.New(slog.NewTextHandler(io.Discard, nil)), cat)
	h := NewHandler(svc, res, cfg, nil, nil)
	return res.Wrap(h.Refresh)
}

func newRefreshRequest(cookieValue string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	req.AddCookie(&http.Cookie{Name: RefreshCookieName, Value: cookieValue})
	return req
}

func responseCookie(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestHandlerRefreshStalePreservesCookie(t *testing.T) {
	store := &stubAuthStore{}
	refresh := newRefreshTestHandler(t, store)

	// Stale rotation: 401 AUTH_REFRESH_STALE and no Set-Cookie at all, so another
	// tab's freshly written cookie survives in the browser.
	store.rotateOutcome = RotateOutcome{Stale: true}
	rec := httptest.NewRecorder()
	refresh(rec, newRefreshRequest("old-cookie"))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for stale refresh, got %d: %s", rec.Code, rec.Body.String())
	}
	var staleBody apperr.AppError
	if err := json.Unmarshal(rec.Body.Bytes(), &staleBody); err != nil {
		t.Fatalf("decode stale body: %v", err)
	}
	if staleBody.Code != CodeRefreshStale {
		t.Fatalf("expected code %s, got %+v", CodeRefreshStale, staleBody)
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Fatalf("stale refresh must not set or clear cookies, got %+v", rec.Result().Cookies())
	}

	// All other refresh failures must still clear the refresh cookie.
	cases := []struct {
		name    string
		outcome RotateOutcome
		code    string
	}{
		{name: "reused", outcome: RotateOutcome{ReuseDetected: true}, code: CodeRefreshReused},
		{name: "expired", outcome: RotateOutcome{Expired: true}, code: CodeRefreshInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store.rotateOutcome = tc.outcome
			rec := httptest.NewRecorder()
			refresh(rec, newRefreshRequest("old-cookie"))
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("expected 401, got %d: %s", rec.Code, rec.Body.String())
			}
			var body apperr.AppError
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode error body: %v", err)
			}
			if body.Code != tc.code {
				t.Fatalf("expected code %s, got %+v", tc.code, body)
			}
			cleared := responseCookie(rec, RefreshCookieName)
			if cleared == nil || cleared.MaxAge >= 0 {
				t.Fatalf("expected refresh cookie to be cleared, got %+v", cleared)
			}
		})
	}
}

func TestHandlerRefreshSuccessSetsRotatedCookie(t *testing.T) {
	store := &stubAuthStore{}
	refresh := newRefreshTestHandler(t, store)

	uid, err := security.NewID()
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}
	store.rotateOutcome = RotateOutcome{
		User: authdb.User{
			ID:          uid,
			Email:       "rotated@example.com",
			DisplayName: "Rotated",
			Role:        RoleUser,
		},
	}

	rec := httptest.NewRecorder()
	refresh(rec, newRefreshRequest("old-cookie"))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on successful refresh, got %d: %s", rec.Code, rec.Body.String())
	}
	cookie := responseCookie(rec, RefreshCookieName)
	if cookie == nil || cookie.Value == "" || cookie.Value == "old-cookie" {
		t.Fatalf("expected rotated refresh cookie, got %+v", cookie)
	}
	if !cookie.HttpOnly {
		t.Fatal("rotated refresh cookie must remain HttpOnly")
	}
}

func TestHandlerChangePasswordClearsRefreshCookie(t *testing.T) {
	pwHash, err := security.HashPassword("CurrentPass!1")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	uid, err := security.NewID()
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}
	store := &stubAuthStore{
		userByID: authdb.User{
			ID:           uid,
			Email:        "alice@example.com",
			PasswordHash: pwHash,
			DisplayName:  "Alice",
			Role:         RoleUser,
			Status:       "active",
		},
	}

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

	svc, _ := newUnitAuthService(t, store)
	res := httpx.NewResponder(slog.New(slog.NewTextHandler(io.Discard, nil)), cat)
	h := NewHandler(svc, res, config.AuthConfig{RefreshTokenTTL: 24 * time.Hour}, nil, nil)
	handler := res.Wrap(h.ChangePassword)

	body := bytes.NewBufferString(`{"current_password":"CurrentPass!1","new_password":"NewStrongPass!2"}`)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/auth/me/password", body)
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(security.WithPrincipal(req.Context(), security.Principal{
		UserID: uid,
		Role:   RoleUser,
	}))

	rec := httptest.NewRecorder()
	handler(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 No Content, got %d: %s", rec.Code, rec.Body.String())
	}
	cleared := responseCookie(rec, RefreshCookieName)
	if cleared == nil || cleared.MaxAge >= 0 {
		t.Fatalf("expected refresh cookie to be cleared, got %+v", cleared)
	}
}
