package asynctask

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"tianshu/server/internal/modules/asynctask/internal/asynctaskdb"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/middleware"
	"tianshu/server/internal/platform/security"
	platformstorage "tianshu/server/internal/platform/storage"
)

type stubPermChecker struct {
	allow bool
	calls atomic.Int32
}

func (s *stubPermChecker) HasPermission(_ context.Context, _ uuid.UUID, _ string) (bool, error) {
	s.calls.Add(1)
	return s.allow, nil
}

type errNotExistArtifactStore struct{}

func (errNotExistArtifactStore) Driver() string { return "stub" }

func (errNotExistArtifactStore) Put(_ context.Context, _ string, _ io.Reader, _ platformstorage.PutOptions) (platformstorage.PutResult, error) {
	return platformstorage.PutResult{}, nil
}

func (errNotExistArtifactStore) Open(_ context.Context, _ string) (io.ReadCloser, error) {
	return nil, platformstorage.ErrNotFound
}

func (errNotExistArtifactStore) Delete(_ context.Context, _ string) error { return nil }

func (errNotExistArtifactStore) Stat(_ context.Context, _ string) (platformstorage.ObjectInfo, error) {
	return platformstorage.ObjectInfo{}, platformstorage.ErrNotFound
}

func newTestRouter(userID uuid.UUID, svc *Service, broker *Broker, perms security.PermissionChecker) *chi.Mux {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	res := httpx.NewResponder(log, nil)
	authMW := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := security.WithPrincipal(r.Context(), security.Principal{UserID: userID})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
	h := NewHandler(svc, broker, perms, res, authMW, 5*time.Second, log)
	r := chi.NewRouter()
	r.Use(middleware.AccessLogWithIP(log, nil))
	h.RegisterRoutes(r)
	return r
}

func TestStreamEventsThroughAccessLogAndBrokerClose(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	broker := NewBroker("", log)
	svc := NewService(nil, nil, broker, nil, time.Hour, log)
	userID := uuid.New()
	perms := &stubPermChecker{allow: false}

	srv := httptest.NewServer(newTestRouter(userID, svc, broker, perms))
	defer srv.Close()

	reqCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, srv.URL+"/tasks/events", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("GET /tasks/events: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("status = %d, want 200, body=%s", resp.StatusCode, string(body))
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("Content-Type = %q, want text/event-stream", ct)
	}

	reader := bufio.NewReader(resp.Body)
	firstLine, err := reader.ReadString('\n')
	if err != nil {
		t.Fatalf("read initial sse frame: %v", err)
	}
	if firstLine != ": connected\n" {
		t.Fatalf("first sse line = %q, want : connected\\n", firstLine)
	}

	if count := broker.SubscriberCount(); count != 1 {
		t.Fatalf("subscriber count after ready frame = %d, want 1", count)
	}

	taskID := uuid.New()
	broker.Publish(&Event{
		ID:        taskID,
		TaskType:  "test.sse",
		Status:    StatusRunning,
		Progress:  42,
		CreatedBy: &userID,
		UpdatedAt: time.Now().UTC(),
	})

	var gotEvent bool
	for range 10 {
		line, readErr := reader.ReadString('\n')
		if readErr != nil {
			t.Fatalf("read sse event line: %v", readErr)
		}
		if strings.Contains(line, taskID.String()) {
			gotEvent = true
			break
		}
	}
	if !gotEvent {
		t.Fatalf("did not receive task event for %s", taskID)
	}

	// Closing the broker must unblock StreamEvents promptly so shutdown does not hang.
	broker.Close()
	_, readErr := reader.ReadString('\n')
	if readErr == nil {
		// Consume trailing blank line if buffered, then expect EOF.
		_, readErr = reader.ReadString('\n')
	}
	if readErr != io.EOF {
		t.Fatalf("expected EOF after broker.Close(), got %v", readErr)
	}
}

