package asynctask

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"tianshu/server/internal/modules/asynctask/internal/asynctaskdb"
	"tianshu/server/internal/platform/apperr"
)

type fakeTaskStore struct {
	task              asynctaskdb.AsyncTask
	getErr            error
	markCancelledErr  error
	markRetryErr      error
	markFailedErr     error
	requestCancelErr  error
	expiredBatches    [][]asynctaskdb.ListExpiredArtifactsRow
	expiredBatchIndex int
	clearErr          error
	clearedKeys       []string
	notified          []Event

	cancelledCalls atomic.Int32
	retryCalls     atomic.Int32
	failedCalls    atomic.Int32
}

func (f *fakeTaskStore) Pool() *pgxpool.Pool { return nil }
func (f *fakeTaskStore) InsertTaskTx(_ context.Context, _ pgx.Tx, _ *asynctaskdb.InsertTaskParams) (asynctaskdb.AsyncTask, error) {
	return f.task, nil
}

func (f *fakeTaskStore) SetTaskRiverJobIDTx(_ context.Context, _ pgx.Tx, _ uuid.UUID, _ int64) error {
	return nil
}

func (f *fakeTaskStore) GetTaskByID(_ context.Context, _ uuid.UUID) (asynctaskdb.AsyncTask, error) {
	if f.getErr != nil {
		return asynctaskdb.AsyncTask{}, f.getErr
	}
	return f.task, nil
}

func (f *fakeTaskStore) MarkTaskRunning(_ context.Context, _ uuid.UUID, _ int32) (asynctaskdb.AsyncTask, error) {
	return f.task, nil
}

func (f *fakeTaskStore) UpdateTaskProgress(_ context.Context, _ uuid.UUID, _ int16, _ string) (asynctaskdb.AsyncTask, error) {
	return f.task, nil
}

func (f *fakeTaskStore) MarkTaskSucceeded(_ context.Context, _ *asynctaskdb.MarkTaskSucceededParams) (asynctaskdb.AsyncTask, error) {
	return f.task, nil
}

func (f *fakeTaskStore) MarkTaskRetryPending(_ context.Context, _ uuid.UUID, errorCode string, attempt int32) (asynctaskdb.AsyncTask, error) {
	f.retryCalls.Add(1)
	if f.markRetryErr != nil {
		return asynctaskdb.AsyncTask{}, f.markRetryErr
	}
	row := f.task
	row.Status = StatusPending
	row.ErrorCode = &errorCode
	row.Attempt = attempt
	f.task = row
	return row, nil
}

func (f *fakeTaskStore) MarkTaskFailed(_ context.Context, _ uuid.UUID, errorCode string, attempt int32) (asynctaskdb.AsyncTask, error) {
	f.failedCalls.Add(1)
	if f.markFailedErr != nil {
		return asynctaskdb.AsyncTask{}, f.markFailedErr
	}
	row := f.task
	row.Status = StatusFailed
	row.ErrorCode = &errorCode
	row.Attempt = attempt
	f.task = row
	return row, nil
}

func (f *fakeTaskStore) MarkTaskCancelled(_ context.Context, _ uuid.UUID, errorCode string) (asynctaskdb.AsyncTask, error) {
	f.cancelledCalls.Add(1)
	if f.markCancelledErr != nil {
		return asynctaskdb.AsyncTask{}, f.markCancelledErr
	}
	row := f.task
	row.Status = StatusCancelled
	row.ErrorCode = &errorCode
	f.task = row
	return row, nil
}

func (f *fakeTaskStore) RequestCancelTask(_ context.Context, _ uuid.UUID) (asynctaskdb.AsyncTask, error) {
	if f.requestCancelErr != nil {
		return asynctaskdb.AsyncTask{}, f.requestCancelErr
	}
	now := time.Now().UTC()
	row := f.task
	row.CancelRequestedAt = &now
	if row.Status == StatusPending {
		row.Status = StatusCancelled
	}
	f.task = row
	return row, nil
}

