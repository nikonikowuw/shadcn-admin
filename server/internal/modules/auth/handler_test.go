package auth

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"tianshu/server/internal/modules"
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
	moduleBundles, err := modules.LocaleBundles("auth")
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

	// Definitive refresh failures must still clear the refresh cookie.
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

func TestHandlerRefreshResponsePreparationFailurePreservesCookie(t *testing.T) {
	store := &stubAuthStore{roleReadErr: errors.New("database unavailable")}
	refresh := newRefreshTestHandler(t, store)
	rec := httptest.NewRecorder()
	refresh(rec, newRefreshRequest("old-cookie"))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected transient refresh error, got %d: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Values("Set-Cookie"); len(got) != 0 {
		t.Fatalf("transient refresh errors must not alter cookies, got %v", got)
	}
}

func TestHandlerRefreshSuccessSetsRotatedCookie(t *testing.T) {
	store := &stubAuthStore{}
	refresh := newRefreshTestHandler(t, store)

	uid, err := security.NewID()
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}
	store.userByID = authdb.User{
		ID:          uid,
		Email:       "rotated@example.com",
		DisplayName: "Rotated",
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
	pwHash, err := security.HashPasswordContext(t.Context(), "CurrentPass!1")
	if err != nil {
		t.Fatalf("HashPasswordContext: %v", err)
	}
	uid, err := security.NewID()
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}
	store := &stubAuthStore{
		userByID: authdb.User{
			ID:           uid,
			Email:        "alice@example.com",
			PasswordHash: &pwHash,
			DisplayName:  "Alice",
			Status:       "active",
		},
	}

	platformBundles, err := i18n.DefaultBundles()
	if err != nil {
		t.Fatalf("DefaultBundles: %v", err)
	}
	moduleBundles, err := modules.LocaleBundles("auth")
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

func newSessionTestHandler(t *testing.T, store *stubAuthStore) (*Handler, *httpx.Responder) {
	t.Helper()

	platformBundles, err := i18n.DefaultBundles()
	if err != nil {
		t.Fatalf("DefaultBundles: %v", err)
	}
	moduleBundles, err := modules.LocaleBundles("auth")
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
	return h, res
}

