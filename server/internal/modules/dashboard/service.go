package dashboard

import (
	"context"
	"strings"
	"time"

	"tianshu/server/internal/platform/apperr"
)

const (
	defaultTrendDays   = 7
	recentLoginLimit   = 8
	dateLayoutISO      = "2006-01-02"
	defaultTimeZoneStr = "UTC"
)

// Store defines the narrow aggregation contract required by Service.
type Store interface {
	GetUserStats(ctx context.Context) (UserStats, error)
	CountActiveAPIKeys(ctx context.Context, now time.Time) (int64, error)
	GetLoginStatsInRange(ctx context.Context, start, end time.Time) (LoginStats, error)
	GetOperationTrend(ctx context.Context, tz string, start, end time.Time) ([]OperationTrendPoint, error)
	ListRecentLogins(ctx context.Context, limit int32) ([]RecentLoginDTO, error)
}

// Service computes permission-scoped system overview snapshots.
type Service struct {
	repo Store
	now  func() time.Time
}

// NewService constructs a dashboard Service.
func NewService(repo Store) *Service {
	return &Service{
		repo: repo,
		now:  func() time.Time { return time.Now().UTC() },
	}
}

// GetOverview aggregates real-time system metrics permitted by scope, aligned to tz.
func (s *Service) GetOverview(ctx context.Context, days int, tz string, scope Scope) (OverviewResponse, error) {
	if days == 0 {
		days = defaultTrendDays
	}
	if days != 7 && days != 14 && days != 30 {
		return OverviewResponse{}, apperr.ValidationFailed([]apperr.FieldDetail{{Field: "days", Tag: "oneof", Param: "7 14 30"}})
	}

	tz = strings.TrimSpace(tz)
	if tz == "" {
		tz = defaultTimeZoneStr
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return OverviewResponse{}, apperr.ValidationFailed([]apperr.FieldDetail{{Field: "tz", Tag: "timezone"}})
	}

	now := s.now().UTC()
	localNow := now.In(loc)
	y, m, d := localNow.Date()
	// Use calendar date constructors so boundaries align to local midnight across DST transitions.
	todayStart := time.Date(y, m, d, 0, 0, 0, 0, loc)
	todayEnd := time.Date(y, m, d+1, 0, 0, 0, 0, loc)
	trendStart := time.Date(y, m, d-(days-1), 0, 0, 0, 0, loc)

	resp := OverviewResponse{
		Days:        days,
		TimeZone:    loc.String(),
		GeneratedAt: now,
	}

	if scope.CanReadUsers {
		users, err := s.repo.GetUserStats(ctx)
		if err != nil {
			return OverviewResponse{}, err
		}
		activeKeys, err := s.repo.CountActiveAPIKeys(ctx, now)
		if err != nil {
			return OverviewResponse{}, err
		}
		resp.Users = &users
		resp.ActiveAPIKeys = &activeKeys
	}

	if scope.CanReadAuditLogs {
		todayLogins, err := s.repo.GetLoginStatsInRange(ctx, todayStart.UTC(), todayEnd.UTC())
		if err != nil {
			return OverviewResponse{}, err
		}
		rawTrend, err := s.repo.GetOperationTrend(ctx, loc.String(), trendStart.UTC(), todayEnd.UTC())
		if err != nil {
			return OverviewResponse{}, err
		}
		recentLogins, err := s.repo.ListRecentLogins(ctx, recentLoginLimit)
		if err != nil {
			return OverviewResponse{}, err
		}
		resp.TodayLogins = &todayLogins
		resp.OperationTrend = fillOperationTrend(y, m, d, days, loc, rawTrend)
		resp.RecentLogins = recentLogins
	}

	return resp, nil
}

// fillOperationTrend guarantees a continuous daily series so charts never skip zero-activity days.
func fillOperationTrend(y int, m time.Month, d, days int, loc *time.Location, raw []OperationTrendPoint) []OperationTrendPoint {
	byDate := make(map[string]OperationTrendPoint, len(raw))
	for _, pt := range raw {
		byDate[pt.Date] = pt
	}

	series := make([]OperationTrendPoint, 0, days)
	for offset := days - 1; offset >= 0; offset-- {
		dateKey := time.Date(y, m, d-offset, 0, 0, 0, 0, loc).Format(dateLayoutISO)
		if pt, ok := byDate[dateKey]; ok {
			series = append(series, pt)
			continue
		}
		series = append(series, OperationTrendPoint{Date: dateKey})
	}
	return series
}
