package asynctask

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/modules/asynctask/internal/asynctaskdb"
	"tianshu/server/internal/platform/database"
)

// Repo manages PostgreSQL persistence and NOTIFY emission for async_tasks.
type Repo struct {
	pool    *pgxpool.Pool
	queries *asynctaskdb.Queries
}

// NewRepo constructs an asynctask repository backed by pool.
func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{
		pool:    pool,
		queries: asynctaskdb.New(pool),
	}
}

// Pool returns the underlying connection pool for transactional enqueue coordination.
func (r *Repo) Pool() *pgxpool.Pool {
	return r.pool
}

// InsertTaskTx inserts a pending task row inside tx.
func (r *Repo) InsertTaskTx(ctx context.Context, tx pgx.Tx, arg *asynctaskdb.InsertTaskParams) (asynctaskdb.AsyncTask, error) {
	row, err := r.queries.WithTx(tx).InsertTask(ctx, *arg)
	if err != nil {
		return asynctaskdb.AsyncTask{}, database.MapError(err)
	}
	return row, nil
}

// SetTaskRiverJobIDTx links an async_tasks row to its River job inside tx.
func (r *Repo) SetTaskRiverJobIDTx(ctx context.Context, tx pgx.Tx, taskID uuid.UUID, riverJobID int64) error {
	if err := r.queries.WithTx(tx).SetTaskRiverJobID(ctx, asynctaskdb.SetTaskRiverJobIDParams{
		ID:         taskID,
		RiverJobID: &riverJobID,
	}); err != nil {
		return database.MapError(err)
	}
	return nil
}

// GetTaskByID fetches a single task record.
func (r *Repo) GetTaskByID(ctx context.Context, id uuid.UUID) (asynctaskdb.AsyncTask, error) {
	row, err := r.queries.GetTaskByID(ctx, id)
	if err != nil {
		return asynctaskdb.AsyncTask{}, database.MapError(err)
	}
	return row, nil
}

// MarkTaskRunning transitions a pending/running task into running state for attempt.
func (r *Repo) MarkTaskRunning(ctx context.Context, id uuid.UUID, jobID int64, attempt int32) (asynctaskdb.AsyncTask, error) {
	row, err := r.queries.MarkTaskRunning(ctx, asynctaskdb.MarkTaskRunningParams{
		ID:      id,
		JobID:   jobID,
		Attempt: attempt,
	})
	if err != nil {
		return asynctaskdb.AsyncTask{}, database.MapError(err)
	}
	return row, nil
}

// UpdateTaskProgress updates progress percentage and stage text for a running task.
func (r *Repo) UpdateTaskProgress(ctx context.Context, id uuid.UUID, jobID int64, progress int16, stage string) (asynctaskdb.AsyncTask, error) {
	row, err := r.queries.UpdateTaskProgress(ctx, asynctaskdb.UpdateTaskProgressParams{
		ID:       id,
		JobID:    jobID,
		Progress: progress,
		Stage:    stage,
	})
	if err != nil {
		return asynctaskdb.AsyncTask{}, database.MapError(err)
	}
	return row, nil
}

// MarkTaskSucceeded marks a task as succeeded with optional result JSON and artifact metadata.
func (r *Repo) MarkTaskSucceeded(ctx context.Context, arg *asynctaskdb.MarkTaskSucceededParams) (asynctaskdb.AsyncTask, error) {
	row, err := r.queries.MarkTaskSucceeded(ctx, *arg)
	if err != nil {
		return asynctaskdb.AsyncTask{}, database.MapError(err)
	}
	return row, nil
}

// MarkTaskRetryPending moves a failed non-final attempt back to pending with its latest error code.
func (r *Repo) MarkTaskRetryPending(ctx context.Context, id uuid.UUID, jobID int64, errorCode string, attempt int32) (asynctaskdb.AsyncTask, error) {
	row, err := r.queries.MarkTaskRetryPending(ctx, asynctaskdb.MarkTaskRetryPendingParams{
		ID:        id,
		JobID:     jobID,
		ErrorCode: &errorCode,
		Attempt:   attempt,
	})
	if err != nil {
		return asynctaskdb.AsyncTask{}, database.MapError(err)
	}
	return row, nil
}

// MarkTaskFailed marks a task permanently failed.
func (r *Repo) MarkTaskFailed(ctx context.Context, id uuid.UUID, jobID int64, errorCode string, attempt int32) (asynctaskdb.AsyncTask, error) {
	row, err := r.queries.MarkTaskFailed(ctx, asynctaskdb.MarkTaskFailedParams{
		ID:        id,
		JobID:     jobID,
		ErrorCode: &errorCode,
		Attempt:   attempt,
	})
	if err != nil {
		return asynctaskdb.AsyncTask{}, database.MapError(err)
	}
	return row, nil
}

