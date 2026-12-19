package asynctask

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/middleware"
	"tianshu/server/internal/platform/security"
)

type stubPermChecker struct {
	allow bool
}

func (s stubPermChecker) HasPermission(_ context.Context, _ uuid.UUID, _ string) (bool, error) {
	return s.allow, nil
}

func TestStreamEventsThroughAccessLogAndBrokerClose(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	res := httpx.NewResponder(log, nil)
	broker := NewBroker("", log)
	svc := NewService(nil, nil, broker, nil, time.Hour, log)
	userID := uuid.New()

	authMW := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := security.WithPrincipal(r.Context(), security.Principal{UserID: userID})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}

	h := NewHandler(svc, broker, stubPermChecker{allow: false}, res, authMW, 5*time.Second, log)

	r := chi.NewRouter()
	r.Use(middleware.AccessLogWithIP(log, nil))
	h.RegisterRoutes(r)

	srv := httptest.NewServer(r)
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

	taskID := uuid.New()
	broker.Publish(&Event{
		ID:        taskID,
		TaskType:  "test.sse",
		Status:    StatusRunning,
		Progress:  42,
		CreatedBy: userID,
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
