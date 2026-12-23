package asynctask

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"tianshu/server/internal/modules/asynctask/internal/asynctaskdb"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/database"
	"tianshu/server/internal/platform/i18n"
)

// EnqueueRequest specifies parameters for creating a tracked async task and River job atomically.
type EnqueueRequest struct {
	TaskType    string
	Queue       string
	Title       string
	Params      any
	MaxAttempts int
	CreatedBy   uuid.UUID
	BuildArgs   func(taskID uuid.UUID) (river.JobArgs, error)
}

// RetrySpec contains the reconstructed River job information for manual retry.
type RetrySpec struct {
	Args        river.JobArgs
	Queue       string
	MaxAttempts int
}

// RetryBuilder reconstructs River job arguments from stored async_tasks.params.
type RetryBuilder func(ctx context.Context, taskID uuid.UUID, params json.RawMessage) (RetrySpec, error)

// PermissionChecker checks RBAC permissions for the acting user.
type PermissionChecker interface {
	HasPermission(ctx context.Context, userID uuid.UUID, code string) (bool, error)
}

// TerminalNotifier receives best-effort callbacks when a task reaches a terminal state.
type TerminalNotifier interface {
	NotifyTaskTerminal(ctx context.Context, userID, taskID uuid.UUID, taskType, title, status string, hasArtifact bool, errorCode string)
}

type taskStore interface {
	Pool() *pgxpool.Pool
	InsertTaskTx(ctx context.Context, tx pgx.Tx, arg *asynctaskdb.InsertTaskParams) (asynctaskdb.AsyncTask, error)
	SetTaskRiverJobIDTx(ctx context.Context, tx pgx.Tx, taskID uuid.UUID, riverJobID int64) error
	GetTaskByID(ctx context.Context, id uuid.UUID) (asynctaskdb.AsyncTask, error)
	MarkTaskRunning(ctx context.Context, id uuid.UUID, jobID int64, attempt int32) (asynctaskdb.AsyncTask, error)
	UpdateTaskProgress(ctx context.Context, id uuid.UUID, jobID int64, progress int16, stage string) (asynctaskdb.AsyncTask, error)
	MarkTaskSucceeded(ctx context.Context, arg *asynctaskdb.MarkTaskSucceededParams) (asynctaskdb.AsyncTask, error)
	MarkTaskRetryPending(ctx context.Context, id uuid.UUID, jobID int64, errorCode string, attempt int32) (asynctaskdb.AsyncTask, error)
	MarkTaskFailed(ctx context.Context, id uuid.UUID, jobID int64, errorCode string, attempt int32) (asynctaskdb.AsyncTask, error)
	MarkTaskCancelled(ctx context.Context, id uuid.UUID, jobID int64, errorCode string) (asynctaskdb.AsyncTask, error)
	ReserveTaskArtifact(ctx context.Context, id uuid.UUID, jobID int64, key string) error
	ReconcileTerminalJobs(ctx context.Context, limit int32) ([]asynctaskdb.AsyncTask, error)
	RequestCancelTask(ctx context.Context, id uuid.UUID) (asynctaskdb.AsyncTask, error)
	ResetTaskForRetryTx(ctx context.Context, tx pgx.Tx, arg asynctaskdb.ResetTaskForRetryParams) (asynctaskdb.AsyncTask, error)
	ListExpiredArtifacts(ctx context.Context, now time.Time, limit int32) ([]asynctaskdb.ListExpiredArtifactsRow, error)
	ClearExpiredArtifact(ctx context.Context, id uuid.UUID, key string) error
	CleanupTerminalArtifact(ctx context.Context, id uuid.UUID, key string, cutoff time.Time, deleteArtifact func(context.Context) error) (bool, error)
	ListTasks(ctx context.Context, f *TaskListFilter) ([]asynctaskdb.AsyncTask, int64, error)
	Notify(ctx context.Context, ev *Event) error
	NotifyTx(ctx context.Context, tx pgx.Tx, ev *Event) error
}