// ReserveTaskArtifact records an artifact key before the worker begins its object-store write.
func (r *Repo) ReserveTaskArtifact(ctx context.Context, id uuid.UUID, jobID int64, key string) error {
	rows, err := r.queries.ReserveTaskArtifact(ctx, asynctaskdb.ReserveTaskArtifactParams{
		ID:          id,
		JobID:       jobID,
		ArtifactKey: &key,
	})
	if err != nil {
		return database.MapError(err)
	}
	if rows != 1 {
		return pgx.ErrNoRows
	}
	return nil
}

// MarkTaskCancelled marks a task cancelled.
func (r *Repo) MarkTaskCancelled(ctx context.Context, id uuid.UUID, jobID int64, errorCode string) (asynctaskdb.AsyncTask, error) {
	row, err := r.queries.MarkTaskCancelled(ctx, asynctaskdb.MarkTaskCancelledParams{
		ID:        id,
		JobID:     jobID,
		ErrorCode: &errorCode,
	})
	if err != nil {
		return asynctaskdb.AsyncTask{}, database.MapError(err)
	}
	return row, nil
}

// ReconcileTerminalJobs closes unfinished tasks whose current River job can no longer run.
func (r *Repo) ReconcileTerminalJobs(ctx context.Context, limit int32) ([]asynctaskdb.AsyncTask, error) {
	rows, err := r.queries.ReconcileTerminalJobs(ctx, limit)
	if err != nil {
		return nil, database.MapError(err)
	}
	return rows, nil
}

// RequestCancelTask atomically cancels a pending task or flags a running task for cancellation.
func (r *Repo) RequestCancelTask(ctx context.Context, id uuid.UUID) (asynctaskdb.AsyncTask, error) {
	row, err := r.queries.RequestCancelTask(ctx, id)
	if err != nil {
		return asynctaskdb.AsyncTask{}, database.MapError(err)
	}
	return row, nil
}

// ResetTaskForRetryTx resets a failed/cancelled task to pending inside tx.
func (r *Repo) ResetTaskForRetryTx(ctx context.Context, tx pgx.Tx, arg asynctaskdb.ResetTaskForRetryParams) (asynctaskdb.AsyncTask, error) {
	row, err := r.queries.WithTx(tx).ResetTaskForRetry(ctx, arg)
	if err != nil {
		return asynctaskdb.AsyncTask{}, database.MapError(err)
	}
	return row, nil
}