func TestHandlerAuthErrorsAndArtifactResponses(t *testing.T) {
	ownerID := uuid.New()
	otherID := uuid.New()
	taskID := uuid.New()
	artKey := uuid.NewString()
	artName := "report.csv"
	artMime := "text/csv; charset=utf-8"
	artSize := int64(5)
	future := time.Now().UTC().Add(time.Hour)
	past := time.Now().UTC().Add(-time.Hour)

	t.Run("list scope=all forbidden without permission", func(t *testing.T) {
		svc := newTestService(&fakeTaskStore{}, nil)
		perms := &stubPermChecker{allow: false}
		r := newTestRouter(otherID, svc, nil, perms)

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/tasks?scope=all", nil))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403, body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("non-owner Get checks RBAC permission and rejects when denied", func(t *testing.T) {
		repo := &fakeTaskStore{task: asynctaskdb.AsyncTask{
			ID:        taskID,
			CreatedBy: &ownerID,
			Status:    StatusSucceeded,
			Params:    []byte("{}"),
		}}
		svc := newTestService(repo, nil)
		perms := &stubPermChecker{allow: false}
		r := newTestRouter(otherID, svc, nil, perms)

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/tasks/"+taskID.String(), nil))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403, body=%s", rec.Code, rec.Body.String())
		}
		if perms.calls.Load() != 1 {
			t.Fatalf("expected 1 HasPermission call for non-owner, got %d", perms.calls.Load())
		}
	})

	t.Run("owner Get skips RBAC permission lookup", func(t *testing.T) {
		repo := &fakeTaskStore{task: asynctaskdb.AsyncTask{
			ID:        taskID,
			CreatedBy: &ownerID,
			Status:    StatusSucceeded,
			Params:    []byte("{}"),
		}}
		svc := newTestService(repo, nil)
		perms := &stubPermChecker{allow: false}
		r := newTestRouter(ownerID, svc, nil, perms)

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/tasks/"+taskID.String(), nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200, body=%s", rec.Code, rec.Body.String())
		}
		if perms.calls.Load() != 0 {
			t.Fatalf("expected 0 HasPermission calls for owner, got %d", perms.calls.Load())
		}
	})

	t.Run("cancel terminal task returns 409", func(t *testing.T) {
		repo := &fakeTaskStore{task: asynctaskdb.AsyncTask{
			ID:        taskID,
			CreatedBy: &ownerID,
			Status:    StatusSucceeded,
			Params:    []byte("{}"),
		}}
		svc := newTestService(repo, nil)
		perms := &stubPermChecker{allow: false}
		r := newTestRouter(ownerID, svc, nil, perms)

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/tasks/"+taskID.String()+"/cancel", nil))
		if rec.Code != http.StatusConflict {
			t.Fatalf("status = %d, want 409, body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("download expired artifact returns 410", func(t *testing.T) {
		repo := &fakeTaskStore{task: asynctaskdb.AsyncTask{
			ID:                taskID,
			CreatedBy:         &ownerID,
			Status:            StatusSucceeded,
			ArtifactName:      &artName,
			ArtifactKey:       &artKey,
			ArtifactExpiresAt: &past,
		}}
		svc := newTestService(repo, errNotExistArtifactStore{})
		perms := &stubPermChecker{allow: false}
		r := newTestRouter(ownerID, svc, nil, perms)

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/tasks/"+taskID.String()+"/artifact", nil))
		if rec.Code != http.StatusGone {
			t.Fatalf("status = %d, want 410, body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("download missing artifact file returns 404", func(t *testing.T) {
		repo := &fakeTaskStore{task: asynctaskdb.AsyncTask{
			ID:                taskID,
			CreatedBy:         &ownerID,
			Status:            StatusSucceeded,
			ArtifactName:      &artName,
			ArtifactKey:       &artKey,
			ArtifactExpiresAt: &future,
		}}
		svc := newTestService(repo, errNotExistArtifactStore{})
		perms := &stubPermChecker{allow: false}
		r := newTestRouter(ownerID, svc, nil, perms)

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/tasks/"+taskID.String()+"/artifact", nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404, body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("non-owner download denied without download_all", func(t *testing.T) {
		repo := &fakeTaskStore{task: asynctaskdb.AsyncTask{
			ID:                taskID,
			CreatedBy:         &ownerID,
			Status:            StatusSucceeded,
			ArtifactName:      &artName,
			ArtifactKey:       &artKey,
			ArtifactExpiresAt: &future,
		}}
		svc := newTestService(repo, errNotExistArtifactStore{})
		perms := &stubPermChecker{allow: false}
		r := newTestRouter(otherID, svc, nil, perms)

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/tasks/"+taskID.String()+"/artifact", nil))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403, body=%s", rec.Code, rec.Body.String())
		}
		if perms.calls.Load() != 1 {
			t.Fatalf("expected 1 HasPermission call for non-owner, got %d", perms.calls.Load())
		}
	})

	t.Run("download valid artifact sets safe headers", func(t *testing.T) {
		repo := &fakeTaskStore{task: asynctaskdb.AsyncTask{
			ID:                taskID,
			CreatedBy:         &ownerID,
			Status:            StatusSucceeded,
			ArtifactName:      &artName,
			ArtifactKey:       &artKey,
			ArtifactMime:      &artMime,
			ArtifactSize:      &artSize,
			ArtifactExpiresAt: &future,
		}}
		store := &stubArtifactStore{data: map[string][]byte{artKey: []byte("a,b\n1")}}
		svc := newTestService(repo, store)
		perms := &stubPermChecker{allow: false}
		r := newTestRouter(ownerID, svc, nil, perms)

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/tasks/"+taskID.String()+"/artifact", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200, body=%s", rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Fatalf("X-Content-Type-Options = %q, want nosniff", got)
		}
		if got := rec.Header().Get("Content-Disposition"); !strings.Contains(got, "report.csv") {
			t.Fatalf("Content-Disposition = %q, want report.csv", got)
		}
		if rec.Body.String() != "a,b\n1" {
			t.Fatalf("body = %q, want a,b\\n1", rec.Body.String())
		}
	})
}