// Service coordinates dual-table task lifecycle, artifact access, and notifications.
type Service struct {
	repo             taskStore
	store            ArtifactStore
	broker           *Broker
	terminalNotifier TerminalNotifier
	catalog          *i18n.Catalog
	log              *slog.Logger
	artifactTTL      time.Duration
	artifactTTLFn    func(ctx context.Context) time.Duration

	clientMu sync.RWMutex
	client   *river.Client[pgx.Tx]

	retryMu       sync.RWMutex
	retryBuilders map[string]RetryBuilder
}

// WithArtifactTTLReader attaches a dynamic reader for newly generated task artifact TTLs.
func (s *Service) WithArtifactTTLReader(fn func(ctx context.Context) time.Duration) *Service {
	s.artifactTTLFn = fn
	return s
}

func (s *Service) effectiveArtifactTTL(ctx context.Context) time.Duration {
	if s.artifactTTLFn != nil {
		if ttl := s.artifactTTLFn(ctx); ttl > 0 {
			return ttl
		}
	}
	return s.artifactTTL
}

// WithTerminalNotifier attaches an optional callback invoked on succeeded/failed task transitions.
func (s *Service) WithTerminalNotifier(notifier TerminalNotifier) *Service {
	s.terminalNotifier = notifier
	return s
}

// NewService constructs an asynctask Service.
func NewService(repo *Repo, store ArtifactStore, broker *Broker, catalog *i18n.Catalog, artifactTTL time.Duration, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	if artifactTTL <= 0 {
		artifactTTL = 24 * time.Hour
	}
	svc := &Service{
		store:         store,
		broker:        broker,
		catalog:       catalog,
		log:           log,
		artifactTTL:   artifactTTL,
		retryBuilders: make(map[string]RetryBuilder),
	}
	if repo != nil {
		svc.repo = repo
	}
	return svc
}

// AttachClient binds the River client used for transactional enqueue and job cancellation.
func (s *Service) AttachClient(client *river.Client[pgx.Tx]) {
	s.clientMu.Lock()
	s.client = client
	s.clientMu.Unlock()
}

func (s *Service) riverClient() *river.Client[pgx.Tx] {
	s.clientMu.RLock()
	defer s.clientMu.RUnlock()
	return s.client
}

// RegisterRetryBuilder registers a task_type constructor so failed/cancelled tasks can be retried generically.
func (s *Service) RegisterRetryBuilder(taskType string, builder RetryBuilder) {
	s.retryMu.Lock()
	s.retryBuilders[taskType] = builder
	s.retryMu.Unlock()
}

// ArtifactStore returns the configured binary artifact storage backend.
func (s *Service) ArtifactStore() ArtifactStore {
	return s.store
}

// ReserveArtifact records the deterministic object key before a worker writes the object.
func (s *Service) ReserveArtifact(ctx context.Context, taskID uuid.UUID, jobID int64, key string) error {
	if strings.TrimSpace(key) == "" {
		return newInvalidStateError("artifact key is required")
	}
	return s.repo.ReserveTaskArtifact(ctx, taskID, jobID, key)
}

// Enqueue creates an async_tasks row and its linked River job in a single transaction.
func (s *Service) Enqueue(ctx context.Context, req *EnqueueRequest, locale string) (TaskDTO, error) {
	var dto TaskDTO
	err := database.WithTx(ctx, s.repo.Pool(), func(tx pgx.Tx) error {
		var txErr error
		dto, txErr = s.EnqueueTx(ctx, tx, req, locale)
		return txErr
	})
	if err != nil {
		return TaskDTO{}, err
	}
	return dto, nil
}

