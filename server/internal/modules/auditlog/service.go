package auditlog

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"tianshu/server/internal/platform/apperr"
)

// Store defines the query contract required by the auditlog service.
type Store interface {
	ListOperationLogs(ctx context.Context, f *OperationLogFilter) ([]OperationLogDTO, int64, error)
	GetOperationLogByID(ctx context.Context, id uuid.UUID) (OperationLogDTO, error)
	ListLoginLogs(ctx context.Context, f *LoginLogFilter) ([]LoginLogDTO, int64, error)
	GetLoginLogByID(ctx context.Context, id uuid.UUID) (LoginLogDTO, error)
}

// Service implements query operations for audit logs.
type Service struct {
	repo Store
}

// NewService constructs an auditlog service.
func NewService(repo Store) *Service {
	return &Service{repo: repo}
}

const maxAuditPage = 10000

type timeRange struct {
	start *time.Time
	end   *time.Time
}

// parseTimeRange parses optional RFC3339/RFC3339Nano bounds into UTC pointers
// and enforces start_at < end_at when both bounds are supplied.
func parseTimeRange(startRaw, endRaw string) (timeRange, error) {
	var tr timeRange
	if trimmed := strings.TrimSpace(startRaw); trimmed != "" {
		t, err := time.Parse(time.RFC3339Nano, trimmed)
		if err != nil {
			return timeRange{}, apperr.ValidationFailed([]apperr.FieldDetail{{Field: "start_at", Tag: "datetime"}})
		}
		utc := t.UTC()
		tr.start = &utc
	}
	if trimmed := strings.TrimSpace(endRaw); trimmed != "" {
		t, err := time.Parse(time.RFC3339Nano, trimmed)
		if err != nil {
			return timeRange{}, apperr.ValidationFailed([]apperr.FieldDetail{{Field: "end_at", Tag: "datetime"}})
		}
		utc := t.UTC()
		tr.end = &utc
	}
	return normalizeTimeRange(tr.start, tr.end)
}

func normalizeTimeRange(startAt, endAt *time.Time) (timeRange, error) {
	var tr timeRange
	if startAt != nil {
		utc := startAt.UTC()
		tr.start = &utc
	}
	if endAt != nil {
		utc := endAt.UTC()
		tr.end = &utc
	}
	if tr.start != nil && tr.end != nil && !tr.start.Before(*tr.end) {
		return timeRange{}, apperr.ValidationFailed([]apperr.FieldDetail{{Field: "end_at", Tag: "gtfield", Param: "start_at"}})
	}
	return tr, nil
}

// ListOperationLogs returns a paginated slice of operation logs.
func (s *Service) ListOperationLogs(ctx context.Context, f *OperationLogFilter) (OperationLogListResponse, error) {
	if f.Page < 1 {
		f.Page = 1
	} else if f.Page > maxAuditPage {
		f.Page = maxAuditPage
	}
	if f.Limit < 1 || f.Limit > 100 {
		f.Limit = 20
	}
	f.Search = strings.TrimSpace(f.Search)
	f.Module = strings.TrimSpace(f.Module)
	f.Method = strings.ToUpper(strings.TrimSpace(f.Method))
	f.Status = strings.ToLower(strings.TrimSpace(f.Status))
	f.SortBy = strings.ToLower(strings.TrimSpace(f.SortBy))
	f.SortOrder = strings.ToLower(strings.TrimSpace(f.SortOrder))
	tr, err := normalizeTimeRange(f.StartAt, f.EndAt)
	if err != nil {
		return OperationLogListResponse{}, err
	}
	f.StartAt = tr.start
	f.EndAt = tr.end

	items, total, err := s.repo.ListOperationLogs(ctx, f)
	if err != nil {
		return OperationLogListResponse{}, err
	}
	return OperationLogListResponse{
		Items: items,
		Pagination: PaginationMeta{
			Total:    total,
			Page:     f.Page,
			PageSize: f.Limit,
		},
	}, nil
}

// GetOperationLog fetches a single operation log by ID.
func (s *Service) GetOperationLog(ctx context.Context, id uuid.UUID) (OperationLogDTO, error) {
	item, err := s.repo.GetOperationLogByID(ctx, id)
	if err != nil {
		if apperr.HasCode(err, apperr.CodeNotFound) {
			return OperationLogDTO{}, errOperationLogNotFound()
		}
		return OperationLogDTO{}, err
	}
	return item, nil
}

// ListLoginLogs returns a paginated slice of login logs.
func (s *Service) ListLoginLogs(ctx context.Context, f *LoginLogFilter) (LoginLogListResponse, error) {
	if f.Page < 1 {
		f.Page = 1
	} else if f.Page > maxAuditPage {
		f.Page = maxAuditPage
	}
	if f.Limit < 1 || f.Limit > 100 {
		f.Limit = 20
	}
	f.Search = strings.TrimSpace(f.Search)
	f.Event = strings.ToLower(strings.TrimSpace(f.Event))
	f.Status = strings.ToLower(strings.TrimSpace(f.Status))
	f.SortBy = strings.ToLower(strings.TrimSpace(f.SortBy))
	f.SortOrder = strings.ToLower(strings.TrimSpace(f.SortOrder))
	tr, err := normalizeTimeRange(f.StartAt, f.EndAt)
	if err != nil {
		return LoginLogListResponse{}, err
	}
	f.StartAt = tr.start
	f.EndAt = tr.end

	items, total, err := s.repo.ListLoginLogs(ctx, f)
	if err != nil {
		return LoginLogListResponse{}, err
	}
	return LoginLogListResponse{
		Items: items,
		Pagination: PaginationMeta{
			Total:    total,
			Page:     f.Page,
			PageSize: f.Limit,
		},
	}, nil
}

// GetLoginLog fetches a single login log by ID.
func (s *Service) GetLoginLog(ctx context.Context, id uuid.UUID) (LoginLogDTO, error) {
	item, err := s.repo.GetLoginLogByID(ctx, id)
	if err != nil {
		if apperr.HasCode(err, apperr.CodeNotFound) {
			return LoginLogDTO{}, errLoginLogNotFound()
		}
		return LoginLogDTO{}, err
	}
	return item, nil
}
