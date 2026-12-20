package auditlog

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/modules/auditlog/internal/auditlogdb"
	"tianshu/server/internal/platform/database"
)

// Repo provides PostgreSQL persistence for operation and login audit logs.
type Repo struct {
	pool    *pgxpool.Pool
	queries *auditlogdb.Queries
}

// NewRepo constructs an auditlog repository.
func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{
		pool:    pool,
		queries: auditlogdb.New(pool),
	}
}

// InsertOperationLog persists a single operation log entry.
func (r *Repo) InsertOperationLog(ctx context.Context, arg *auditlogdb.InsertOperationLogParams) error {
	if err := r.queries.InsertOperationLog(ctx, *arg); err != nil {
		return database.MapError(err)
	}
	return nil
}

// GetOperationLogByID fetches a single operation log by ID.
func (r *Repo) GetOperationLogByID(ctx context.Context, id uuid.UUID) (OperationLogDTO, error) {
	row, err := r.queries.GetOperationLogByID(ctx, id)
	if err != nil {
		return OperationLogDTO{}, database.MapError(err)
	}
	return OperationLogDTO{
		ID:           row.ID,
		RequestID:    row.RequestID,
		UserID:       row.UserID,
		UserRole:     row.UserRole,
		ActorEmail:   row.ActorEmail,
		Module:       row.Module,
		Action:       row.Action,
		Method:       row.Method,
		Path:         row.Path,
		Query:        row.Query,
		StatusCode:   row.StatusCode,
		LatencyMs:    row.LatencyMs,
		ClientIP:     row.ClientIp,
		UserAgent:    row.UserAgent,
		RequestBody:  row.RequestBody,
		ErrorMessage: row.ErrorMessage,
		CreatedAt:    row.CreatedAt,
	}, nil
}

// resolveOperationLogOrder maps API sort_by/sort_order values onto static SQL
// fragments matching idx_operation_logs_created_id and idx_operation_logs_latency_created_id
// in both forward (DESC) and backward (ASC) B-Tree scan directions.
func resolveOperationLogOrder(sortBy, sortOrder string) string {
	isAsc := strings.EqualFold(strings.TrimSpace(sortOrder), "asc")
	switch strings.ToLower(strings.TrimSpace(sortBy)) {
	case "latency_ms":
		if isAsc {
			return "latency_ms ASC, created_at ASC, id ASC"
		}
		return "latency_ms DESC, created_at DESC, id DESC"
	default:
		if isAsc {
			return "created_at ASC, id ASC"
		}
		return "created_at DESC, id DESC"
	}
}

// resolveLoginLogOrder maps API sort_by/sort_order values onto static SQL
// fragments matching idx_login_logs_created_id in both scan directions.
func resolveLoginLogOrder(sortBy, sortOrder string) string {
	switch strings.ToLower(strings.TrimSpace(sortBy)) {
	case "", "created_at":
		if strings.EqualFold(strings.TrimSpace(sortOrder), "asc") {
			return "created_at ASC, id ASC"
		}
		return "created_at DESC, id DESC"
	default:
		return "created_at DESC, id DESC"
	}
}

