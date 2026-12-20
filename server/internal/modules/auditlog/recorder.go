package auditlog

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/auditlog/internal/auditlogdb"
	"tianshu/server/internal/platform/metrics"
)

const (
	defaultQueueCapacity   = 1024
	defaultWriteTimeout    = 3 * time.Second
	defaultFallbackTimeout = 2 * time.Second
	defaultDrainTimeout    = 5 * time.Second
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
	metrics *metrics.Metrics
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

// WithMetrics attaches Prometheus counters for synchronous fallbacks and write failures.
func (r *Recorder) WithMetrics(m *metrics.Metrics) *Recorder {
	r.metrics = m
	return r
}

// RecordOperation enqueues an operation log entry without blocking the caller.
// When the buffer is full the entry is persisted synchronously with a short
// timeout instead of being silently dropped.
func (r *Recorder) RecordOperation(ctx context.Context, entry *auditlogdb.InsertOperationLogParams) {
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
		r.persistFallback(ctx, auditEvent{op: &cp})
	}
}

// RecordLogin enqueues a login log entry without blocking the caller.
func (r *Recorder) RecordLogin(ctx context.Context, entry *auditlogdb.InsertLoginLogParams) {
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
		r.persistFallback(ctx, auditEvent{login: &cp})
	}
}

// Dropped returns the cumulative count of audit events that could neither be queued
// nor persisted synchronously (i.e. synchronous fallback also failed).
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
	writeCtx, cancel := context.WithTimeout(baseCtx, defaultWriteTimeout)
	defer cancel()
	r.write(writeCtx, ev)
}

// persistFallback is the synchronous path taken when the async queue is saturated.
// The short timeout and detached context keep request teardown from aborting the write
// while still bounding latency added to the handler goroutine.
func (r *Recorder) persistFallback(ctx context.Context, ev auditEvent) {
	if r.metrics != nil {
		r.metrics.AuditSyncFallbacks.Inc()
	}
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), defaultFallbackTimeout)
	defer cancel()
	if !r.write(writeCtx, ev) {
		n := r.dropped.Add(1)
		r.log.Error("audit log queue full and synchronous fallback failed; entry lost",
			slog.Int64("dropped_total", n),
		)
	}
}

// write persists one event and reports whether the database write succeeded.
func (r *Recorder) write(writeCtx context.Context, ev auditEvent) bool {
	if r.writer == nil {
		return true
	}

	if ev.op != nil {
		if err := r.writer.InsertOperationLog(writeCtx, ev.op); err != nil {
			r.recordWriteFailure()
			r.log.ErrorContext(writeCtx, "failed to persist operation log",
				slog.String("request_id", ev.op.RequestID),
				slog.String("path", ev.op.Path),
				slog.Any("error", err),
			)
			return false
		}
		return true
	}
	if ev.login != nil {
		if err := r.writer.InsertLoginLog(writeCtx, ev.login); err != nil {
			r.recordWriteFailure()
			r.log.ErrorContext(writeCtx, "failed to persist login log",
				slog.String("request_id", ev.login.RequestID),
				slog.String("event", ev.login.Event),
				slog.Any("error", err),
			)
			return false
		}
	}
	return true
}

func (r *Recorder) recordWriteFailure() {
	if r.metrics != nil {
		r.metrics.AuditWriteFailures.Inc()
	}
}

// RetentionPurger deletes audit log rows older than a retention cutoff.
type RetentionPurger interface {
	PurgeBefore(ctx context.Context, cutoff time.Time) (int64, error)
}

// NewCleanupWorker returns a background worker that periodically prunes audit logs
// older than retention so append-only log tables remain bounded.
func NewCleanupWorker(purger RetentionPurger, log *slog.Logger, interval, retention time.Duration) func(ctx context.Context) {
	return NewCleanupWorkerDynamic(purger, log, interval, func(context.Context) time.Duration {
		return retention
	})
}

// NewCleanupWorkerDynamic periodically prunes audit logs using a dynamically resolved
// retention duration on each tick. Durations shorter than 30 days are clamped to prevent
// accidental mass deletion through misconfiguration.
func NewCleanupWorkerDynamic(
	purger RetentionPurger,
	log *slog.Logger,
	interval time.Duration,
	retentionFn func(ctx context.Context) time.Duration,
) func(ctx context.Context) {
	const minAuditRetention = 30 * 24 * time.Hour
	if log == nil {
		log = slog.Default()
	}
	return func(ctx context.Context) {
		if purger == nil || interval <= 0 || retentionFn == nil {
			return
		}
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				retention := retentionFn(ctx)
				if retention <= 0 {
					continue
				}
				if retention < minAuditRetention {
					retention = minAuditRetention
				}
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