func TestTaskListSortValidationAndOrder(t *testing.T) {
	ownerID := uuid.New()
	repo := &fakeTaskStore{}
	svc := newTestService(repo, errNotExistArtifactStore{})
	perms := &stubPermChecker{allow: false}
	r := newTestRouter(ownerID, svc, nil, perms)

	for _, rejected := range []string{"title", "status", "latency_ms"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/tasks?sort_by="+rejected+"&sort_order=asc", nil))
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("sort_by=%s: status = %d, want 422, body=%s", rejected, rec.Code, rec.Body.String())
		}
	}

	badOrder := httptest.NewRecorder()
	r.ServeHTTP(badOrder, httptest.NewRequest(http.MethodGet, "/tasks?sort_by=created_at&sort_order=sideways", nil))
	if badOrder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid sort_order: status = %d, want 422, body=%s", badOrder.Code, badOrder.Body.String())
	}

	okRec := httptest.NewRecorder()
	r.ServeHTTP(okRec, httptest.NewRequest(http.MethodGet, "/tasks?sort_by=created_at&sort_order=asc", nil))
	if okRec.Code != http.StatusOK {
		t.Fatalf("valid sort: status = %d, want 200, body=%s", okRec.Code, okRec.Body.String())
	}

	cases := []struct {
		sortBy    string
		sortOrder string
		want      string
	}{
		{"", "", "created_at DESC, id DESC"},
		{"created_at", "asc", "created_at ASC, id ASC"},
		{"created_at", "desc", "created_at DESC, id DESC"},
		{"status", "asc", "created_at DESC, id DESC"},
	}
	for _, tc := range cases {
		if got := resolveTaskListOrder(tc.sortBy, tc.sortOrder); got != tc.want {
			t.Errorf("resolveTaskListOrder(%q, %q) = %q, want %q", tc.sortBy, tc.sortOrder, got, tc.want)
		}
	}
}