// ListOperationLogs returns paginated operation logs matching optional filters.
func (r *Repo) ListOperationLogs(ctx context.Context, f *OperationLogFilter) ([]OperationLogDTO, int64, error) {
	wb := buildOperationLogWhere(f)
	whereSQL := wb.SQL()
	args := wb.Args()
	countSQL := fmt.Sprintf("SELECT COUNT(*) FROM operation_logs %s", whereSQL)

	var total int64
	if err := r.pool.QueryRow(ctx, countSQL, args).Scan(&total); err != nil {
		return nil, 0, database.MapError(err)
	}

	args["limit"] = f.Limit
	args["offset"] = (f.Page - 1) * f.Limit
	orderBy := resolveOperationLogOrder(f.SortBy, f.SortOrder)
	listSQL := fmt.Sprintf(`
		SELECT
			id, request_id, user_id, user_role, actor_email, module, action, method, path,
			query, status_code, latency_ms, client_ip, user_agent, request_body,
			error_message, created_at
		FROM operation_logs
		%s
		ORDER BY %s
		LIMIT @limit OFFSET @offset
	`, whereSQL, orderBy)

	rows, err := r.pool.Query(ctx, listSQL, args)
	if err != nil {
		return nil, 0, database.MapError(err)
	}
	defer rows.Close()

	items := make([]OperationLogDTO, 0)
	for rows.Next() {
		var item OperationLogDTO
		if err := rows.Scan(
			&item.ID, &item.RequestID, &item.UserID, &item.UserRole, &item.ActorEmail,
			&item.Module, &item.Action, &item.Method, &item.Path,
			&item.Query, &item.StatusCode, &item.LatencyMs, &item.ClientIP,
			&item.UserAgent, &item.RequestBody, &item.ErrorMessage, &item.CreatedAt,
		); err != nil {
			return nil, 0, database.MapError(err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, database.MapError(err)
	}

	return items, total, nil
}

// CountOperationLogs counts operation logs matching optional filters for export progress tracking.
func (r *Repo) CountOperationLogs(ctx context.Context, f *OperationLogFilter) (int64, error) {
	wb := buildOperationLogWhere(f)
	countSQL := fmt.Sprintf("SELECT COUNT(*) FROM operation_logs %s", wb.SQL())
	var total int64
	if err := r.pool.QueryRow(ctx, countSQL, wb.Args()).Scan(&total); err != nil {
		return 0, database.MapError(err)
	}
	return total, nil
}

// ListOperationLogsBatch fetches one keyset-paginated batch ordered by (created_at DESC, id DESC).
func (r *Repo) ListOperationLogsBatch(ctx context.Context, f *OperationLogFilter, cursorCreatedAt *time.Time, cursorID *uuid.UUID, limit int) ([]OperationLogDTO, error) {
	wb := buildOperationLogWhere(f)
	if cursorCreatedAt != nil && cursorID != nil {
		wb.And("(created_at, id) < (@cursor_created_at, @cursor_id)", "cursor_created_at", *cursorCreatedAt).
			SetArg("cursor_id", *cursorID)
	}
	wb.SetArg("limit", limit)
	args := wb.Args()

	listSQL := fmt.Sprintf(`
		SELECT
			id, request_id, user_id, user_role, actor_email, module, action, method, path,
			query, status_code, latency_ms, client_ip, user_agent, request_body,
			error_message, created_at
		FROM operation_logs
		%s
		ORDER BY created_at DESC, id DESC
		LIMIT @limit
	`, wb.SQL())

	rows, err := r.pool.Query(ctx, listSQL, args)
	if err != nil {
		return nil, database.MapError(err)
	}
	defer rows.Close()

	items := make([]OperationLogDTO, 0, limit)
	for rows.Next() {
		var item OperationLogDTO
		if err := rows.Scan(
			&item.ID, &item.RequestID, &item.UserID, &item.UserRole, &item.ActorEmail,
			&item.Module, &item.Action, &item.Method, &item.Path,
			&item.Query, &item.StatusCode, &item.LatencyMs, &item.ClientIP,
			&item.UserAgent, &item.RequestBody, &item.ErrorMessage, &item.CreatedAt,
		); err != nil {
			return nil, database.MapError(err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, database.MapError(err)
	}
	return items, nil
}

func buildOperationLogWhere(f *OperationLogFilter) *database.WhereBuilder {
	wb := database.NewWhereBuilder()
	if f == nil {
		return wb
	}
	if f.Search != "" {
		wb.And(`(path ILIKE @search ESCAPE '\' OR request_id ILIKE @search ESCAPE '\' OR client_ip ILIKE @search ESCAPE '\' OR error_message ILIKE @search ESCAPE '\')`, "search", "%"+database.EscapeLikePattern(f.Search)+"%")
	}
	if f.Module != "" {
		wb.And("module = @module", "module", f.Module)
	}
	if f.Method != "" {
		wb.And("method = @method", "method", f.Method)
	}
	switch f.Status {
	case "success":
		wb.And("status_code < @err_code", "err_code", 400)
	case "failed":
		wb.And("status_code >= @err_code", "err_code", 400)
	}
	applyTimeRange(wb, f.StartAt, f.EndAt)
	return wb
}

func applyTimeRange(wb *database.WhereBuilder, startAt, endAt *time.Time) {
	// Left-closed, right-open [start_at, end_at) avoids microsecond gaps or double counting across adjacent windows.
	if startAt != nil {
		wb.And("created_at >= @start_at", "start_at", startAt.UTC())
	}
	if endAt != nil {
		wb.And("created_at < @end_at", "end_at", endAt.UTC())
	}
}

// InsertLoginLog persists a single login log entry.
func (r *Repo) InsertLoginLog(ctx context.Context, arg *auditlogdb.InsertLoginLogParams) error {
	if err := r.queries.InsertLoginLog(ctx, *arg); err != nil {
		return database.MapError(err)
	}
	return nil
}

// GetLoginLogByID fetches a single login log by ID.
func (r *Repo) GetLoginLogByID(ctx context.Context, id uuid.UUID) (LoginLogDTO, error) {
	row, err := r.queries.GetLoginLogByID(ctx, id)
	if err != nil {
		return LoginLogDTO{}, database.MapError(err)
	}
	return LoginLogDTO{
		ID:         row.ID,
		RequestID:  row.RequestID,
		UserID:     row.UserID,
		Email:      row.Email,
		Event:      row.Event,
		Status:     row.Status,
		ClientIP:   row.ClientIp,
		UserAgent:  row.UserAgent,
		FailReason: row.FailReason,
		CreatedAt:  row.CreatedAt,
	}, nil
}

// ListLoginLogs returns paginated login logs matching optional filters.
func (r *Repo) ListLoginLogs(ctx context.Context, f *LoginLogFilter) ([]LoginLogDTO, int64, error) {
	wb := database.NewWhereBuilder()
	if f.Search != "" {
		wb.And(`(email ILIKE @search ESCAPE '\' OR client_ip ILIKE @search ESCAPE '\' OR request_id ILIKE @search ESCAPE '\' OR fail_reason ILIKE @search ESCAPE '\')`, "search", "%"+database.EscapeLikePattern(f.Search)+"%")
	}
	if f.Event != "" {
		wb.And("event = @event", "event", f.Event)
	}
	if f.Status != "" {
		wb.And("status = @status", "status", f.Status)
	}
	applyTimeRange(wb, f.StartAt, f.EndAt)

	whereSQL := wb.SQL()
	args := wb.Args()
	countSQL := fmt.Sprintf("SELECT COUNT(*) FROM login_logs %s", whereSQL)

	var total int64
	if err := r.pool.QueryRow(ctx, countSQL, args).Scan(&total); err != nil {
		return nil, 0, database.MapError(err)
	}

	args["limit"] = f.Limit
	args["offset"] = (f.Page - 1) * f.Limit
	orderBy := resolveLoginLogOrder(f.SortBy, f.SortOrder)
	listSQL := fmt.Sprintf(`
		SELECT
			id, request_id, user_id, email, event, status,
			client_ip, user_agent, fail_reason, created_at
		FROM login_logs
		%s
		ORDER BY %s
		LIMIT @limit OFFSET @offset
	`, whereSQL, orderBy)

	rows, err := r.pool.Query(ctx, listSQL, args)
	if err != nil {
		return nil, 0, database.MapError(err)
	}
	defer rows.Close()

	items := make([]LoginLogDTO, 0)
	for rows.Next() {
		var item LoginLogDTO
		if err := rows.Scan(
			&item.ID, &item.RequestID, &item.UserID, &item.Email,
			&item.Event, &item.Status, &item.ClientIP, &item.UserAgent,
			&item.FailReason, &item.CreatedAt,
		); err != nil {
			return nil, 0, database.MapError(err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, database.MapError(err)
	}

	return items, total, nil
}

// PurgeBefore deletes operation and login audit logs created strictly before cutoff.
// Rows are removed in bounded batches so retention never runs as one long transaction.
func (r *Repo) PurgeBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	opCount, err := database.DeleteInBatches(ctx, database.DefaultDeleteBatchSize, func(ctx context.Context, size int32) (int64, error) {
		return r.queries.DeleteOperationLogsBefore(ctx, auditlogdb.DeleteOperationLogsBeforeParams{Cutoff: cutoff, BatchSize: size})
	})
	if err != nil {
		return opCount, database.MapError(err)
	}
	loginCount, err := database.DeleteInBatches(ctx, database.DefaultDeleteBatchSize, func(ctx context.Context, size int32) (int64, error) {
		return r.queries.DeleteLoginLogsBefore(ctx, auditlogdb.DeleteLoginLogsBeforeParams{Cutoff: cutoff, BatchSize: size})
	})
	if err != nil {
		return opCount + loginCount, database.MapError(err)
	}
	return opCount + loginCount, nil
}