// EnqueueTx inserts a pending task row, enqueues its River job, links river_job_id,
// and emits a post-commit NOTIFY event inside tx.
func (s *Service) EnqueueTx(ctx context.Context, tx pgx.Tx, req *EnqueueRequest, locale string) (TaskDTO, error) {
	client := s.riverClient()
	if client == nil {
		return TaskDTO{}, apperr.Internal(errors.New("river client is not initialized"))
	}
	if req.BuildArgs == nil {
		return TaskDTO{}, apperr.Internal(errors.New("BuildArgs is required"))
	}

	taskID, err := uuid.NewV7()
	if err != nil {
		return TaskDTO{}, fmt.Errorf("generate task id: %w", err)
	}

	queue := req.Queue
	if queue == "" {
		queue = QueueDefault
	}
	maxAttempts := req.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = 3
	}

	paramsRaw := []byte("{}")
	if req.Params != nil {
		raw, marshalErr := json.Marshal(req.Params)
		if marshalErr != nil {
			return TaskDTO{}, fmt.Errorf("marshal task params: %w", marshalErr)
		}
		paramsRaw = raw
	}

	var createdBy *uuid.UUID
	if req.CreatedBy != uuid.Nil {
		id := req.CreatedBy
		createdBy = &id
	}
	row, err := s.repo.InsertTaskTx(ctx, tx, &asynctaskdb.InsertTaskParams{
		ID:          taskID,
		TaskType:    req.TaskType,
		QueueName:   queue,
		Title:       req.Title,
		Params:      paramsRaw,
		MaxAttempts: int32(maxAttempts), //nolint:gosec // G115: bounded attempt count
		CreatedBy:   createdBy,
	})
	if err != nil {
		return TaskDTO{}, err
	}

	jobArgs, err := req.BuildArgs(taskID)
	if err != nil {
		return TaskDTO{}, fmt.Errorf("build river job args: %w", err)
	}

	insertRes, err := client.InsertTx(ctx, tx, jobArgs, &river.InsertOpts{
		Queue:       queue,
		MaxAttempts: maxAttempts,
	})
	if err != nil {
		return TaskDTO{}, fmt.Errorf("insert river job: %w", err)
	}

	if err := s.repo.SetTaskRiverJobIDTx(ctx, tx, taskID, insertRes.Job.ID); err != nil {
		return TaskDTO{}, err
	}
	row.RiverJobID = &insertRes.Job.ID

	ev := eventFromRow(&row)
	if err := s.repo.NotifyTx(ctx, tx, &ev); err != nil {
		return TaskDTO{}, fmt.Errorf("emit enqueue notify: %w", err)
	}

	return s.toDTO(&row, locale), nil
}

// List returns paginated tasks respecting personal ownership or global read permissions.
func (s *Service) List(ctx context.Context, userID uuid.UUID, canReadAll bool, q *TaskListQuery, locale string) (TaskListResponse, error) {
	page := q.Page
	if page <= 0 {
		page = 1
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 20
	}

	filter := TaskListFilter{
		Status:    q.Status,
		TaskType:  q.TaskType,
		Search:    q.Search,
		SortBy:    strings.ToLower(strings.TrimSpace(q.SortBy)),
		SortOrder: strings.ToLower(strings.TrimSpace(q.SortOrder)),
		Page:      page,
		Limit:     limit,
	}

	if q.Scope == "all" {
		if !canReadAll {
			return TaskListResponse{}, apperr.Forbidden(CodeTaskForbidden, "missing permission to list all tasks")
		}
		if q.CreatedBy != "" {
			parsed, err := uuid.Parse(q.CreatedBy)
			if err != nil {
				return TaskListResponse{}, apperr.ValidationFailed([]apperr.FieldDetail{{Field: "created_by", Tag: "uuid"}})
			}
			filter.CreatedBy = &parsed
		}
	} else {
		filter.CreatedBy = &userID
	}

	rows, total, err := s.repo.ListTasks(ctx, &filter)
	if err != nil {
		return TaskListResponse{}, err
	}

	items := make([]TaskDTO, 0, len(rows))
	for i := range rows {
		items = append(items, s.toDTO(&rows[i], locale))
	}

	return TaskListResponse{
		Items: items,
		Pagination: PaginationMeta{
			Total:    total,
			Page:     page,
			PageSize: limit,
		},
	}, nil
}