func TestHandlerSessions(t *testing.T) {
	uid, err := security.NewID()
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}
	fam1, err := security.NewID()
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}
	fam2, err := security.NewID()
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}
	now := time.Now().UTC()

	store := &stubAuthStore{
		currentFamilyID: fam1,
		revokeRows:      1,
		activeSessions: []authdb.ListActiveRefreshTokensByUserRow{
			{
				ID:        uid,
				FamilyID:  fam1,
				UserAgent: "Mozilla/5.0",
				IpAddress: "127.0.0.1",
				CreatedAt: now,
				ExpiresAt: now.Add(24 * time.Hour),
			},
			{
				ID:        uid,
				FamilyID:  fam2,
				UserAgent: "curl/8.0",
				IpAddress: "10.0.0.5",
				CreatedAt: now.Add(-time.Hour),
				ExpiresAt: now.Add(23 * time.Hour),
			},
		},
	}

	h, res := newSessionTestHandler(t, store)
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			ctx := security.WithPrincipal(req.Context(), security.Principal{UserID: uid, Role: RoleUser})
			next.ServeHTTP(w, req.WithContext(ctx))
		})
	})
	r.Get("/sessions", res.Wrap(h.ListSessions))
	r.Delete("/sessions", res.Wrap(h.RevokeSessions))
	r.Delete("/sessions/{id}", res.Wrap(h.RevokeSession))

	// GET /sessions marks current session via cookie.
	req := httptest.NewRequest(http.MethodGet, "/sessions", nil)
	req.AddCookie(&http.Cookie{Name: RefreshCookieName, Value: "current-cookie"})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var listed SessionsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatalf("decode sessions: %v", err)
	}
	if len(listed.Items) != 2 || !listed.Items[0].IsCurrent || listed.Items[1].IsCurrent {
		t.Fatalf("unexpected session list: %+v", listed)
	}

	// DELETE /sessions/{otherID} preserves refresh cookie.
	req = httptest.NewRequest(http.MethodDelete, "/sessions/"+fam2.String(), nil)
	req.AddCookie(&http.Cookie{Name: RefreshCookieName, Value: "current-cookie"})
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Fatalf("revoking another session must not clear current cookie, got %+v", rec.Result().Cookies())
	}

	// DELETE /sessions/{currentID} clears refresh cookie.
	req = httptest.NewRequest(http.MethodDelete, "/sessions/"+fam1.String(), nil)
	req.AddCookie(&http.Cookie{Name: RefreshCookieName, Value: "current-cookie"})
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}
	if cleared := responseCookie(rec, RefreshCookieName); cleared == nil || cleared.MaxAge >= 0 {
		t.Fatalf("revoking current session must clear refresh cookie, got %+v", cleared)
	}

	// DELETE /sessions?scope=others keeps current family and does not clear cookie.
	req = httptest.NewRequest(http.MethodDelete, "/sessions?scope=others", nil)
	req.AddCookie(&http.Cookie{Name: RefreshCookieName, Value: "current-cookie"})
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}
	if store.keptFamilyID != fam1 {
		t.Fatalf("expected keptFamilyID=%s, got %s", fam1, store.keptFamilyID)
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Fatalf("scope=others must not clear current cookie, got %+v", rec.Result().Cookies())
	}

	// DELETE /sessions?scope=all (default) revokes all user sessions and clears cookie.
	req = httptest.NewRequest(http.MethodDelete, "/sessions", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}
	if cleared := responseCookie(rec, RefreshCookieName); cleared == nil || cleared.MaxAge >= 0 {
		t.Fatalf("scope=all must clear refresh cookie, got %+v", cleared)
	}

	// Invalid scope returns 422 VALIDATION_FAILED.
	req = httptest.NewRequest(http.MethodDelete, "/sessions?scope=bogus", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for invalid scope, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandlerAvatarUploadAndDelete(t *testing.T) {
	uid := uuid.New()
	avatarID := uuid.New()
	store := &stubAuthStore{
		userByID: authdb.User{
			ID:          uid,
			Email:       "me@example.com",
			DisplayName: "Me",
			Status:      "active",
		},
	}
	platformBundles, err := i18n.DefaultBundles()
	if err != nil {
		t.Fatalf("DefaultBundles: %v", err)
	}
	moduleBundles, err := modules.LocaleBundles("auth")
	if err != nil {
		t.Fatalf("LocaleBundles: %v", err)
	}
	cat, err := i18n.NewCatalog(append(platformBundles, moduleBundles...)...)
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}

	svc, _ := newUnitAuthService(t, store)
	mgr := &stubAvatarManager{maxBytes: 64, uploadedID: avatarID}
	svc.WithAvatarManager(mgr)
	res := httpx.NewResponder(slog.New(slog.NewTextHandler(io.Discard, nil)), cat)
	authMW := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := security.WithPrincipal(r.Context(), security.Principal{UserID: uid, Role: RoleUser})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
	h := NewHandler(svc, res, config.AuthConfig{}, authMW, nil)
	r := chi.NewRouter()
	h.RegisterRoutes(r)

	// Upload missing file returns 400 AUTH_AVATAR_MISSING.
	var emptyBody bytes.Buffer
	emptyMW := multipart.NewWriter(&emptyBody)
	_ = emptyMW.WriteField("other", "x")
	_ = emptyMW.Close()
	req := httptest.NewRequest(http.MethodPost, "/auth/me/avatar", &emptyBody)
	req.Header.Set("Content-Type", emptyMW.FormDataContentType())
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing avatar file, got %d: %s", rec.Code, rec.Body.String())
	}
	var errBody apperr.AppError
	if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil || errBody.Code != CodeAvatarMissing {
		t.Fatalf("expected code %s, got %s", CodeAvatarMissing, rec.Body.String())
	}

	// Oversized avatar returns 413 AUTH_AVATAR_TOO_LARGE.
	var bigBody bytes.Buffer
	bigMW := multipart.NewWriter(&bigBody)
	fw, _ := bigMW.CreateFormFile("file", "big.png")
	_, _ = fw.Write(bytes.Repeat([]byte("a"), 128))
	_ = bigMW.Close()
	req = httptest.NewRequest(http.MethodPost, "/auth/me/avatar", &bigBody)
	req.Header.Set("Content-Type", bigMW.FormDataContentType())
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for oversized avatar, got %d: %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil || errBody.Code != CodeAvatarTooLarge {
		t.Fatalf("expected code %s, got %s", CodeAvatarTooLarge, rec.Body.String())
	}

	// Valid upload returns 200 with avatar_url.
	var okBody bytes.Buffer
	okMW := multipart.NewWriter(&okBody)
	fw, _ = okMW.CreateFormFile("file", "ok.png")
	_, _ = fw.Write([]byte("png-data"))
	_ = okMW.Close()
	req = httptest.NewRequest(http.MethodPost, "/auth/me/avatar", &okBody)
	req.Header.Set("Content-Type", okMW.FormDataContentType())
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for avatar upload, got %d: %s", rec.Code, rec.Body.String())
	}
	var userResp UserResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &userResp); err != nil {
		t.Fatalf("decode upload response: %v", err)
	}
	if userResp.AvatarFileID == nil || *userResp.AvatarFileID != avatarID {
		t.Fatalf("unexpected avatar_file_id: %+v", userResp)
	}

	// Delete returns 200 and clears avatar_url.
	req = httptest.NewRequest(http.MethodDelete, "/auth/me/avatar", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for delete avatar, got %d: %s", rec.Code, rec.Body.String())
	}
	var deletedResp UserResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &deletedResp); err != nil {
		t.Fatalf("decode delete response: %v", err)
	}
	if deletedResp.AvatarFileID != nil || deletedResp.AvatarURL != "" {
		t.Fatalf("expected cleared avatar after delete, got %+v", deletedResp)
	}
}