// ListExpiredArtifacts returns up to limit expired artifacts and stale terminal intents.
func (r *Repo) ListExpiredArtifacts(ctx context.Context, now time.Time, limit int32) ([]asynctaskdb.ListExpiredArtifactsRow, error) {
	rows, err := r.queries.ListExpiredArtifacts(ctx, asynctaskdb.ListExpiredArtifactsParams{
		Cutoff:     now,
		BatchLimit: limit,
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return rows, nil
}

// ClearExpiredArtifact nulls artifact_key after the underlying succeeded artifact was removed.
func (r *Repo) ClearExpiredArtifact(ctx context.Context, id uuid.UUID, key string) error {
	if err := r.queries.ClearExpiredArtifact(ctx, asynctaskdb.ClearExpiredArtifactParams{
		ID:          id,
		ArtifactKey: &key,
	}); err != nil {
		return database.MapError(err)
	}
	return nil
}

// CleanupTerminalArtifact locks and rechecks a stale terminal intent before deleting its object.
func (r *Repo) CleanupTerminalArtifact(ctx context.Context, id uuid.UUID, key string, cutoff time.Time, deleteArtifact func(context.Context) error) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, database.MapError(err)
	}
	rollbackCtx, cancelRollback := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancelRollback()
	defer func() {
		if rbErr := tx.Rollback(rollbackCtx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			return
		}
	}()

	queries := r.queries.WithTx(tx)
	row, err := queries.GetTerminalArtifactForCleanup(ctx, asynctaskdb.GetTerminalArtifactForCleanupParams{
		ID:     id,
		Cutoff: cutoff,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, database.MapError(err)
	}
	if row.ArtifactKey == nil || *row.ArtifactKey != key {
		return false, nil
	}

	// Keep retry/reset behind the row lock until object deletion and intent clearing commit.
	if delErr := deleteArtifact(ctx); delErr != nil {
		return false, delErr
	}
	rows, err := queries.ClearTerminalArtifact(ctx, asynctaskdb.ClearTerminalArtifactParams{
		ID:          id,
		ArtifactKey: &key,
		Cutoff:      cutoff,
	})
	if err != nil {
		return false, database.MapError(err)
	}
	if rows != 1 {
		return false, fmt.Errorf("clear terminal artifact intent: expected one updated row, got %d", rows)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, database.MapError(err)
	}
	return true, nil
}

// resolveTaskListOrder maps API sort_by/sort_order values onto static SQL
// fragments matching idx_async_tasks_created_id and idx_async_tasks_created_by_created_at
// in both forward (DESC) and backward (ASC) scan directions.
func resolveTaskListOrder(sortBy, sortOrder string) string {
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

// ListTasks returns paginated tasks matching optional filters.
func (r *Repo) ListTasks(ctx context.Context, f *TaskListFilter) ([]asynctaskdb.AsyncTask, int64, error) {
	wb := database.NewWhereBuilder()
	if f.CreatedBy != nil {
		wb.And("created_by = @created_by", "created_by", *f.CreatedBy)
	}
	if f.Status != "" {
		wb.And("status = @status", "status", f.Status)
	}
	if f.TaskType != "" {
		wb.And("task_type = @task_type", "task_type", f.TaskType)
	}
	if search := strings.TrimSpace(f.Search); search != "" {
		wb.And(`(title ILIKE @search ESCAPE '\' OR task_type ILIKE @search ESCAPE '\')`, "search", "%"+database.EscapeLikePattern(search)+"%")
	}

	whereSQL := wb.SQL()
	args := wb.Args()
	countSQL := fmt.Sprintf("SELECT COUNT(*) FROM async_tasks %s", whereSQL)

	var total int64
	if err := r.pool.QueryRow(ctx, countSQL, args).Scan(&total); err != nil {
		return nil, 0, database.MapError(err)
	}

	args["limit"] = f.Limit
	args["offset"] = (f.Page - 1) * f.Limit
	orderBy := resolveTaskListOrder(f.SortBy, f.SortOrder)
	listSQL := fmt.Sprintf(`
		SELECT
			id, task_type, queue_name, title, status, progress, stage, params, result,
			error_code, attempt, max_attempts, river_job_id,
			artifact_name, artifact_key, artifact_mime, artifact_size, artifact_expires_at,
			created_by, cancel_requested_at, started_at, finished_at, created_at, updated_at
		FROM async_tasks
		%s
		ORDER BY %s
		LIMIT @limit OFFSET @offset
	`, whereSQL, orderBy)

	rows, err := r.pool.Query(ctx, listSQL, args)
	if err != nil {
		return nil, 0, database.MapError(err)
	}
	defer rows.Close()

	items := make([]asynctaskdb.AsyncTask, 0)
	for rows.Next() {
		var row asynctaskdb.AsyncTask
		if err := rows.Scan(
			&row.ID, &row.TaskType, &row.QueueName, &row.Title,
			&row.Status, &row.Progress, &row.Stage, &row.Params, &row.Result,
			&row.ErrorCode, &row.Attempt, &row.MaxAttempts, &row.RiverJobID,
			&row.ArtifactName, &row.ArtifactKey, &row.ArtifactMime, &row.ArtifactSize, &row.ArtifactExpiresAt,
			&row.CreatedBy, &row.CancelRequestedAt, &row.StartedAt, &row.FinishedAt, &row.CreatedAt, &row.UpdatedAt,
		); err != nil {
			return nil, 0, database.MapError(err)
		}
		items = append(items, row)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, database.MapError(err)
	}

	return items, total, nil
}

// Notify publishes a compact task event via PostgreSQL NOTIFY.
func (r *Repo) Notify(ctx context.Context, ev *Event) error {
	payload, err := json.Marshal(ev)
	if err != nil {
		return fmt.Errorf("marshal task event: %w", err)
	}
	_, err = r.pool.Exec(ctx, "SELECT pg_notify($1, $2)", NotifyChannel, string(payload))
	return err
}

// NotifyTx publishes a compact task event inside an active transaction so listeners
// only observe events after commit.
func (r *Repo) NotifyTx(ctx context.Context, tx pgx.Tx, ev *Event) error {
	payload, err := json.Marshal(ev)
	if err != nil {
		return fmt.Errorf("marshal task event: %w", err)
	}
	_, err = tx.Exec(ctx, "SELECT pg_notify($1, $2)", NotifyChannel, string(payload))
	return err
}