// Get returns a single task after enforcing ownership or async_task:read_all.
func (s *Service) Get(ctx context.Context, userID uuid.UUID, canReadAll bool, taskID uuid.UUID, locale string) (TaskDTO, error) {
	return s.getForUser(ctx, userID, canReadAll, nil, taskID, locale)
}

func (s *Service) getForUser(ctx context.Context, userID uuid.UUID, canReadAll bool, checkGlobal func() (bool, error), taskID uuid.UUID, locale string) (TaskDTO, error) {
	row, err := s.authorizeTask(ctx, taskID, userID, canReadAll, checkGlobal)
	if err != nil {
		return TaskDTO{}, err
	}
	return s.toDTO(&row, locale), nil
}

// Cancel requests cancellation for a pending or running task owned by userID (or managed by admin).
func (s *Service) Cancel(ctx context.Context, userID uuid.UUID, canManage bool, taskID uuid.UUID, locale string) (TaskDTO, error) {
	return s.cancelForUser(ctx, userID, canManage, nil, taskID, locale)
}

func (s *Service) cancelForUser(ctx context.Context, userID uuid.UUID, canManage bool, checkGlobal func() (bool, error), taskID uuid.UUID, locale string) (TaskDTO, error) {
	existing, err := s.authorizeTask(ctx, taskID, userID, canManage, checkGlobal)
	if err != nil {
		return TaskDTO{}, err
	}
	if existing.Status != StatusPending && existing.Status != StatusRunning {
		return TaskDTO{}, newInvalidStateError("cannot cancel task in terminal state")
	}

	updated, err := s.repo.RequestCancelTask(ctx, taskID)
	if err != nil {
		if isNotFound(err) {
			return TaskDTO{}, newInvalidStateError("task already reached terminal state")
		}
		return TaskDTO{}, err
	}
	s.emitRowEvent(ctx, &updated)

	if updated.RiverJobID != nil {
		if client := s.riverClient(); client != nil {
			if _, cancelErr := client.JobCancel(ctx, *updated.RiverJobID); cancelErr != nil {
				s.log.WarnContext(ctx, "river JobCancel returned error",
					slog.String("task_id", taskID.String()),
					slog.Int64("river_job_id", *updated.RiverJobID),
					slog.Any("error", cancelErr),
				)
			}
		}
	}

	return s.toDTO(&updated, locale), nil
}

// Retry creates a new River job for a failed or cancelled task using its registered RetryBuilder.
func (s *Service) Retry(ctx context.Context, userID uuid.UUID, canManage bool, taskID uuid.UUID, locale string) (TaskDTO, error) {
	return s.retryForUser(ctx, userID, canManage, nil, taskID, locale)
}

