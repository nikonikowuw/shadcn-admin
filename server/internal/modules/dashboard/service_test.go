package dashboard

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/i18n"
	"tianshu/server/internal/platform/security"
)

type stubStore struct {
	userStats   UserStats
	activeKeys  int64
	loginStats  LoginStats
	trend       []OperationTrendPoint
	recent      []RecentLoginDTO
	userCalls   int
	keyCalls    int
	loginCalls  int
	trendCalls  int
	recentCalls int
	lastStart   time.Time
	lastEnd     time.Time
	lastTZ      string
}

func (s *stubStore) GetUserStats(_ context.Context) (UserStats, error) {
	s.userCalls++
	return s.userStats, nil
}

func (s *stubStore) CountActiveAPIKeys(_ context.Context, _ time.Time) (int64, error) {
	s.keyCalls++
	return s.activeKeys, nil
}

func (s *stubStore) GetLoginStatsInRange(_ context.Context, start, end time.Time) (LoginStats, error) {
	s.loginCalls++
	s.lastStart = start
	s.lastEnd = end
	return s.loginStats, nil
}

func (s *stubStore) GetOperationTrend(_ context.Context, tz string, start, end time.Time) ([]OperationTrendPoint, error) {
	s.trendCalls++
	s.lastTZ = tz
	s.lastStart = start
	s.lastEnd = end
	return s.trend, nil
}

func (s *stubStore) ListRecentLogins(_ context.Context, _ int32) ([]RecentLoginDTO, error) {
	s.recentCalls++
	return s.recent, nil
}

type stubPermChecker struct {
	allowed map[string]bool
}

func (c stubPermChecker) HasPermission(_ context.Context, _ uuid.UUID, code string) (bool, error) {
	return c.allowed[code], nil
}

func TestServiceGetOverviewFullScopeAndZeroFill(t *testing.T) {
	store := &stubStore{
		userStats:  UserStats{Total: 12, Active: 10, Disabled: 2},
		activeKeys: 5,
		loginStats: LoginStats{Total: 9, Success: 7, Failed: 2},
		trend: []OperationTrendPoint{
			{Date: "2026-04-08", Total: 4, Success: 3, Failed: 1},
			{Date: "2026-04-10", Total: 6, Success: 6, Failed: 0},
		},
		recent: []RecentLoginDTO{
			{ID: uuid.Must(uuid.NewV7()), Email: "admin@example.com", Event: "login", Status: "success"},
		},
	}

	svc := NewService(store)
	// 2026-04-10 18:30:00 UTC is already 2026-04-11 02:30:00 in Asia/Shanghai.
	svc.now = func() time.Time {
		return time.Date(2026, 4, 10, 18, 30, 0, 0, time.UTC)
	}

	resp, err := svc.GetOverview(context.Background(), 7, "Asia/Shanghai", Scope{
		CanReadUsers:     true,
		CanReadAuditLogs: true,
	})
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}

	if resp.Days != 7 || resp.TimeZone != "Asia/Shanghai" {
		t.Fatalf("unexpected header metadata: days=%d tz=%s", resp.Days, resp.TimeZone)
	}
	if resp.Users == nil || resp.Users.Total != 12 || resp.ActiveAPIKeys == nil || *resp.ActiveAPIKeys != 5 {
		t.Fatalf("unexpected user/key stats: users=%+v keys=%v", resp.Users, resp.ActiveAPIKeys)
	}
	if resp.TodayLogins == nil || resp.TodayLogins.Success != 7 || resp.TodayLogins.Failed != 2 {
		t.Fatalf("unexpected today logins: %+v", resp.TodayLogins)
	}
	if len(resp.OperationTrend) != 7 {
		t.Fatalf("expected 7 trend points, got %d", len(resp.OperationTrend))
	}
	if resp.OperationTrend[0].Date != "2026-04-05" || resp.OperationTrend[6].Date != "2026-04-11" {
		t.Fatalf("unexpected trend bounds: first=%s last=%s", resp.OperationTrend[0].Date, resp.OperationTrend[6].Date)
	}
	if resp.OperationTrend[3].Total != 4 || resp.OperationTrend[5].Total != 6 || resp.OperationTrend[6].Total != 0 {
		t.Fatalf("unexpected zero-filled trend values: %+v", resp.OperationTrend)
	}
	wantStart := time.Date(2026, 4, 4, 16, 0, 0, 0, time.UTC)
	wantEnd := time.Date(2026, 4, 11, 16, 0, 0, 0, time.UTC)
	if !store.lastStart.Equal(wantStart) || !store.lastEnd.Equal(wantEnd) {
		t.Fatalf("expected UTC window [%s, %s), got [%s, %s)", wantStart, wantEnd, store.lastStart, store.lastEnd)
	}
}

