package asynctask

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"tianshu/server/internal/modules/asynctask/internal/asynctaskdb"
)

const (
	progressMinDelta    = int16(2)
	progressMinInterval = 500 * time.Millisecond
)

// TaskArgs is implemented by River job arguments linked to an async_tasks row.
type TaskArgs interface {
	river.JobArgs
	GetTaskID() uuid.UUID
}

// TaskOutput is returned by a task handler upon successful completion.
type TaskOutput struct {
	Stage    string
	Result   any
	Artifact *ArtifactMeta
}

// ProgressReporter lets workers emit throttled progress updates to async_tasks and SSE.
type ProgressReporter interface {
	Report(ctx context.Context, progress int16, stage string)
}

type throttledReporter struct {
	svc    *Service
	taskID uuid.UUID
	log    *slog.Logger

	mu         sync.Mutex
	lastPct    int16
	lastStage  string
	lastUpdate time.Time
	hasSent    bool
}

func (r *throttledReporter) Report(ctx context.Context, progress int16, stage string) {
	if progress < 0 {
		progress = 0
	}
	if progress > 99 {
		progress = 99
	}

	now := time.Now()
	r.mu.Lock()
	delta := progress - r.lastPct
	if delta < 0 {
		delta = -delta
	}
	shouldSend := !r.hasSent || delta >= progressMinDelta || stage != r.lastStage || now.Sub(r.lastUpdate) >= progressMinInterval
	if shouldSend {
		r.hasSent = true
		r.lastPct = progress
		r.lastStage = stage
		r.lastUpdate = now
	}
	r.mu.Unlock()

	if !shouldSend {
		return
	}

	row, err := r.svc.repo.UpdateTaskProgress(ctx, r.taskID, progress, stage)
	if err != nil {
		if r.log != nil {
			r.log.WarnContext(ctx, "update task progress failed", slog.String("task_id", r.taskID.String()), slog.Any("error", err))
		}
		return
	}
	r.svc.emitRowEvent(ctx, &row)
}

// TaskInfo exposes task metadata to executing workers without leaking sqlc generated types.
type TaskInfo struct {
	ID        uuid.UUID
	TaskType  string
	QueueName string
	Title     string
	Params    json.RawMessage
	CreatedBy uuid.UUID
}

// TaskWorkFunc executes the business logic for a claimed async task.
type TaskWorkFunc func(ctx context.Context, task TaskInfo, reporter ProgressReporter) (TaskOutput, error)