func (f *fakeTaskStore) ResetTaskForRetryTx(_ context.Context, _ pgx.Tx, _ asynctaskdb.ResetTaskForRetryParams) (asynctaskdb.AsyncTask, error) {
	return f.task, nil
}

func (f *fakeTaskStore) ListExpiredArtifacts(_ context.Context, _ time.Time, _ int32) ([]asynctaskdb.ListExpiredArtifactsRow, error) {
	if f.expiredBatchIndex >= len(f.expiredBatches) {
		return nil, nil
	}
	batch := f.expiredBatches[f.expiredBatchIndex]
	f.expiredBatchIndex++
	return batch, nil
}

func (f *fakeTaskStore) ClearExpiredArtifact(_ context.Context, _ uuid.UUID, key string) error {
	if f.clearErr != nil {
		return f.clearErr
	}
	f.clearedKeys = append(f.clearedKeys, key)
	return nil
}

func (f *fakeTaskStore) ListTasks(_ context.Context, _ *TaskListFilter) ([]asynctaskdb.AsyncTask, int64, error) {
	return nil, 0, nil
}

func (f *fakeTaskStore) Notify(_ context.Context, ev *Event) error {
	f.notified = append(f.notified, *ev)
	return nil
}

func (f *fakeTaskStore) NotifyTx(_ context.Context, _ pgx.Tx, ev *Event) error {
	f.notified = append(f.notified, *ev)
	return nil
}

type stubArtifactStore struct {
	data      map[string][]byte
	deleteErr error
}

func (s *stubArtifactStore) Put(_ context.Context, key string, r io.Reader) (int64, error) {
	b, err := io.ReadAll(r)
	if err != nil {
		return 0, err
	}
	s.data[key] = b
	return int64(len(b)), nil
}

func (s *stubArtifactStore) Open(_ context.Context, key string) (io.ReadCloser, error) {
	b, ok := s.data[key]
	if !ok {
		return nil, errors.New("not found")
	}
	return io.NopCloser(bytes.NewReader(b)), nil
}

func (s *stubArtifactStore) Delete(_ context.Context, key string) error {
	if s.deleteErr != nil {
		return s.deleteErr
	}
	delete(s.data, key)
	return nil
}

func newTestService(repo taskStore, store ArtifactStore) *Service {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return &Service{
		repo:          repo,
		store:         store,
		log:           log,
		artifactTTL:   time.Hour,
		retryBuilders: make(map[string]RetryBuilder),
	}
}

