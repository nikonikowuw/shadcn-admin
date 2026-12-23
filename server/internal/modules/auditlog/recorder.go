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
	auditWriteMaxAttempts  = 3
	auditRetryBackoff      = 25 * time.Millisecond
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

// RecordOperation enqueues an operation log entry without blocking when capacity is available.
// When the buffer is full, it persists synchronously with a short timeout.
func (r *Recorder) RecordOperation(ctx context.Context, entry *auditlogdb.InsertOperationLogParams) {
	if r == nil || entry == nil {
		return
	}
	cp := *entry
	if cp.ID == uuid.Nil {
		id, err := uuid.NewV7()
		if err != nil {
			r.dropped.Add(1)
			r.recordWriteFailure()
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
			r.dropped.Add(1)
			r.recordWriteFailure()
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

// Dropped returns the cumulative count of events that could not be persisted,
// including ID generation failures and exhausted async or fallback writes.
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
	_ = r.write(writeCtx, ev)
}

// write persists one event with bounded retries and reports whether it succeeded.
func (r *Recorder) write(writeCtx context.Context, ev auditEvent) bool {
	if r.writer == nil || (ev.op == nil && ev.login == nil) {
		return true
	}

	writeOnce := func(ctx context.Context) error {
		if ev.op != nil {
			return r.writer.InsertOperationLog(ctx, ev.op)
		}
		return r.writer.InsertLoginLog(ctx, ev.login)
	}
	attempts, err := retryAuditWrite(writeCtx, writeOnce)
	if err == nil {
		return true
	}

	r.recordWriteFailure()
	droppedTotal := r.dropped.Add(1)
	if ev.op != nil {
		r.log.ErrorContext(writeCtx, "failed to persist operation log",
			slog.String("request_id", ev.op.RequestID),
			slog.String("path", ev.op.Path),
			slog.Int("attempts", attempts),
			slog.Int64("dropped_total", droppedTotal),
			slog.Any("error", err),
		)
	} else {
		r.log.ErrorContext(writeCtx, "failed to persist login log",
			slog.String("request_id", ev.login.RequestID),
			slog.String("event", ev.login.Event),
			slog.Int("attempts", attempts),
			slog.Int64("dropped_total", droppedTotal),
			slog.Any("error", err),
		)
	}
	return false
}

func retryAuditWrite(ctx context.Context, write func(context.Context) error) (int, error) {
	var lastErr error
	for attempt := 1; attempt <= auditWriteMaxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			if lastErr != nil {
				return attempt - 1, lastErr
			}
			return 0, err
		}
		err := write(ctx)
		if err == nil {
			return attempt, nil
		}
		lastErr = err
		if attempt == auditWriteMaxAttempts {
			break
		}

		timer := time.NewTimer(time.Duration(attempt) * auditRetryBackoff)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			return attempt, lastErr
		case <-timer.C:
		}
	}
	return auditWriteMaxAttempts, lastErr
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

// NewCleanupWorkerDynamic prunes audit logs at startup and on each tick using
// the current retention policy. Durations shorter than 30 days are clamped to
// prevent accidental mass deletion through misconfiguration.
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
		// The first pass must not depend on a replica staying up for a full interval.
		timer := time.NewTimer(0)
		defer timer.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				if ctx.Err() != nil {
					return
				}
				timer.Reset(interval)
				cleanupCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
				retention := retentionFn(cleanupCtx)
				if retention <= 0 {
					cancel()
					continue
				}
				if retention < minAuditRetention {
					retention = minAuditRetention
				}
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
