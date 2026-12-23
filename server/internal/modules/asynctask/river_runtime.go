package asynctask

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"

	"tianshu/server/internal/platform/config"
)

// Runtime owns the River client, worker registry, and retry builders.
type Runtime struct {
	Client        *river.Client[pgx.Tx]
	Workers       *river.Workers
	WorkerEnabled bool
	log           *slog.Logger
	svc           *Service
}

type riverErrorHandler struct {
	svc *Service
	log *slog.Logger
}

func (h *riverErrorHandler) HandleError(ctx context.Context, job *rivertype.JobRow, err error) *river.ErrorHandlerResult {
	h.log.WarnContext(ctx, "river job error",
		slog.Int64("river_job_id", job.ID),
		slog.String("kind", job.Kind),
		slog.Int("attempt", job.Attempt),
		slog.Int("max_attempts", job.MaxAttempts),
		slog.Any("error", err),
	)
	if job.Attempt >= job.MaxAttempts {
		h.reconcileTerminal(ctx, job, taskErrorCode(err))
	}
	return nil
}

func (h *riverErrorHandler) HandlePanic(ctx context.Context, job *rivertype.JobRow, panicVal any, trace string) *river.ErrorHandlerResult {
	h.log.ErrorContext(ctx, "river job panic",
		slog.Int64("river_job_id", job.ID),
		slog.String("kind", job.Kind),
		slog.Any("panic", panicVal),
		slog.String("trace", trace),
	)
	if job.Attempt >= job.MaxAttempts {
		h.reconcileTerminal(ctx, job, CodeTaskExecutionFailed)
	}
	return nil
}

func (h *riverErrorHandler) reconcileTerminal(ctx context.Context, job *rivertype.JobRow, code string) {
	if h.svc == nil {
		return
	}
	var payload struct {
		TaskID uuid.UUID `json:"task_id"`
	}
	if err := json.Unmarshal(job.EncodedArgs, &payload); err != nil || payload.TaskID == uuid.Nil {
		return
	}
	persistCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()

	attempt32 := int32(job.Attempt) //nolint:gosec // G115: River attempt counts are small positive ints
	row, err := h.svc.repo.MarkTaskFailed(persistCtx, payload.TaskID, job.ID, code, attempt32)
	if err == nil {
		h.svc.emitRowEvent(persistCtx, &row)
	}
}

// ReconcileJobsWorker repairs tasks left unfinished by River's crash recovery or job cleanup.
func (s *Service) ReconcileJobsWorker() func(context.Context) {
	return func(ctx context.Context) {
		const interval = time.Minute
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for ctx.Err() == nil {
			if err := s.reconcileTerminalJobs(ctx); err != nil && ctx.Err() == nil {
				s.log.WarnContext(ctx, "reconcile terminal River jobs failed", slog.Any("error", err))
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}
}

func (s *Service) reconcileTerminalJobs(ctx context.Context) error {
	const batchSize = 100
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	rows, err := s.repo.ReconcileTerminalJobs(ctx, batchSize)
	if err != nil {
		return err
	}
	for i := range rows {
		if ctx.Err() != nil {
			break
		}
		s.publishRowEvent(ctx, &rows[i])
	}
	return nil
}

// NewRuntime creates a River client wired to pool and attaches queues only when cfg.WorkerEnabled is true.
// Insert-only API nodes can still enqueue and cancel jobs when WorkerEnabled is false.
func NewRuntime(pool *pgxpool.Pool, cfg config.TaskConfig, workers *river.Workers, svc *Service, log *slog.Logger) (*Runtime, error) {
	if log == nil {
		log = slog.Default()
	}
	if workers == nil {
		workers = river.NewWorkers()
	}

	riverCfg := &river.Config{
		Logger:              log,
		Workers:             workers,
		SkipUnknownJobCheck: !cfg.WorkerEnabled,
		SoftStopTimeout:     15 * time.Second,
		ErrorHandler:        &riverErrorHandler{svc: svc, log: log},
	}

	if cfg.WorkerEnabled {
		riverCfg.Queues = map[string]river.QueueConfig{
			QueueDefault: {MaxWorkers: cfg.DefaultConcurrency},
			QueueExport:  {MaxWorkers: cfg.ExportConcurrency},
		}
	}

	client, err := river.NewClient(riverpgxv5.New(pool), riverCfg)
	if err != nil {
		return nil, fmt.Errorf("create river client: %w", err)
	}

	svc.AttachClient(client)

	return &Runtime{
		Client:        client,
		Workers:       workers,
		WorkerEnabled: cfg.WorkerEnabled,
		log:           log,
		svc:           svc,
	}, nil
}

// Start begins processing River jobs if WorkerEnabled is true.
func (r *Runtime) Start(ctx context.Context) error {
	if !r.WorkerEnabled {
		return nil
	}
	if err := r.Client.Start(ctx); err != nil {
		return fmt.Errorf("start river client: %w", err)
	}
	return nil
}

// Stop gracefully drains in-flight jobs up to ctx deadline.
func (r *Runtime) Stop(ctx context.Context) error {
	if !r.WorkerEnabled {
		return nil
	}
	if err := r.Client.Stop(ctx); err != nil {
		return fmt.Errorf("stop river client: %w", err)
	}
	return nil
}