func (s *Service) retryForUser(ctx context.Context, userID uuid.UUID, canManage bool, checkGlobal func() (bool, error), taskID uuid.UUID, locale string) (TaskDTO, error) {
	client := s.riverClient()
	if client == nil {
		return TaskDTO{}, apperr.Internal(errors.New("river client is not initialized"))
	}

	existing, err := s.authorizeTask(ctx, taskID, userID, canManage, checkGlobal)
	if err != nil {
		return TaskDTO{}, err
	}
	if existing.Status != StatusFailed && existing.Status != StatusCancelled {
		return TaskDTO{}, apperr.New(http.StatusConflict, CodeTaskNotRetryable, "only failed or cancelled tasks can be retried")
	}

	s.retryMu.RLock()
	builder, ok := s.retryBuilders[existing.TaskType]
	s.retryMu.RUnlock()
	if !ok {
		return TaskDTO{}, apperr.New(http.StatusConflict, CodeTaskRetryUnregistered, "retry builder not registered for task type")
	}

	spec, err := builder(ctx, existing.ID, existing.Params)
	if err != nil {
		return TaskDTO{}, fmt.Errorf("build retry job args: %w", err)
	}
	queue := spec.Queue
	if queue == "" {
		queue = existing.QueueName
	}
	maxAttempts := spec.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = int(existing.MaxAttempts)
	}

	var updated asynctaskdb.AsyncTask
	err = database.WithTx(ctx, s.repo.Pool(), func(tx pgx.Tx) error {
		row, txErr := s.repo.ResetTaskForRetryTx(ctx, tx, asynctaskdb.ResetTaskForRetryParams{
			ID:          taskID,
			MaxAttempts: int32(maxAttempts), //nolint:gosec // G115: bounded attempt count
			QueueName:   queue,
		})
		if txErr != nil {
			if isNotFound(txErr) {
				return newInvalidStateError("task state changed before retry")
			}
			return txErr
		}

		res, insertErr := client.InsertTx(ctx, tx, spec.Args, &river.InsertOpts{
			Queue:       queue,
			MaxAttempts: maxAttempts,
		})
		if insertErr != nil {
			return fmt.Errorf("insert retry river job: %w", insertErr)
		}
		if linkErr := s.repo.SetTaskRiverJobIDTx(ctx, tx, taskID, res.Job.ID); linkErr != nil {
			return linkErr
		}
		row.RiverJobID = &res.Job.ID
		updated = row

		ev := eventFromRow(&row)
		if notifyErr := s.repo.NotifyTx(ctx, tx, &ev); notifyErr != nil {
			return fmt.Errorf("emit retry notify: %w", notifyErr)
		}
		return nil
	})
	if err != nil {
		return TaskDTO{}, err
	}

	return s.toDTO(&updated, locale), nil
}

// ArtifactDownload holds an opened artifact stream and metadata for HTTP delivery.
type ArtifactDownload struct {
	Reader io.ReadCloser
	Name   string
	Mime   string
	Size   int64
}

// OpenArtifact validates download authorization and expiry before opening the stored artifact stream.
func (s *Service) OpenArtifact(ctx context.Context, userID uuid.UUID, canDownloadAll bool, taskID uuid.UUID) (ArtifactDownload, error) {
	return s.openArtifactForUser(ctx, userID, canDownloadAll, nil, taskID)
}

func (s *Service) openArtifactForUser(ctx context.Context, userID uuid.UUID, canDownloadAll bool, checkGlobal func() (bool, error), taskID uuid.UUID) (ArtifactDownload, error) {
	row, err := s.authorizeTask(ctx, taskID, userID, canDownloadAll, checkGlobal)
	if err != nil {
		return ArtifactDownload{}, err
	}
	if !taskArtifactReady(&row) {
		if row.Status == StatusSucceeded && row.ArtifactExpiresAt != nil && row.ArtifactExpiresAt.Before(time.Now().UTC()) {
			return ArtifactDownload{}, newArtifactExpiredError()
		}
		return ArtifactDownload{}, apperr.NotFound(CodeArtifactNotFound, "artifact not found")
	}
	if row.ArtifactExpiresAt != nil && row.ArtifactExpiresAt.Before(time.Now().UTC()) {
		return ArtifactDownload{}, newArtifactExpiredError()
	}

	reader, err := s.store.Open(ctx, *row.ArtifactKey)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ArtifactDownload{}, apperr.NotFound(CodeArtifactNotFound, "artifact file not found")
		}
		return ArtifactDownload{}, err
	}

	mimeType := "application/octet-stream"
	if row.ArtifactMime != nil && *row.ArtifactMime != "" {
		mimeType = *row.ArtifactMime
	}
	var size int64
	if row.ArtifactSize != nil {
		size = *row.ArtifactSize
	}
	return ArtifactDownload{
		Reader: reader,
		Name:   *row.ArtifactName,
		Mime:   mimeType,
		Size:   size,
	}, nil
}

