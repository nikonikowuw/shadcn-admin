package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/middleware"
	"tianshu/server/internal/platform/security"
)

type uploadDeadlineRecorder struct {
	*httptest.ResponseRecorder
	readDeadline  time.Time
	writeDeadline time.Time
}

func (w *uploadDeadlineRecorder) SetReadDeadline(deadline time.Time) error {
	w.readDeadline = deadline
	return nil
}

func (w *uploadDeadlineRecorder) SetWriteDeadline(deadline time.Time) error {
	w.writeDeadline = deadline
	return nil
}

func TestHandlerUploadDownloadAndHeaders(t *testing.T) {
	userID := uuid.New()
	otherID := uuid.New()
	svc, repo, _, _ := newTestService(t, stubPerms{allow: map[string]bool{}})
	res := httpx.NewResponder(slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	authMW := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor := userID
			if r.Header.Get("X-Test-User") == "other" {
				actor = otherID
			}
			ctx := security.WithPrincipal(r.Context(), security.Principal{
				UserID: actor,
				Role:   "user",
			})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}

	h := NewHandler(svc, res, authMW, 30*time.Second, nil)
	router := chi.NewRouter()
	h.RegisterRoutes(router)

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("category", "attachment")
	fw, err := mw.CreateFormFile("file", "pixel.png")
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	pngBytes := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D}
	_, _ = fw.Write(pngBytes)
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/files", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := &uploadDeadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /files status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if rec.readDeadline.IsZero() || rec.writeDeadline.IsZero() {
		t.Fatalf("expected upload read and write deadlines, got read=%v write=%v", rec.readDeadline, rec.writeDeadline)
	}
	var created FileDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal created: %v", err)
	}
	if created.MIMEType != "image/png" {
		t.Fatalf("MIMEType = %q, want image/png", created.MIMEType)
	}

	// Inline download returns nosniff + ETag + exact bytes.
	dlReq := httptest.NewRequest(http.MethodGet, "/files/"+created.ID.String()+"/download?inline=1", nil)
	dlRec := httptest.NewRecorder()
	router.ServeHTTP(dlRec, dlReq)
	if dlRec.Code != http.StatusOK {
		t.Fatalf("GET download status = %d, body = %s", dlRec.Code, dlRec.Body.String())
	}
	if dlRec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("missing X-Content-Type-Options: nosniff")
	}
	if !bytes.Equal(dlRec.Body.Bytes(), pngBytes) {
		t.Fatal("downloaded payload mismatch")
	}

	// If-None-Match returns 304 for inline image with private Cache-Control.
	nmReq := httptest.NewRequest(http.MethodGet, "/files/"+created.ID.String()+"/download?inline=1", nil)
	nmReq.Header.Set("If-None-Match", dlRec.Header().Get("ETag"))
	nmRec := httptest.NewRecorder()
	router.ServeHTTP(nmRec, nmReq)
	if nmRec.Code != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified, got %d", nmRec.Code)
	}
	if nmRec.Header().Get("Cache-Control") != "private, max-age=300" {
		t.Fatalf("expected private Cache-Control on 304, got %q", nmRec.Header().Get("Cache-Control"))
	}

	// Non-owner cannot download or delete private file (403).
	forbidReq := httptest.NewRequest(http.MethodGet, "/files/"+created.ID.String()+"/download", nil)
	forbidReq.Header.Set("X-Test-User", "other")
	forbidRec := httptest.NewRecorder()
	router.ServeHTTP(forbidRec, forbidReq)
	if forbidRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-owner download, got %d", forbidRec.Code)
	}

	// Owner DELETE returns 204 No Content.
	delReq := httptest.NewRequest(http.MethodDelete, "/files/"+created.ID.String(), nil)
	delRec := httptest.NewRecorder()
	router.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 for DELETE, got %d: %s", delRec.Code, delRec.Body.String())
	}

	// Metadata field arriving after file must return 400 and soft-delete the uploaded row.
	var badOrderBody bytes.Buffer
	badMW := multipart.NewWriter(&badOrderBody)
	fw2, _ := badMW.CreateFormFile("file", "late.png")
	_, _ = fw2.Write(pngBytes)
	_ = badMW.WriteField("category", "avatar")
	_ = badMW.Close()

	badOrderReq := httptest.NewRequest(http.MethodPost, "/files", &badOrderBody)
	badOrderReq.Header.Set("Content-Type", badMW.FormDataContentType())
	badOrderRec := httptest.NewRecorder()
	router.ServeHTTP(badOrderRec, badOrderReq)
	if badOrderRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when metadata follows file, got %d: %s", badOrderRec.Code, badOrderRec.Body.String())
	}
	repo.mu.Lock()
	for id, row := range repo.rows {
		if row.OriginalName == "late.png" && row.DeletedAt == nil {
			repo.mu.Unlock()
			t.Fatalf("expected late.png (%s) to be soft-deleted on 400", id)
		}
	}
	repo.mu.Unlock()

	// Only attachment uploads are permitted via POST /files; avatar/branding/import/export are system-managed.
	for _, rejected := range []string{"avatar", "branding", "import", "export"} {
		badCatReq := httptest.NewRequest(http.MethodPost, "/files?category="+rejected, nil)
		badCatRec := httptest.NewRecorder()
		router.ServeHTTP(badCatRec, badCatReq)
		if badCatRec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for category=%s via /files, got %d: %s", rejected, badCatRec.Code, badCatRec.Body.String())
		}
	}

	// Multipart category field is held to the same restriction even when the query param is omitted or valid.
	for _, rejected := range []string{"avatar", "branding", "import", "export"} {
		var formBuf bytes.Buffer
		formMW := multipart.NewWriter(&formBuf)
		_ = formMW.WriteField("category", rejected)
		fwCat, _ := formMW.CreateFormFile("file", "bad.png")
		_, _ = fwCat.Write(pngBytes)
		_ = formMW.Close()

		badFormReq := httptest.NewRequest(http.MethodPost, "/files?category=attachment", &formBuf)
		badFormReq.Header.Set("Content-Type", formMW.FormDataContentType())
		badFormRec := httptest.NewRecorder()
		router.ServeHTTP(badFormRec, badFormReq)
		if badFormRec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for multipart category=%s, got %d: %s", rejected, badFormRec.Code, badFormRec.Body.String())
		}
	}

	// Oversize attachment upload returns 413 Request Entity Too Large.
	var bigBody bytes.Buffer
	bigMW := multipart.NewWriter(&bigBody)
	fw3, _ := bigMW.CreateFormFile("file", "big.png")
	_, _ = fw3.Write(append(append([]byte{}, pngBytes...), make([]byte, 5000)...))
	_ = bigMW.Close()

	bigReq := httptest.NewRequest(http.MethodPost, "/files?category=attachment", &bigBody)
	bigReq.Header.Set("Content-Type", bigMW.FormDataContentType())
	bigRec := httptest.NewRecorder()
	router.ServeHTTP(bigRec, bigReq)
	if bigRec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for oversized upload, got %d: %s", bigRec.Code, bigRec.Body.String())
	}
}

