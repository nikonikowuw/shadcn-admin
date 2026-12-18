package dashboard

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/modules/dashboard/internal/dashboarddb"
	"tianshu/server/internal/platform/database"
)

// Repo provides PostgreSQL aggregation queries for the dashboard overview.
type Repo struct {
	queries *dashboarddb.Queries
}

// NewRepo constructs a dashboard repository.
func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{queries: dashboarddb.New(pool)}
}

// GetUserStats returns total, active, and disabled user counts.
func (r *Repo) GetUserStats(ctx context.Context) (UserStats, error) {
	row, err := r.queries.GetUserStats(ctx)
	if err != nil {
		return UserStats{}, database.MapError(err)
	}
	return UserStats{
		Total:    row.Total,
		Active:   row.Active,
		Disabled: row.Disabled,
	}, nil
}

// CountActiveAPIKeys returns the count of non-revoked, unexpired keys owned by active users.
func (r *Repo) CountActiveAPIKeys(ctx context.Context, now time.Time) (int64, error) {
	count, err := r.queries.CountActiveAPIKeys(ctx, now)
	if err != nil {
		return 0, database.MapError(err)
	}
	return count, nil
}

// GetLoginStatsInRange returns login event counts within [start, end).
func (r *Repo) GetLoginStatsInRange(ctx context.Context, start, end time.Time) (LoginStats, error) {
	row, err := r.queries.GetLoginStatsInRange(ctx, dashboarddb.GetLoginStatsInRangeParams{
		StartAt: start,
		EndAt:   end,
	})
	if err != nil {
		return LoginStats{}, database.MapError(err)
	}
	return LoginStats{
		Total:   row.Total,
		Success: row.Success,
		Failed:  row.Failed,
	}, nil
}

// GetOperationTrend returns daily aggregated operation log counts within [start, end).
func (r *Repo) GetOperationTrend(ctx context.Context, tz string, start, end time.Time) ([]OperationTrendPoint, error) {
	rows, err := r.queries.GetOperationTrend(ctx, dashboarddb.GetOperationTrendParams{
		Tz:      tz,
		StartAt: start,
		EndAt:   end,
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	out := make([]OperationTrendPoint, 0, len(rows))
	for _, row := range rows {
		out = append(out, OperationTrendPoint{
			Date:    row.Day,
			Total:   row.Total,
			Success: row.Success,
			Failed:  row.Failed,
		})
	}
	return out, nil
}

// ListRecentLogins returns the most recent authentication log entries.
func (r *Repo) ListRecentLogins(ctx context.Context, limit int32) ([]RecentLoginDTO, error) {
	rows, err := r.queries.ListRecentLogins(ctx, limit)
	if err != nil {
		return nil, database.MapError(err)
	}
	out := make([]RecentLoginDTO, 0, len(rows))
	for _, row := range rows {
		out = append(out, RecentLoginDTO{
			ID:         row.ID,
			Email:      row.Email,
			Event:      row.Event,
			Status:     row.Status,
			ClientIP:   row.ClientIp,
			FailReason: row.FailReason,
			CreatedAt:  row.CreatedAt,
		})
	}
	return out, nil
}
