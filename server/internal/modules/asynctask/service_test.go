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
	"github.com/riverqueue/river/rivertype"

	"tianshu/server/internal/modules/asynctask/internal/asynctaskdb"
	"tianshu/server/internal/platform/apperr"
	platformstorage "tianshu/server/internal/platform/storage"
)

type fakeTaskStore struct {
	task                 asynctaskdb.AsyncTask
	getErr               error
	markCancelledErr     error
	markRetryErr         error
	markFailedErr        error
	markSucceededErr     error
	requestCancelErr     error
	reserveErr           error
	terminalCleanupErr   error
	markFailedCancelRace bool
	expiredBatches       [][]asynctaskdb.ListExpiredArtifactsRow
	expiredBatchIndex    int
	clearErr             error
	clearedKeys          []string
	reservedKeys         []string
	notified             []Event

	runningCalls   atomic.Int32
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

func (f *fakeTaskStore) MarkTaskRunning(_ context.Context, _ uuid.UUID, _ int64, _ int32) (asynctaskdb.AsyncTask, error) {
	f.runningCalls.Add(1)
	return f.task, nil
}

func (f *fakeTaskStore) UpdateTaskProgress(_ context.Context, _ uuid.UUID, _ int64, _ int16, _ string) (asynctaskdb.AsyncTask, error) {
	return f.task, nil
}

func (f *fakeTaskStore) MarkTaskSucceeded(_ context.Context, _ *asynctaskdb.MarkTaskSucceededParams) (asynctaskdb.AsyncTask, error) {
	if f.markSucceededErr != nil {
		return asynctaskdb.AsyncTask{}, f.markSucceededErr
	}
	return f.task, nil
}

func (f *fakeTaskStore) MarkTaskRetryPending(_ context.Context, _ uuid.UUID, _ int64, errorCode string, attempt int32) (asynctaskdb.AsyncTask, error) {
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

func (f *fakeTaskStore) MarkTaskFailed(_ context.Context, _ uuid.UUID, _ int64, errorCode string, attempt int32) (asynctaskdb.AsyncTask, error) {
	f.failedCalls.Add(1)
	if f.markFailedErr != nil {
		return asynctaskdb.AsyncTask{}, f.markFailedErr
	}
	row := f.task
	if f.markFailedCancelRace {
		now := time.Now().UTC()
		row.CancelRequestedAt = &now
	}
	if row.CancelRequestedAt != nil {
		row.Status = StatusCancelled
		errorCode = CodeTaskCancelled
	} else {
		row.Status = StatusFailed
	}
	row.ErrorCode = &errorCode
	row.Attempt = attempt
	f.task = row
	return row, nil
}

func (f *fakeTaskStore) MarkTaskCancelled(_ context.Context, _ uuid.UUID, _ int64, errorCode string) (asynctaskdb.AsyncTask, error) {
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

func (f *fakeTaskStore) ReconcileTerminalJobs(context.Context, int32) ([]asynctaskdb.AsyncTask, error) {
	return nil, nil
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

func (f *fakeTaskStore) ReserveTaskArtifact(_ context.Context, id uuid.UUID, _ int64, key string) error {
	if f.reserveErr != nil {
		return f.reserveErr
	}
	if f.task.ID != id || f.task.Status != StatusRunning || f.task.CancelRequestedAt != nil {
		return pgx.ErrNoRows
	}
	if f.task.ArtifactKey != nil && *f.task.ArtifactKey != key {
		return pgx.ErrNoRows
	}
	f.task.ArtifactKey = &key
	f.task.ArtifactName = nil
	f.task.ArtifactMime = nil
	f.task.ArtifactSize = nil
	f.task.ArtifactExpiresAt = nil
	f.reservedKeys = append(f.reservedKeys, key)
	return nil
}

func (f *fakeTaskStore) CleanupTerminalArtifact(ctx context.Context, id uuid.UUID, key string, cutoff time.Time, deleteArtifact func(context.Context) error) (bool, error) {
	if f.terminalCleanupErr != nil {
		return false, f.terminalCleanupErr
	}
	if f.task.ID != id || (f.task.Status != StatusFailed && f.task.Status != StatusCancelled) || f.task.UpdatedAt.After(cutoff) || f.task.ArtifactKey == nil || *f.task.ArtifactKey != key {
		return false, nil
	}
	if err := deleteArtifact(ctx); err != nil {
		return false, err
	}
	f.task.ArtifactKey = nil
	return true, nil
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

func (s *stubArtifactStore) Driver() string { return "stub" }

func (s *stubArtifactStore) Put(_ context.Context, key string, r io.Reader, opts platformstorage.PutOptions) (platformstorage.PutResult, error) {
	var b []byte
	var err error
	if opts.MaxBytes > 0 {
		b, err = io.ReadAll(io.LimitReader(r, opts.MaxBytes+1))
		if err == nil && int64(len(b)) > opts.MaxBytes {
			return platformstorage.PutResult{}, platformstorage.ErrTooLarge
		}
	} else {
		b, err = io.ReadAll(r)
	}
	if err != nil {
		return platformstorage.PutResult{}, err
	}
	s.data[key] = b
	return platformstorage.PutResult{Key: key, Size: int64(len(b))}, nil
}

func (s *stubArtifactStore) Open(_ context.Context, key string) (io.ReadCloser, error) {
	b, ok := s.data[key]
	if !ok {
		return nil, platformstorage.ErrNotFound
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

func (s *stubArtifactStore) Stat(_ context.Context, key string) (platformstorage.ObjectInfo, error) {
	b, ok := s.data[key]
	if !ok {
		return platformstorage.ObjectInfo{}, platformstorage.ErrNotFound
	}
	return platformstorage.ObjectInfo{Key: key, Size: int64(len(b))}, nil
}

func newTestService(repo taskStore, store platformstorage.Store) *Service {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return &Service{
		repo:          repo,
		store:         store,
		log:           log,
		artifactTTL:   time.Hour,
		retryBuilders: make(map[string]RetryBuilder),
	}
}

func TestRunTaskNonRetryableErrorMarksFailedAndCancelsJob(t *testing.T) {
	taskID := uuid.New()
	jobID := int64(1)
	repo := &fakeTaskStore{
		task: asynctaskdb.AsyncTask{
			ID:         taskID,
			RiverJobID: &jobID,
			Status:     StatusPending,
		},
	}
	svc := newTestService(repo, nil)
	domainErr := apperr.New(413, "AUDIT_EXPORT_TOO_LARGE", "too large")

	err := svc.RunTask(context.Background(), taskID, &rivertype.JobRow{ID: jobID, Attempt: 1, MaxAttempts: 3}, func(context.Context, TaskInfo, ProgressReporter) (TaskOutput, error) {
		return TaskOutput{}, NonRetryableError(domainErr)
	})
	var cancelErr *river.JobCancelError
	if !errors.As(err, &cancelErr) {
		t.Fatalf("expected river.JobCancelError to stop retries, got %T (%v)", err, err)
	}
	if repo.task.Status != StatusFailed {
		t.Fatalf("task status = %q, want %q", repo.task.Status, StatusFailed)
	}
	if repo.task.ErrorCode == nil || *repo.task.ErrorCode != "AUDIT_EXPORT_TOO_LARGE" {
		t.Fatalf("error_code = %v, want AUDIT_EXPORT_TOO_LARGE", repo.task.ErrorCode)
	}
	if repo.retryCalls.Load() != 0 || repo.cancelledCalls.Load() != 0 || repo.failedCalls.Load() != 1 {
		t.Fatalf("unexpected calls: retry=%d cancelled=%d failed=%d", repo.retryCalls.Load(), repo.cancelledCalls.Load(), repo.failedCalls.Load())
	}
}

func TestArtifactIsUnavailableUntilTaskIsFinalized(t *testing.T) {
	taskID := uuid.New()
	userID := uuid.New()
	artifactName := "export.csv"
	artifactKey := "audit-operation-logs/" + taskID.String()
	artifactMime := "text/csv"
	artifactSize := int64(3)
	futureExpiry := time.Now().UTC().Add(time.Hour)
	row := asynctaskdb.AsyncTask{
		ID:                taskID,
		Status:            StatusRunning,
		CreatedBy:         &userID,
		ArtifactName:      &artifactName,
		ArtifactKey:       &artifactKey,
		ArtifactMime:      &artifactMime,
		ArtifactSize:      &artifactSize,
		ArtifactExpiresAt: &futureExpiry,
	}
	repo := &fakeTaskStore{task: row}
	store := &stubArtifactStore{data: map[string][]byte{artifactKey: []byte("csv")}}
	svc := newTestService(repo, store)

	dto := svc.toDTO(&row, "")
	if dto.HasArtifact || dto.ArtifactName != nil || dto.ArtifactMime != nil || dto.ArtifactSize != nil || dto.ArtifactExpiresAt != nil {
		t.Fatalf("running task exposed artifact metadata: %+v", dto)
	}
	if _, err := svc.OpenArtifact(context.Background(), userID, false, taskID); !apperr.HasCode(err, CodeArtifactNotFound) {
		t.Fatalf("OpenArtifact running task error = %v, want artifact not found", err)
	}

	row.Status = StatusSucceeded
	row.ArtifactExpiresAt = nil
	repo.task = row
	if _, err := svc.OpenArtifact(context.Background(), userID, false, taskID); !apperr.HasCode(err, CodeArtifactNotFound) {
		t.Fatalf("OpenArtifact unfinalized task error = %v, want artifact not found", err)
	}

	row.ArtifactExpiresAt = &futureExpiry
	repo.task = row
	opened, err := svc.OpenArtifact(context.Background(), userID, false, taskID)
	if err != nil {
		t.Fatalf("OpenArtifact finalized task: %v", err)
	}
	_ = opened.Reader.Close()
}

func TestHandleRunErrorContextCanceledVsUserCancel(t *testing.T) {
	taskID := uuid.New()
	jobID := int64(1)

	t.Run("shutdown or internal context.Canceled retries when user did not cancel", func(t *testing.T) {
		repo := &fakeTaskStore{
			task: asynctaskdb.AsyncTask{ID: taskID, RiverJobID: &jobID, Status: StatusRunning},
		}
		svc := newTestService(repo, nil)

		retErr := svc.handleRunError(context.Background(), taskID, jobID, 1, 3, context.Canceled)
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
			task: asynctaskdb.AsyncTask{ID: taskID, RiverJobID: &jobID, Status: StatusRunning, CancelRequestedAt: &now},
		}
		svc := newTestService(repo, nil)

		retErr := svc.handleRunError(context.Background(), taskID, jobID, 1, 3, context.Canceled)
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
			task: asynctaskdb.AsyncTask{ID: taskID, RiverJobID: &jobID, Status: StatusRunning},
		}
		svc := newTestService(repo, nil)

		orig := river.JobCancel(errors.New("stop"))
		retErr := svc.handleRunError(context.Background(), taskID, jobID, 1, 3, orig)
		var cancelErr *river.JobCancelError
		if !errors.As(retErr, &cancelErr) {
			t.Fatalf("expected JobCancelError, got %v", retErr)
		}
		if repo.cancelledCalls.Load() != 1 {
			t.Fatalf("expected 1 MarkTaskCancelled call, got %d", repo.cancelledCalls.Load())
		}
	})

	t.Run("cancellation racing final failure is atomically reported as cancelled", func(t *testing.T) {
		repo := &fakeTaskStore{
			task:                 asynctaskdb.AsyncTask{ID: taskID, RiverJobID: &jobID, Status: StatusRunning},
			markFailedCancelRace: true,
		}
		svc := newTestService(repo, nil)

		retErr := svc.handleRunError(context.Background(), taskID, jobID, 3, 3, errors.New("worker failed"))
		var cancelErr *river.JobCancelError
		if !errors.As(retErr, &cancelErr) {
			t.Fatalf("expected JobCancelError after racing cancellation, got %v", retErr)
		}
		if repo.task.Status != StatusCancelled {
			t.Fatalf("task status = %q, want %q", repo.task.Status, StatusCancelled)
		}
	})

	t.Run("final attempt marks task failed with AppError code", func(t *testing.T) {
		repo := &fakeTaskStore{
			task: asynctaskdb.AsyncTask{ID: taskID, RiverJobID: &jobID, Status: StatusRunning},
		}
		svc := newTestService(repo, nil)

		runErr := apperr.BadRequest("CUSTOM_ERR", "bad input")
		_ = svc.handleRunError(context.Background(), taskID, jobID, 3, 3, runErr)
		if repo.failedCalls.Load() != 1 {
			t.Fatalf("expected 1 MarkTaskFailed call, got %d", repo.failedCalls.Load())
		}
		if repo.task.ErrorCode == nil || *repo.task.ErrorCode != "CUSTOM_ERR" {
			t.Fatalf("expected error code CUSTOM_ERR, got %v", repo.task.ErrorCode)
		}
	})
}

func TestRunTaskNoOpsWhenRiverRetriesSucceededTask(t *testing.T) {
	taskID := uuid.New()
	jobID := int64(1)
	repo := &fakeTaskStore{task: asynctaskdb.AsyncTask{ID: taskID, RiverJobID: &jobID, Status: StatusSucceeded}}
	svc := newTestService(repo, nil)
	workerCalls := 0

	err := svc.RunTask(context.Background(), taskID, &rivertype.JobRow{ID: jobID, Attempt: 2, MaxAttempts: 3}, func(context.Context, TaskInfo, ProgressReporter) (TaskOutput, error) {
		workerCalls++
		return TaskOutput{}, nil
	})
	if err != nil {
		t.Fatalf("RunTask for succeeded task: %v", err)
	}
	if workerCalls != 0 || repo.runningCalls.Load() != 0 {
		t.Fatalf("succeeded task reran: worker calls=%d, MarkTaskRunning calls=%d", workerCalls, repo.runningCalls.Load())
	}
}

func TestRunTaskLeavesArtifactWhenSuccessCommitOutcomeIsUnknown(t *testing.T) {
	taskID := uuid.New()
	jobID := int64(1)
	key := "audit-operation-logs/" + taskID.String()
	repo := &fakeTaskStore{
		task:             asynctaskdb.AsyncTask{ID: taskID, RiverJobID: &jobID, Status: StatusRunning},
		markSucceededErr: errors.New("database response lost after commit"),
	}
	store := &stubArtifactStore{data: map[string][]byte{}}
	svc := newTestService(repo, store)

	err := svc.RunTask(context.Background(), taskID, &rivertype.JobRow{ID: jobID, Attempt: 1, MaxAttempts: 3}, func(ctx context.Context, _ TaskInfo, _ ProgressReporter) (TaskOutput, error) {
		if _, putErr := store.Put(ctx, key, bytes.NewBufferString("csv"), platformstorage.PutOptions{}); putErr != nil {
			return TaskOutput{}, putErr
		}
		return TaskOutput{Artifact: &ArtifactMeta{
			Name: "export.csv",
			Key:  key,
			Mime: "text/csv",
			Size: 3,
		}}, nil
	})
	if err == nil {
		t.Fatal("expected MarkTaskSucceeded error")
	}
	if got := string(store.data[key]); got != "csv" {
		t.Fatalf("artifact after uncertain commit = %q, want it preserved", got)
	}
}

func TestCleanupTerminalArtifactIntentRechecksTaskState(t *testing.T) {
	taskID := uuid.New()
	key := "audit-operation-logs/" + taskID.String()
	staleUpdatedAt := time.Now().UTC().Add(-25 * time.Hour)

	t.Run("stale terminal task deletes and clears its artifact", func(t *testing.T) {
		repo := &fakeTaskStore{
			task: asynctaskdb.AsyncTask{
				ID:          taskID,
				Status:      StatusFailed,
				ArtifactKey: &key,
				UpdatedAt:   staleUpdatedAt,
			},
			expiredBatches: [][]asynctaskdb.ListExpiredArtifactsRow{{{
				ID:          taskID,
				ArtifactKey: &key,
				IsTerminal:  true,
			}}},
		}
		store := &stubArtifactStore{data: map[string][]byte{key: []byte("csv")}}
		svc := newTestService(repo, store)

		svc.cleanupExpiredArtifacts(context.Background())
		if _, exists := store.data[key]; exists {
			t.Fatal("expected terminal artifact to be deleted")
		}
		if repo.task.ArtifactKey != nil {
			t.Fatalf("terminal artifact intent remains: %q", *repo.task.ArtifactKey)
		}
	})

	t.Run("task changed after listing, so artifact is preserved", func(t *testing.T) {
		recentUpdatedAt := time.Now().UTC()
		repo := &fakeTaskStore{
			task: asynctaskdb.AsyncTask{
				ID:          taskID,
				Status:      StatusCancelled,
				ArtifactKey: &key,
				UpdatedAt:   recentUpdatedAt,
			},
			expiredBatches: [][]asynctaskdb.ListExpiredArtifactsRow{{{
				ID:          taskID,
				ArtifactKey: &key,
				IsTerminal:  true,
			}}},
		}
		store := &stubArtifactStore{data: map[string][]byte{key: []byte("csv")}}
		svc := newTestService(repo, store)

		svc.cleanupExpiredArtifacts(context.Background())
		if _, exists := store.data[key]; !exists {
			t.Fatal("artifact was deleted after task state changed")
		}
		if repo.task.ArtifactKey == nil || *repo.task.ArtifactKey != key {
			t.Fatalf("terminal artifact intent changed: %v", repo.task.ArtifactKey)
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