type downloadDeadlineRecorder struct {
	*httptest.ResponseRecorder
	deadlines         []time.Time
	deadlinesAtWrites []int
}

func (w *downloadDeadlineRecorder) SetWriteDeadline(deadline time.Time) error {
	w.deadlines = append(w.deadlines, deadline)
	return nil
}

func (w *downloadDeadlineRecorder) Write(p []byte) (int, error) {
	w.deadlinesAtWrites = append(w.deadlinesAtWrites, len(w.deadlines))
	return w.ResponseRecorder.Write(p)
}

func TestDownloadRenewsFiniteWriteDeadlinePerChunk(t *testing.T) {
	const idleTimeout = 5 * time.Second
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	owner := uuid.New()
	svc, _, _, _ := newTestService(t, stubPerms{})
	svc.WithDynamicLimits(func(context.Context) DynamicLimits { return DynamicLimits{MaxUploadBytes: 1 << 20} })
	payload := make([]byte, 96<<10)
	copy(payload, []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A})
	file, err := svc.Upload(t.Context(), &UploadParams{OriginalName: "large.png", UploadedBy: &owner}, bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("prepare file: %v", err)
	}
	res := httpx.NewResponder(log, nil)
	pass := func(next http.Handler) http.Handler { return next }
	h := NewHandler(svc, res, pass, idleTimeout, log)
	router := chi.NewRouter()
	router.Use(middleware.AccessLogWithIP(log, nil))
	h.RegisterRoutes(router)
	url := "/files/" + file.ID.String() + "/download?inline=1"

	for _, tc := range []struct {
		name   string
		userID uuid.UUID
		etag   string
		status int
	}{
		{name: "stream", userID: owner, status: http.StatusOK},
		{name: "not modified", userID: owner, etag: `"` + file.SHA256 + `"`, status: http.StatusNotModified},
		{name: "forbidden", userID: uuid.New(), status: http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := security.WithPrincipal(t.Context(), security.Principal{UserID: tc.userID})
			req := httptest.NewRequestWithContext(ctx, http.MethodGet, url, nil)
			req.Header.Set("If-None-Match", tc.etag)
			rec := &downloadDeadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
			before := time.Now()
			router.ServeHTTP(rec, req)
			after := time.Now()
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d", rec.Code, tc.status)
			}
			if tc.status != http.StatusOK {
				if len(rec.deadlines) != 0 {
					t.Fatalf("non-streaming response set deadlines: %v", rec.deadlines)
				}
				return
			}
			if !bytes.Equal(rec.Body.Bytes(), payload) || len(rec.deadlinesAtWrites) < 2 {
				t.Fatalf("downloaded %d bytes in %d writes", rec.Body.Len(), len(rec.deadlinesAtWrites))
			}
			for i, n := range rec.deadlinesAtWrites {
				if n != i+2 {
					t.Fatalf("write %d saw %d deadline updates, want %d", i, n, i+2)
				}
			}
			for _, deadline := range rec.deadlines {
				if deadline.Before(before.Add(idleTimeout)) || deadline.After(after.Add(idleTimeout)) {
					t.Fatalf("deadline %v is not bounded by the configured idle timeout", deadline)
				}
			}
		})
	}
}