func TestHandleRunErrorContextCanceledVsUserCancel(t *testing.T) {
	taskID := uuid.New()

	t.Run("shutdown or internal context.Canceled retries when user did not cancel", func(t *testing.T) {
		repo := &fakeTaskStore{
			task: asynctaskdb.AsyncTask{ID: taskID, Status: StatusRunning},
		}
		svc := newTestService(repo, nil)

		retErr := svc.handleRunError(context.Background(), taskID, 1, 3, context.Canceled)
		if !errors.Is(retErr, context.Canceled) {
			t.Fatalf("expected raw context.Canceled for River retry, got %v", retErr)
		}
		var cancelErr *river.JobCancelError
		if errors.As(retErr, &cancelErr) {
			t.Fatalf("must not wrap context.Canceled in JobCancelError without CancelRequestedAt")
		}
		if repo.cancelledCalls.Load() != 0 {
			t.Fatalf("expected no MarkTaskCancelled calls, got %d", repo.cancelledCalls.Load())
		}
		if repo.retryCalls.Load() != 1 {
			t.Fatalf("expected 1 MarkTaskRetryPending call, got %d", repo.retryCalls.Load())
		}
	})

	t.Run("context.Canceled permanently cancels when user requested cancel", func(t *testing.T) {
		now := time.Now().UTC()
		repo := &fakeTaskStore{
			task: asynctaskdb.AsyncTask{ID: taskID, Status: StatusRunning, CancelRequestedAt: &now},
		}
		svc := newTestService(repo, nil)

		retErr := svc.handleRunError(context.Background(), taskID, 1, 3, context.Canceled)
		var cancelErr *river.JobCancelError
		if !errors.As(retErr, &cancelErr) {
			t.Fatalf("expected JobCancelError when CancelRequestedAt is set, got %v", retErr)
		}
		if repo.cancelledCalls.Load() != 1 {
			t.Fatalf("expected 1 MarkTaskCancelled call, got %d", repo.cancelledCalls.Load())
		}
	})

	t.Run("explicit river.JobCancel marks task cancelled", func(t *testing.T) {
		repo := &fakeTaskStore{
			task: asynctaskdb.AsyncTask{ID: taskID, Status: StatusRunning},
		}
		svc := newTestService(repo, nil)

		orig := river.JobCancel(errors.New("stop"))
		retErr := svc.handleRunError(context.Background(), taskID, 1, 3, orig)
		var cancelErr *river.JobCancelError
		if !errors.As(retErr, &cancelErr) {
			t.Fatalf("expected JobCancelError, got %v", retErr)
		}
		if repo.cancelledCalls.Load() != 1 {
			t.Fatalf("expected 1 MarkTaskCancelled call, got %d", repo.cancelledCalls.Load())
		}
	})

	t.Run("final attempt marks task failed with AppError code", func(t *testing.T) {
		repo := &fakeTaskStore{
			task: asynctaskdb.AsyncTask{ID: taskID, Status: StatusRunning},
		}
		svc := newTestService(repo, nil)

		runErr := apperr.BadRequest("CUSTOM_ERR", "bad input")
		_ = svc.handleRunError(context.Background(), taskID, 3, 3, runErr)
		if repo.failedCalls.Load() != 1 {
			t.Fatalf("expected 1 MarkTaskFailed call, got %d", repo.failedCalls.Load())
		}
		if repo.task.ErrorCode == nil || *repo.task.ErrorCode != "CUSTOM_ERR" {
			t.Fatalf("expected error code CUSTOM_ERR, got %v", repo.task.ErrorCode)
		}
	})
}

func TestCleanupExpiredArtifactsDrainsAllBatchesAndStopsOnNoProgress(t *testing.T) {
	makeBatch := func(n int) []asynctaskdb.ListExpiredArtifactsRow {
		out := make([]asynctaskdb.ListExpiredArtifactsRow, n)
		for i := range n {
			k := uuid.NewString()
			out[i] = asynctaskdb.ListExpiredArtifactsRow{
				ID:          uuid.New(),
				ArtifactKey: &k,
			}
		}
		return out
	}

	batch1 := makeBatch(expiredArtifactBatchSize)
	batch2 := makeBatch(5)
	repo := &fakeTaskStore{expiredBatches: [][]asynctaskdb.ListExpiredArtifactsRow{batch1, batch2}}
	store := &stubArtifactStore{data: map[string][]byte{}}
	svc := newTestService(repo, store)

	svc.cleanupExpiredArtifacts(context.Background())
	if got := len(repo.clearedKeys); got != expiredArtifactBatchSize+5 {
		t.Fatalf("clearedKeys = %d, want %d", got, expiredArtifactBatchSize+5)
	}
	if repo.expiredBatchIndex != 2 {
		t.Fatalf("expected 2 batch queries, got %d", repo.expiredBatchIndex)
	}

	// If every delete in a full batch fails, cleanup stops instead of spinning forever.
	failBatch := makeBatch(expiredArtifactBatchSize)
	failRepo := &fakeTaskStore{expiredBatches: [][]asynctaskdb.ListExpiredArtifactsRow{failBatch, batch2}}
	failStore := &stubArtifactStore{data: map[string][]byte{}, deleteErr: errors.New("disk error")}
	failSvc := newTestService(failRepo, failStore)

	failSvc.cleanupExpiredArtifacts(context.Background())
	if failRepo.expiredBatchIndex != 1 {
		t.Fatalf("expected cleanup to stop after zero-progress batch, queried %d batches", failRepo.expiredBatchIndex)
	}
}
