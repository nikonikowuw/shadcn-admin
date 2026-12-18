package auditlog

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/auditlog/internal/auditlogdb"
)

const (
	defaultQueueCapacity = 1024
	defaultWriteTimeout  = 3 * time.Second
	defaultDrainTimeout  = 5 * time.Second
)

// Writer defines the persistence contract required by the async audit Recorder.
type Writer interface {
	InsertOperationLog(ctx context.Context, arg *auditlogdb.InsertOperationLogParams) error
	InsertLoginLog(ctx context.Context, arg *auditlogdb.InsertLoginLogParams) error
}

type auditEvent struct {
	op    *auditlogdb.InsertOperationLogParams
	login *auditlogdb.InsertLoginLogParams
}

// Recorder buffers audit log entries in memory and writes them asynchronously via a background worker.
type Recorder struct {
	writer  Writer
	log     *slog.Logger
	ch      chan auditEvent
	dropped atomic.Int64
}

// NewRecorder constructs an asynchronous audit log Recorder with a bounded buffer.
func NewRecorder(writer Writer, log *slog.Logger, capacity int) *Recorder {
	if log == nil {
		log = slog.Default()
	}
	if capacity <= 0 {
		capacity = defaultQueueCapacity
	}
	return &Recorder{
		writer: writer,
		log:    log,
		ch:     make(chan auditEvent, capacity),
	}
}

// RecordOperation enqueues an operation log entry without blocking the caller.
// When the buffer is full, the entry is dropped and logged so primary HTTP traffic is never stalled.
func (r *Recorder) RecordOperation(entry *auditlogdb.InsertOperationLogParams) {
	if r == nil || entry == nil {
		return
	}
	cp := *entry
	if cp.ID == uuid.Nil {
		id, err := uuid.NewV7()
		if err != nil {
			r.log.Error("failed to generate operation log id",
				slog.String("request_id", cp.RequestID),
				slog.Any("error", err),
			)
			return
		}
		cp.ID = id
	}
	if cp.CreatedAt.IsZero() {
		cp.CreatedAt = time.Now().UTC()
	}
	select {
	case r.ch <- auditEvent{op: &cp}:
	default:
		n := r.dropped.Add(1)
		r.log.Warn("audit log queue full, dropping operation log",
			slog.String("request_id", cp.RequestID),
			slog.String("path", cp.Path),
			slog.Int64("dropped_total", n),
		)
	}
}

// RecordLogin enqueues a login log entry without blocking the caller.
func (r *Recorder) RecordLogin(entry *auditlogdb.InsertLoginLogParams) {
	if r == nil || entry == nil {
		return
	}
	cp := *entry
	if cp.ID == uuid.Nil {
		id, err := uuid.NewV7()
		if err != nil {
			r.log.Error("failed to generate login log id",
				slog.String("request_id", cp.RequestID),
				slog.Any("error", err),
			)
			return
		}
		cp.ID = id
	}
	if cp.CreatedAt.IsZero() {
		cp.CreatedAt = time.Now().UTC()
	}
	select {
	case r.ch <- auditEvent{login: &cp}:
	default:
		n := r.dropped.Add(1)
		r.log.Warn("audit log queue full, dropping login log",
			slog.String("request_id", cp.RequestID),
			slog.String("event", cp.Event),
			slog.Int64("dropped_total", n),
		)
	}
}

// Dropped returns the cumulative count of audit events dropped due to queue saturation.
func (r *Recorder) Dropped() int64 {
	if r == nil {
		return 0
	}
	return r.dropped.Load()
}

// Worker returns a managed background task that persists queued audit events and
// drains remaining entries on graceful shutdown before returning.
func (r *Recorder) Worker() func(ctx context.Context) {
	return func(ctx context.Context) {
		for {
			select {
			case ev := <-r.ch:
				r.persist(context.WithoutCancel(ctx), ev)
			case <-ctx.Done():
				r.drain(context.WithoutCancel(ctx))
				return
			}
		}
	}
}

func (r *Recorder) drain(baseCtx context.Context) {
	drainCtx, cancel := context.WithTimeout(baseCtx, defaultDrainTimeout)
	defer cancel()

	for {
		select {
		case ev := <-r.ch:
			r.persist(drainCtx, ev)
		default:
			return
		}
	}
}

func (r *Recorder) persist(baseCtx context.Context, ev auditEvent) {
	if r.writer == nil {
		return
	}
	writeCtx, cancel := context.WithTimeout(baseCtx, defaultWriteTimeout)
	defer cancel()

	if ev.op != nil {
		if err := r.writer.InsertOperationLog(writeCtx, ev.op); err != nil {
			r.log.ErrorContext(writeCtx, "failed to persist operation log",
				slog.String("request_id", ev.op.RequestID),
				slog.String("path", ev.op.Path),
				slog.Any("error", err),
			)
		}
		return
	}
	if ev.login != nil {
		if err := r.writer.InsertLoginLog(writeCtx, ev.login); err != nil {
			r.log.ErrorContext(writeCtx, "failed to persist login log",
				slog.String("request_id", ev.login.RequestID),
				slog.String("event", ev.login.Event),
				slog.Any("error", err),
			)
		}
	}
}

// RetentionPurger deletes audit log rows older than a retention cutoff.
type RetentionPurger interface {
	PurgeBefore(ctx context.Context, cutoff time.Time) (int64, error)
}

// NewCleanupWorker returns a background worker that periodically prunes audit logs
// older than retention so append-only log tables remain bounded.
func NewCleanupWorker(purger RetentionPurger, log *slog.Logger, interval, retention time.Duration) func(ctx context.Context) {
	if log == nil {
		log = slog.Default()
	}
	return func(ctx context.Context) {
		if purger == nil || interval <= 0 || retention <= 0 {
			return
		}
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				cleanupCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
				deleted, err := purger.PurgeBefore(cleanupCtx, time.Now().UTC().Add(-retention))
				cancel()
				if err != nil {
					log.WarnContext(ctx, "audit log cleanup failed", slog.Any("error", err))
					continue
				}
				if deleted > 0 {
					log.InfoContext(ctx, "pruned expired audit logs", slog.Int64("count", deleted))
				}
			}
		}
	}
}