func TestHandlerListSortValidationAndOrder(t *testing.T) {
	userID := uuid.New()
	svc, _, _, _ := newTestService(t, stubPerms{allow: map[string]bool{}})
	res := httpx.NewResponder(slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	authMW := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := security.WithPrincipal(r.Context(), security.Principal{
				UserID: userID,
				Role:   "user",
			})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}

	h := NewHandler(svc, res, authMW, 30*time.Second, nil)
	router := chi.NewRouter()
	h.RegisterRoutes(router)

	for _, rejected := range []string{"size_bytes", "original_name", "mime_type"} {
		req := httptest.NewRequest(http.MethodGet, "/files?sort_by="+rejected+"&sort_order=asc", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("expected 422 for sort_by=%s, got %d: %s", rejected, rec.Code, rec.Body.String())
		}
	}

	okReq := httptest.NewRequest(http.MethodGet, "/files?sort_by=created_at&sort_order=asc", nil)
	okRec := httptest.NewRecorder()
	router.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for sort_by=created_at&sort_order=asc, got %d: %s", okRec.Code, okRec.Body.String())
	}

	tests := []struct {
		name      string
		sortBy    string
		sortOrder string
		want      string
	}{
		{name: "default", sortBy: "", sortOrder: "", want: "created_at DESC, id DESC"},
		{name: "created_at asc aligns tie-breaker direction", sortBy: "created_at", sortOrder: "asc", want: "created_at ASC, id ASC"},
		{name: "created_at desc", sortBy: "created_at", sortOrder: "desc", want: "created_at DESC, id DESC"},
		{name: "disallowed sort_by falls back to default", sortBy: "size_bytes", sortOrder: "asc", want: "created_at DESC, id DESC"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolveFileListOrder(tc.sortBy, tc.sortOrder); got != tc.want {
				t.Fatalf("resolveFileListOrder(%q, %q) = %q, want %q", tc.sortBy, tc.sortOrder, got, tc.want)
			}
		})
	}
}