// RunTask executes fn with unified dual-table lifecycle management, cancellation checks,
// progress throttling, retry handling, and terminal state reconciliation.
func (s *Service) RunTask(ctx context.Context, taskID uuid.UUID, attempt, maxAttempts int, fn TaskWorkFunc) error {
	existing, err := s.repo.GetTaskByID(ctx, taskID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}

	if existing.Status == StatusCancelled || existing.CancelRequestedAt != nil {
		if existing.Status != StatusCancelled {
			if row, cancelErr := s.repo.MarkTaskCancelled(ctx, taskID, CodeTaskCancelled); cancelErr == nil {
				s.emitRowEvent(ctx, &row)
			}
		}
		return nil
	}

	attempt32 := int32(attempt) //nolint:gosec // G115: River attempt counts are small positive ints
	task, err := s.repo.MarkTaskRunning(ctx, taskID, attempt32)
	if err != nil {
		// If cancelled concurrently before marking running, stop cleanly without retrying.
		current, getErr := s.repo.GetTaskByID(ctx, taskID)
		if getErr == nil && (current.Status == StatusCancelled || current.CancelRequestedAt != nil) {
			if current.Status != StatusCancelled {
				if row, cancelErr := s.repo.MarkTaskCancelled(ctx, taskID, CodeTaskCancelled); cancelErr == nil {
					s.emitRowEvent(ctx, &row)
				}
			}
			return nil
		}
		return err
	}
	s.emitRowEvent(ctx, &task)

	reporter := &throttledReporter{
		svc:    s,
		taskID: taskID,
		log:    s.log,
	}

	info := TaskInfo{
		ID:        task.ID,
		TaskType:  task.TaskType,
		QueueName: task.QueueName,
		Title:     task.Title,
		Params:    json.RawMessage(task.Params),
		CreatedBy: task.CreatedBy,
	}
	out, runErr := fn(ctx, info, reporter)
	if runErr != nil {
		return s.handleRunError(ctx, taskID, attempt32, maxAttempts, runErr)
	}

	var resultRaw []byte
	if out.Result != nil {
		marshaled, marshalErr := json.Marshal(out.Result)
		if marshalErr != nil {
			return s.handleRunError(ctx, taskID, attempt32, maxAttempts, fmt.Errorf("marshal task result: %w", marshalErr))
		}
		resultRaw = marshaled
	}

	params := asynctaskdb.MarkTaskSucceededParams{
		ID:     taskID,
		Stage:  out.Stage,
		Result: resultRaw,
	}
	if out.Artifact != nil {
		expiresAt := time.Now().UTC().Add(s.artifactTTL)
		name := out.Artifact.Name
		key := out.Artifact.Key
		mimeType := out.Artifact.Mime
		size := out.Artifact.Size
		params.ArtifactName = &name
		params.ArtifactKey = &key
		params.ArtifactMime = &mimeType
		params.ArtifactSize = &size
		params.ArtifactExpiresAt = &expiresAt
	}

	updated, err := s.repo.MarkTaskSucceeded(ctx, &params)
	if err != nil {
		// Clean up the newly written artifact when the row could not transition to succeeded.
		if out.Artifact != nil && s.store != nil {
			cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			if delErr := s.store.Delete(cleanupCtx, out.Artifact.Key); delErr != nil {
				s.log.WarnContext(cleanupCtx, "cleanup discarded artifact failed", slog.String("key", out.Artifact.Key), slog.Any("error", delErr))
			}
			cancel()
		}
		if isNotFound(err) {
			checkCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			if current, getErr := s.repo.GetTaskByID(checkCtx, taskID); getErr == nil && current.CancelRequestedAt != nil && current.Status != StatusCancelled {
				if row, cancelErr := s.repo.MarkTaskCancelled(checkCtx, taskID, CodeTaskCancelled); cancelErr == nil {
					s.emitRowEvent(checkCtx, &row)
				}
			}
			return nil
		}
		return err
	}
	s.emitRowEvent(ctx, &updated)
	return nil
}

func (s *Service) handleRunError(ctx context.Context, taskID uuid.UUID, attempt int32, maxAttempts int, runErr error) error {
	// Use a detached context when persisting terminal state after context cancellation.
	persistCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()

	var cancelErr *river.JobCancelError
	if errors.As(runErr, &cancelErr) || errors.Is(runErr, context.Canceled) {
		if row, err := s.repo.MarkTaskCancelled(persistCtx, taskID, CodeTaskCancelled); err == nil {
			s.emitRowEvent(persistCtx, &row)
		}
		if errors.As(runErr, &cancelErr) {
			return runErr
		}
		return river.JobCancel(runErr)
	}

	// Check if cancellation was requested while the worker errored.
	if current, err := s.repo.GetTaskByID(persistCtx, taskID); err == nil && current.CancelRequestedAt != nil {
		if row, cancelMarkErr := s.repo.MarkTaskCancelled(persistCtx, taskID, CodeTaskCancelled); cancelMarkErr == nil {
			s.emitRowEvent(persistCtx, &row)
		}
		return river.JobCancel(runErr)
	}

	code := taskErrorCode(runErr)
	if int(attempt) >= maxAttempts {
		if row, err := s.repo.MarkTaskFailed(persistCtx, taskID, code, attempt); err == nil {
			s.emitRowEvent(persistCtx, &row)
		}
		return runErr
	}

	if row, err := s.repo.MarkTaskRetryPending(persistCtx, taskID, code, attempt); err == nil {
		s.emitRowEvent(persistCtx, &row)
	}
	return runErr
}