func (s *Service) authorizeTask(ctx context.Context, taskID, userID uuid.UUID, canGlobal bool, checkGlobal func() (bool, error)) (asynctaskdb.AsyncTask, error) {
	row, err := s.repo.GetTaskByID(ctx, taskID)
	if err != nil {
		if isNotFound(err) {
			return asynctaskdb.AsyncTask{}, apperr.NotFound(CodeTaskNotFound, "task not found")
		}
		return asynctaskdb.AsyncTask{}, err
	}
	if (row.CreatedBy != nil && *row.CreatedBy == userID) || canGlobal {
		return row, nil
	}
	if checkGlobal != nil {
		allowed, checkErr := checkGlobal()
		if checkErr != nil {
			return asynctaskdb.AsyncTask{}, checkErr
		}
		if allowed {
			return row, nil
		}
	}
	return asynctaskdb.AsyncTask{}, apperr.Forbidden(CodeTaskForbidden, "forbidden")
}

// CleanupArtifactsWorker periodically removes expired artifact files from storage.
func (s *Service) CleanupArtifactsWorker(interval time.Duration) func(ctx context.Context) {
	return func(ctx context.Context) {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.cleanupExpiredArtifacts(ctx)
			}
		}
	}
}

const (
	expiredArtifactBatchSize       = 100
	terminalArtifactIntentGrace    = 24 * time.Hour
	terminalArtifactCleanupTimeout = 15 * time.Second
)

func (s *Service) cleanupExpiredArtifacts(ctx context.Context) {
	for ctx.Err() == nil {
		now := time.Now().UTC()
		rows, err := s.repo.ListExpiredArtifacts(ctx, now, expiredArtifactBatchSize)
		if err != nil {
			s.log.WarnContext(ctx, "list expired artifacts failed", slog.Any("error", err))
			return
		}
		if len(rows) == 0 {
			return
		}

		cleared := 0
		for _, row := range rows {
			if row.ArtifactKey == nil || *row.ArtifactKey == "" {
				continue
			}
			key := *row.ArtifactKey
			if row.IsTerminal {
				cleanupCtx, cancel := context.WithTimeout(ctx, terminalArtifactCleanupTimeout)
				removed, deleteErr := s.repo.CleanupTerminalArtifact(
					cleanupCtx,
					row.ID,
					key,
					now.Add(-terminalArtifactIntentGrace),
					func(deleteCtx context.Context) error { return s.store.Delete(deleteCtx, key) },
				)
				cancel()
				if deleteErr != nil {
					s.log.WarnContext(ctx, "delete terminal artifact intent failed", slog.String("task_id", row.ID.String()), slog.Any("error", deleteErr))
					continue
				}
				if removed {
					cleared++
				}
				continue
			}
			if err := s.store.Delete(ctx, key); err != nil {
				s.log.WarnContext(ctx, "delete expired artifact failed", slog.String("task_id", row.ID.String()), slog.Any("error", err))
				continue
			}
			if err := s.repo.ClearExpiredArtifact(ctx, row.ID, key); err != nil {
				s.log.WarnContext(ctx, "clear expired artifact metadata failed", slog.String("task_id", row.ID.String()), slog.Any("error", err))
				continue
			}
			cleared++
		}

		if len(rows) < expiredArtifactBatchSize || cleared == 0 {
			return
		}
	}
}

func (s *Service) emitRowEvent(ctx context.Context, row *asynctaskdb.AsyncTask) {
	notifyCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	s.publishRowEvent(notifyCtx, row)
}

func (s *Service) publishRowEvent(notifyCtx context.Context, row *asynctaskdb.AsyncTask) {
	ev := eventFromRow(row)
	if err := s.repo.Notify(notifyCtx, &ev); err != nil {
		s.log.WarnContext(notifyCtx, "emit task notify failed", slog.String("task_id", row.ID.String()), slog.Any("error", err))
		// Fall back to local fan-out so single-instance clients still observe the transition.
		if s.broker != nil {
			s.broker.Publish(&ev)
		}
	}
	if s.terminalNotifier != nil && row.CreatedBy != nil && (row.Status == StatusSucceeded || row.Status == StatusFailed) {
		var errCode string
		if row.ErrorCode != nil {
			errCode = *row.ErrorCode
		}
		s.terminalNotifier.NotifyTaskTerminal(
			notifyCtx,
			*row.CreatedBy,
			row.ID,
			row.TaskType,
			row.Title,
			row.Status,
			taskArtifactReady(row),
			errCode,
		)
	}
}

