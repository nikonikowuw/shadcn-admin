package sysconfig

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/security"
)

func TestHandlerSiteLogoEndpoints(t *testing.T) {
	store := newMemoryStore()
	logoMgr := newStubLogoManager()
	svc := NewService(store).WithLogoManager(logoMgr)

	res := httpx.NewResponder(slog.New(slog.NewTextHandler(io.Discard, nil)), nil)

	actorID := uuid.Must(uuid.NewV7())
	authMW := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := security.WithPrincipal(r.Context(), security.Principal{UserID: actorID})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
	permMW := func(_ string) func(http.Handler) http.Handler {
		return func(next http.Handler) http.Handler { return next }
	}

	h := NewHandler(svc, res, authMW, permMW)
	router := chi.NewRouter()
	h.RegisterRoutes(router)

	// 1. Missing custom logo returns 404 on anonymous public endpoint.
	rec404 := httptest.NewRecorder()
	router.ServeHTTP(rec404, httptest.NewRequest(http.MethodGet, "/configs/public/logo", nil))
	if rec404.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when no custom logo configured, got %d: %s", rec404.Code, rec404.Body.String())
	}

	// 2. Multipart upload without "file" part returns 400 CONFIG_LOGO_MISSING.
	var emptyBuf bytes.Buffer
	emptyMW := multipart.NewWriter(&emptyBuf)
	_ = emptyMW.WriteField("other", "1")
	_ = emptyMW.Close()
	missingReq := httptest.NewRequest(http.MethodPost, "/configs/site-logo", &emptyBuf)
	missingReq.Header.Set("Content-Type", emptyMW.FormDataContentType())
	missingRec := httptest.NewRecorder()
	router.ServeHTTP(missingRec, missingReq)
	if missingRec.Code != http.StatusBadRequest || !strings.Contains(missingRec.Body.String(), CodeSiteLogoMissing) {
		t.Fatalf("expected 400 CONFIG_LOGO_MISSING, got %d: %s", missingRec.Code, missingRec.Body.String())
	}

	// 3. Upload valid logo returns 200 with cache-busted logo_url.
	pngBytes := []byte("\x89PNG\r\n\x1a\nfake-png-content")
	var upBuf bytes.Buffer
	upMW := multipart.NewWriter(&upBuf)
	part, err := upMW.CreateFormFile("file", "brand.png")
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	_, _ = part.Write(pngBytes)
	_ = upMW.Close()

	upReq := httptest.NewRequest(http.MethodPost, "/configs/site-logo", &upBuf)
	upReq.Header.Set("Content-Type", upMW.FormDataContentType())
	upRec := httptest.NewRecorder()
	router.ServeHTTP(upRec, upReq)
	if upRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on logo upload, got %d: %s", upRec.Code, upRec.Body.String())
	}
	var upResp SiteLogoResponse
	if unmarshalErr := json.Unmarshal(upRec.Body.Bytes(), &upResp); unmarshalErr != nil {
		t.Fatalf("decode upload response: %v", unmarshalErr)
	}
	if !strings.HasPrefix(upResp.LogoURL, "/api/v1/configs/public/logo?v=") {
		t.Fatalf("unexpected logo_url: %q", upResp.LogoURL)
	}

	// 4. Versioned anonymous GET returns 200 with immutable cache + strict security headers.
	versionedPath := strings.TrimPrefix(upResp.LogoURL, "/api/v1")
	getRec := httptest.NewRecorder()
	router.ServeHTTP(getRec, httptest.NewRequest(http.MethodGet, versionedPath, nil))
	if getRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on versioned public logo, got %d", getRec.Code)
	}
	if got := getRec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q, want nosniff", got)
	}
	if got := getRec.Header().Get("Content-Security-Policy"); got != "default-src 'none'" {
		t.Fatalf("Content-Security-Policy = %q, want default-src 'none'", got)
	}
	if got := getRec.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Fatalf("Cache-Control = %q, want immutable", got)
	}
	if !bytes.Equal(getRec.Body.Bytes(), pngBytes) {
		t.Fatalf("public logo body mismatch")
	}
	etag := getRec.Header().Get("ETag")
	if etag == "" {
		t.Fatal("expected non-empty ETag on logo response")
	}

	// 5. Conditional GET with matching ETag returns 304 Not Modified without opening the file stream.
	openBefore := logoMgr.openCalls
	condReq := httptest.NewRequest(http.MethodGet, versionedPath, nil)
	condReq.Header.Set("If-None-Match", etag)
	condRec := httptest.NewRecorder()
	router.ServeHTTP(condRec, condReq)
	if condRec.Code != http.StatusNotModified {
		t.Fatalf("expected 304 on matching ETag, got %d", condRec.Code)
	}
	if logoMgr.openCalls != openBefore {
		t.Fatalf("expected 304 response to skip OpenLogo: calls=%d->%d", openBefore, logoMgr.openCalls)
	}

	// 6. Unversioned GET uses short revalidating cache instead of immutable.
	unverRec := httptest.NewRecorder()
	router.ServeHTTP(unverRec, httptest.NewRequest(http.MethodGet, "/configs/public/logo", nil))
	if unverRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on unversioned public logo, got %d", unverRec.Code)
	}
	if got := unverRec.Header().Get("Cache-Control"); got != "public, max-age=60, must-revalidate" {
		t.Fatalf("unversioned Cache-Control = %q, want short must-revalidate", got)
	}

	// 7. GET /configs/public returns ETag and responds 304 on matching If-None-Match.
	pubRec := httptest.NewRecorder()
	router.ServeHTTP(pubRec, httptest.NewRequest(http.MethodGet, "/configs/public", nil))
	if pubRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /configs/public, got %d", pubRec.Code)
	}
	if got := pubRec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Fatalf("public configs Cache-Control = %q, want no-cache", got)
	}
	pubETag := pubRec.Header().Get("ETag")
	if pubETag == "" {
		t.Fatal("expected non-empty ETag on /configs/public")
	}
	pubCondReq := httptest.NewRequest(http.MethodGet, "/configs/public", nil)
	pubCondReq.Header.Set("If-None-Match", pubETag)
	pubCondRec := httptest.NewRecorder()
	router.ServeHTTP(pubCondRec, pubCondReq)
	if pubCondRec.Code != http.StatusNotModified {
		t.Fatalf("expected 304 on matching /configs/public ETag, got %d", pubCondRec.Code)
	}

	// 8. Oversized multipart upload returns 413 CONFIG_LOGO_TOO_LARGE.
	logoMgr.maxBytes = 16
	var bigBuf bytes.Buffer
	bigMW := multipart.NewWriter(&bigBuf)
	bigPart, err := bigMW.CreateFormFile("file", "huge.png")
	if err != nil {
		t.Fatalf("CreateFormFile huge: %v", err)
	}
	_, _ = bigPart.Write(bytes.Repeat([]byte("a"), logoMultipartOverheadBytes+32))
	_ = bigMW.Close()
	bigReq := httptest.NewRequest(http.MethodPost, "/configs/site-logo", &bigBuf)
	bigReq.Header.Set("Content-Type", bigMW.FormDataContentType())
	bigRec := httptest.NewRecorder()
	router.ServeHTTP(bigRec, bigReq)
	if bigRec.Code != http.StatusRequestEntityTooLarge || !strings.Contains(bigRec.Body.String(), CodeSiteLogoTooLarge) {
		t.Fatalf("expected 413 CONFIG_LOGO_TOO_LARGE, got %d: %s", bigRec.Code, bigRec.Body.String())
	}
	logoMgr.maxBytes = 2 << 20

	// 9. DELETE resets logo to empty string and public logo returns 404 again.
	delRec := httptest.NewRecorder()
	router.ServeHTTP(delRec, httptest.NewRequest(http.MethodDelete, "/configs/site-logo", nil))
	if delRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on delete logo, got %d: %s", delRec.Code, delRec.Body.String())
	}
	var delResp SiteLogoResponse
	if err := json.Unmarshal(delRec.Body.Bytes(), &delResp); err != nil || delResp.LogoURL != "" {
		t.Fatalf("unexpected delete response: %+v err=%v", delResp, err)
	}
	afterDelRec := httptest.NewRecorder()
	router.ServeHTTP(afterDelRec, httptest.NewRequest(http.MethodGet, "/configs/public/logo", nil))
	if afterDelRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after deleting custom logo, got %d", afterDelRec.Code)
	}
}