func TestServiceGetOverviewPermissionScoping(t *testing.T) {
	t.Run("users only skips audit queries", func(t *testing.T) {
		store := &stubStore{userStats: UserStats{Total: 3, Active: 3}, activeKeys: 1}
		svc := NewService(store)

		resp, err := svc.GetOverview(context.Background(), 0, "", Scope{CanReadUsers: true})
		if err != nil {
			t.Fatalf("GetOverview: %v", err)
		}
		if resp.Users == nil || resp.ActiveAPIKeys == nil {
			t.Fatalf("expected users and active_api_keys to be populated: %+v", resp)
		}
		if resp.TodayLogins != nil || resp.OperationTrend != nil || resp.RecentLogins != nil {
			t.Fatalf("expected audit fields omitted: %+v", resp)
		}
		if store.loginCalls != 0 || store.trendCalls != 0 || store.recentCalls != 0 {
			t.Fatalf("unexpected audit store calls: login=%d trend=%d recent=%d", store.loginCalls, store.trendCalls, store.recentCalls)
		}
	})

	t.Run("audit only skips user queries", func(t *testing.T) {
		store := &stubStore{loginStats: LoginStats{Total: 2, Success: 1, Failed: 1}}
		svc := NewService(store)

		resp, err := svc.GetOverview(context.Background(), 14, "UTC", Scope{CanReadAuditLogs: true})
		if err != nil {
			t.Fatalf("GetOverview: %v", err)
		}
		if resp.Users != nil || resp.ActiveAPIKeys != nil {
			t.Fatalf("expected user fields omitted: %+v", resp)
		}
		if resp.TodayLogins == nil || len(resp.OperationTrend) != 14 {
			t.Fatalf("expected audit fields populated: %+v", resp)
		}
		if store.userCalls != 0 || store.keyCalls != 0 {
			t.Fatalf("unexpected user store calls: user=%d key=%d", store.userCalls, store.keyCalls)
		}
	})
}

func TestServiceGetOverviewValidation(t *testing.T) {
	svc := NewService(&stubStore{})

	if _, err := svc.GetOverview(context.Background(), 10, "UTC", Scope{CanReadUsers: true}); err == nil {
		t.Fatal("expected error for unsupported days=10")
	} else if appErr, ok := apperr.As(err); !ok || appErr.Code != apperr.CodeValidationFailed {
		t.Fatalf("expected validation error, got %v", err)
	}

	if _, err := svc.GetOverview(context.Background(), 7, "Invalid/Zone", Scope{CanReadUsers: true}); err == nil {
		t.Fatal("expected error for invalid timezone")
	} else if appErr, ok := apperr.As(err); !ok || appErr.Code != apperr.CodeValidationFailed {
		t.Fatalf("expected validation error, got %v", err)
	}
}

func TestHandlerOverviewHTTPContract(t *testing.T) {
	cat, err := i18n.NewDefaultCatalog()
	if err != nil {
		t.Fatalf("NewDefaultCatalog: %v", err)
	}
	res := httpx.NewResponder(nil, cat)
	store := &stubStore{
		userStats:  UserStats{Total: 4, Active: 4},
		activeKeys: 2,
		loginStats: LoginStats{Total: 3, Success: 2, Failed: 1},
	}
	svc := NewService(store)
	userID := uuid.Must(uuid.NewV7())

	authMW := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := security.WithPrincipal(r.Context(), security.Principal{UserID: userID, Role: "user"})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
	permAnyMW := func(codes ...string) func(http.Handler) http.Handler {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("X-Test-Deny") == "1" {
					res.WriteError(w, r, apperr.Forbidden(apperr.CodeForbidden, "forbidden"))
					return
				}
				_ = codes
				next.ServeHTTP(w, r)
			})
		}
	}

	handler := NewHandler(svc, stubPermChecker{allowed: map[string]bool{
		"user:read":      true,
		"audit_log:read": true,
	}}, res, authMW, permAnyMW)

	r := chi.NewRouter()
	handler.RegisterRoutes(r)

	req := httptest.NewRequest(http.MethodGet, "/dashboard/overview?days=30&tz=UTC", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp OverviewResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Days != 30 || len(resp.OperationTrend) != 30 || resp.Users == nil || resp.Users.Total != 4 {
		t.Fatalf("unexpected overview payload: %+v", resp)
	}

	denyReq := httptest.NewRequest(http.MethodGet, "/dashboard/overview", nil)
	denyReq.Header.Set("X-Test-Deny", "1")
	denyRec := httptest.NewRecorder()
	r.ServeHTTP(denyRec, denyReq)
	if denyRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when denied, got %d", denyRec.Code)
	}
}