func (s *Service) translateCode(locale, code string) string {
	if code == "" || s.catalog == nil {
		return code
	}
	return s.catalog.Translate(locale, code, code)
}

func (s *Service) toDTO(row *asynctaskdb.AsyncTask, locale string) TaskDTO {
	now := time.Now().UTC()
	artifactReady := taskArtifactReady(row)
	expired := artifactReady && row.ArtifactExpiresAt.Before(now)
	hasArtifact := artifactReady && !expired

	var artifactName, artifactMime *string
	var artifactSize *int64
	var artifactExpiresAt *time.Time
	if artifactReady {
		artifactName = row.ArtifactName
		artifactMime = row.ArtifactMime
		artifactSize = row.ArtifactSize
		artifactExpiresAt = row.ArtifactExpiresAt
	}

	var errMsg string
	if row.ErrorCode != nil && *row.ErrorCode != "" {
		errMsg = s.translateCode(locale, *row.ErrorCode)
	}

	params := json.RawMessage(row.Params)
	if len(params) == 0 {
		params = json.RawMessage("{}")
	}

	return TaskDTO{
		ID:                row.ID,
		TaskType:          row.TaskType,
		QueueName:         row.QueueName,
		Title:             row.Title,
		Status:            row.Status,
		Progress:          row.Progress,
		Stage:             row.Stage,
		Params:            params,
		Result:            json.RawMessage(row.Result),
		ErrorCode:         row.ErrorCode,
		ErrorMessage:      errMsg,
		Attempt:           row.Attempt,
		MaxAttempts:       row.MaxAttempts,
		HasArtifact:       hasArtifact,
		ArtifactName:      artifactName,
		ArtifactMime:      artifactMime,
		ArtifactSize:      artifactSize,
		ArtifactExpiresAt: artifactExpiresAt,
		ArtifactExpired:   expired,
		CreatedBy:         row.CreatedBy,
		CancelRequested:   row.CancelRequestedAt != nil,
		StartedAt:         row.StartedAt,
		FinishedAt:        row.FinishedAt,
		CreatedAt:         row.CreatedAt,
		UpdatedAt:         row.UpdatedAt,
	}
}

func isNotFound(err error) bool {
	if errors.Is(err, pgx.ErrNoRows) {
		return true
	}
	var appErr *apperr.AppError
	return errors.As(err, &appErr) && appErr.Code == apperr.CodeNotFound
}

func taskArtifactReady(row *asynctaskdb.AsyncTask) bool {
	return row.Status == StatusSucceeded &&
		row.ArtifactName != nil && strings.TrimSpace(*row.ArtifactName) != "" &&
		row.ArtifactKey != nil && strings.TrimSpace(*row.ArtifactKey) != "" &&
		row.ArtifactMime != nil && strings.TrimSpace(*row.ArtifactMime) != "" &&
		row.ArtifactSize != nil &&
		row.ArtifactExpiresAt != nil
}

func eventFromRow(row *asynctaskdb.AsyncTask) Event {
	return Event{
		ID:              row.ID,
		TaskType:        row.TaskType,
		Status:          row.Status,
		Progress:        row.Progress,
		Stage:           row.Stage,
		ErrorCode:       row.ErrorCode,
		HasArtifact:     taskArtifactReady(row),
		CancelRequested: row.CancelRequestedAt != nil,
		CreatedBy:       row.CreatedBy,
		UpdatedAt:       row.UpdatedAt,
	}
}
