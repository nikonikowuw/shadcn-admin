//go:build integration

package asynctask

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"tianshu/server/internal/modules"
	"tianshu/server/internal/platform/config"
	"tianshu/server/internal/platform/database"
	"tianshu/server/internal/platform/i18n"
	platformstorage "tianshu/server/internal/platform/storage"
	"tianshu/server/migrations"
)

type testEchoArgs struct {
	TaskID  uuid.UUID `json:"task_id"`
	Message string    `json:"message"`
}

func (testEchoArgs) Kind() string { return "test.echo" }

type testEchoWorker struct {
	river.WorkerDefaults[testEchoArgs]
	svc *Service
}

func (w *testEchoWorker) Work(ctx context.Context, job *river.Job[testEchoArgs]) error {
	return w.svc.RunTask(ctx, job.Args.TaskID, job.JobRow, func(ctx context.Context, _ TaskInfo, reporter ProgressReporter) (TaskOutput, error) {
		reporter.Report(ctx, 50, "writing")
		key := uuid.NewString()
		res, err := w.svc.ArtifactStore().Put(ctx, key, bytes.NewReader([]byte(job.Args.Message)), platformstorage.PutOptions{})
		if err != nil {
			return TaskOutput{}, err
		}
		return TaskOutput{
			Stage:  "done",
			Result: map[string]string{"echo": job.Args.Message},
			Artifact: &ArtifactMeta{
				Name: "echo.txt",
				Key:  key,
				Mime: "text/plain",
				Size: res.Size,
			},
		}, nil
	})
}

type testFlakyArgs struct {
	TaskID uuid.UUID `json:"task_id"`
}

func (testFlakyArgs) Kind() string { return "test.flaky" }

type testFlakyWorker struct {
	river.WorkerDefaults[testFlakyArgs]
	svc      *Service
	shouldOk atomic.Bool
}

func (w *testFlakyWorker) Work(ctx context.Context, job *river.Job[testFlakyArgs]) error {
	return w.svc.RunTask(ctx, job.Args.TaskID, job.JobRow, func(_ context.Context, _ TaskInfo, _ ProgressReporter) (TaskOutput, error) {
		if !w.shouldOk.Load() {
			return TaskOutput{}, errors.New("boom")
		}
		return TaskOutput{Stage: "recovered"}, nil
	})
}

func testPoolAndUser(t *testing.T) (*pgxpool.Pool, string, uuid.UUID, uuid.UUID) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping real PostgreSQL integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect test db: %v", err)
	}
	t.Cleanup(pool.Close)

	if err := database.MigrateUp(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate test db: %v", err)
	}

	userA := uuid.Must(uuid.NewV7())
	userB := uuid.Must(uuid.NewV7())
	for _, u := range []struct {
		id    uuid.UUID
		email string
	}{
		{userA, "task-a-" + userA.String()[:8] + "@example.com"},
		{userB, "task-b-" + userB.String()[:8] + "@example.com"},
	} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO users (id, email, display_name, password_hash, status)
			VALUES ($1, $2, 'Task Tester', 'not-used', 'active')
		`, u.id, u.email); err != nil {
			t.Fatalf("insert test user: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM async_tasks WHERE created_by IN ($1, $2)`, userA, userB)
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id IN ($1, $2)`, userA, userB)
	})
	return pool, dsn, userA, userB
}

func waitForTaskStatus(t *testing.T, ctx context.Context, svc *Service, userID, taskID uuid.UUID, want string) TaskDTO {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		dto, err := svc.Get(ctx, userID, true, taskID, i18n.LocaleEnUS)
		if err != nil {
			t.Fatalf("Get task: %v", err)
		}
		if dto.Status == want {
			return dto
		}
		time.Sleep(50 * time.Millisecond)
	}
	dto, _ := svc.Get(ctx, userID, true, taskID, i18n.LocaleEnUS)
	t.Fatalf("timed out waiting for status %q, last=%+v", want, dto)
	return dto
}

func TestIntegrationLifecycleAuthNotifyAndRetry(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	pool, dsn, userA, userB := testPoolAndUser(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	bundles, err := modules.LocaleBundles("asynctask")
	if err != nil {
		t.Fatalf("LocaleBundles: %v", err)
	}
	catalog, err := i18n.NewCatalog(bundles...)
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}

	store, err := platformstorage.NewLocalDiskStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocalDiskStore: %v", err)
	}

	broker := NewBroker(dsn, log)
	go broker.Worker()(ctx)

	repo := NewRepo(pool)
	svc := NewService(repo, store, broker, catalog, time.Hour, log)

	workers := river.NewWorkers()
	river.AddWorker(workers, &testEchoWorker{svc: svc})
	flaky := &testFlakyWorker{svc: svc}
	river.AddWorker(workers, flaky)
	svc.RegisterRetryBuilder("test.flaky", func(_ context.Context, taskID uuid.UUID, _ json.RawMessage) (RetrySpec, error) {
		return RetrySpec{Args: testFlakyArgs{TaskID: taskID}, Queue: QueueDefault, MaxAttempts: 1}, nil
	})

	rt, err := NewRuntime(pool, config.TaskConfig{
		WorkerEnabled:      true,
		DefaultConcurrency: 4,
		ExportConcurrency:  2,
		ArtifactDir:        t.TempDir(),
		ArtifactTTL:        time.Hour,
		SSEHeartbeat:       time.Second,
	}, workers, svc, log)
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	if err := rt.Start(ctx); err != nil {
		t.Fatalf("rt.Start: %v", err)
	}
	t.Cleanup(func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer stopCancel()
		_ = rt.Stop(stopCtx)
	})

	// Subscribe owner before enqueue to verify PG LISTEN/NOTIFY fan-out.
	sub := broker.Subscribe(userA, false)
	defer sub.Close()
	time.Sleep(150 * time.Millisecond)

	// 1. Enqueue echo task and verify artifact + RBAC isolation.
	created, err := svc.Enqueue(ctx, &EnqueueRequest{
		TaskType:    "test.echo",
		Queue:       QueueDefault,
		Title:       "Echo Test",
		Params:      map[string]string{"message": "hello-river"},
		MaxAttempts: 2,
		CreatedBy:   userA,
		BuildArgs: func(taskID uuid.UUID) (river.JobArgs, error) {
			return testEchoArgs{TaskID: taskID, Message: "hello-river"}, nil
		},
	}, i18n.LocaleEnUS)
	if err != nil {
		t.Fatalf("Enqueue echo: %v", err)
	}

	done := waitForTaskStatus(t, ctx, svc, userA, created.ID, StatusSucceeded)
	if !done.HasArtifact || done.Progress != 100 {
		t.Fatalf("unexpected succeeded dto: %+v", done)
	}

	// Non-owner cannot view or download artifact.
	if _, err := svc.Get(ctx, userB, false, created.ID, i18n.LocaleEnUS); err == nil {
		t.Fatal("expected userB Get to be forbidden")
	}
	if _, err := svc.OpenArtifact(ctx, userB, false, created.ID); err == nil {
		t.Fatal("expected userB OpenArtifact to be forbidden")
	}

	// Owner can download artifact.
	dl, err := svc.OpenArtifact(ctx, userA, false, created.ID)
	if err != nil {
		t.Fatalf("OpenArtifact owner: %v", err)
	}
	body, _ := io.ReadAll(dl.Reader)
	_ = dl.Reader.Close()
	if string(body) != "hello-river" {
		t.Fatalf("artifact content = %q, want hello-river", string(body))
	}

	// Cannot cancel succeeded task.
	if _, err := svc.Cancel(ctx, userA, false, created.ID, i18n.LocaleEnUS); err == nil {
		t.Fatal("expected Cancel on succeeded task to fail")
	}

	// Keyword search matches title/task_type while escaping LIKE metacharacters.
	listed, err := svc.List(ctx, userA, false, &TaskListQuery{Search: "echo", Page: 1, Limit: 20}, i18n.LocaleEnUS)
	if err != nil {
		t.Fatalf("List search: %v", err)
	}
	if listed.Pagination.Total != 1 || len(listed.Items) != 1 || listed.Items[0].ID != created.ID {
		t.Fatalf("unexpected search result: %+v", listed)
	}
	none, err := svc.List(ctx, userA, false, &TaskListQuery{Search: "%", Page: 1, Limit: 20}, i18n.LocaleEnUS)
	if err != nil {
		t.Fatalf("List escaped search: %v", err)
	}
	if none.Pagination.Total != 0 {
		t.Fatalf("expected literal %% search to match nothing, got %d", none.Pagination.Total)
	}

	// Verify at least one real PG NOTIFY event arrived for userA.
	select {
	case msg := <-sub.Events:
		if msg.Type != "task" || msg.Event.ID != created.ID {
			t.Fatalf("unexpected sse event: %+v", msg)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("expected PG LISTEN/NOTIFY event for echo task")
	}

	// 2. Flaky task fails after maxAttempts=1, then succeeds on manual retry.
	flakyTask, err := svc.Enqueue(ctx, &EnqueueRequest{
		TaskType:    "test.flaky",
		Queue:       QueueDefault,
		Title:       "Flaky Test",
		MaxAttempts: 1,
		CreatedBy:   userA,
		BuildArgs: func(taskID uuid.UUID) (river.JobArgs, error) {
			return testFlakyArgs{TaskID: taskID}, nil
		},
	}, i18n.LocaleEnUS)
	if err != nil {
		t.Fatalf("Enqueue flaky: %v", err)
	}

	failed := waitForTaskStatus(t, ctx, svc, userA, flakyTask.ID, StatusFailed)
	if failed.ErrorCode == nil || *failed.ErrorCode != CodeTaskExecutionFailed {
		t.Fatalf("unexpected failed error code: %+v", failed.ErrorCode)
	}

	flaky.shouldOk.Store(true)
	if _, err := svc.Retry(ctx, userA, false, flakyTask.ID, i18n.LocaleEnUS); err != nil {
		t.Fatalf("Retry flaky: %v", err)
	}
	waitForTaskStatus(t, ctx, svc, userA, flakyTask.ID, StatusSucceeded)

	// 3. Expired artifact cleanup deletes file and clears key.
	past := time.Now().UTC().Add(-time.Minute)
	if _, err := pool.Exec(ctx, `UPDATE async_tasks SET artifact_expires_at = $2 WHERE id = $1`, created.ID, past); err != nil {
		t.Fatalf("expire artifact: %v", err)
	}
	svc.cleanupExpiredArtifacts(ctx)
	if _, err := svc.OpenArtifact(ctx, userA, false, created.ID); err == nil {
		t.Fatal("expected expired artifact OpenArtifact to fail")
	}
}

func TestIntegrationReconcileTerminalRiverJobs(t *testing.T) {
	ctx := context.Background()
	pool, _, owner, _ := testPoolAndUser(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	repo := NewRepo(pool)
	svc := NewService(repo, nil, nil, nil, time.Hour, log)
	if _, err := NewRuntime(pool, config.TaskConfig{}, nil, svc, log); err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	svc.RegisterRetryBuilder("test.flaky", func(_ context.Context, taskID uuid.UUID, _ json.RawMessage) (RetrySpec, error) {
		return RetrySpec{Args: testFlakyArgs{TaskID: taskID}, Queue: QueueDefault, MaxAttempts: 1}, nil
	})

	enqueue := func() (uuid.UUID, int64) {
		t.Helper()
		dto, err := svc.Enqueue(ctx, &EnqueueRequest{
			TaskType: "test.flaky", Queue: QueueDefault, Title: "Recovery Test", CreatedBy: owner, MaxAttempts: 1,
			BuildArgs: func(id uuid.UUID) (river.JobArgs, error) { return testFlakyArgs{TaskID: id}, nil },
		}, i18n.LocaleEnUS)
		if err != nil {
			t.Fatalf("enqueue task: %v", err)
		}
		t.Cleanup(func() {
			if _, cleanupErr := pool.Exec(context.Background(), `DELETE FROM river_job WHERE kind = 'test.flaky' AND args->>'task_id' = $1`, dto.ID.String()); cleanupErr != nil {
				t.Errorf("clean River jobs: %v", cleanupErr)
			}
		})
		row, err := repo.GetTaskByID(ctx, dto.ID)
		if err != nil || row.RiverJobID == nil {
			t.Fatalf("get River job ID: row=%+v err=%v", row, err)
		}
		return dto.ID, *row.RiverJobID
	}
	assertState := func(id uuid.UUID, status string) {
		t.Helper()
		row, err := repo.GetTaskByID(ctx, id)
		if err != nil || row.Status != status {
			t.Fatalf("task %s status = %q, want %q (err=%v)", id, row.Status, status, err)
		}
	}

	discarded, discardedJob := enqueue()
	if _, err := repo.MarkTaskRunning(ctx, discarded, discardedJob, 1); err != nil {
		t.Fatalf("mark running: %v", err)
	}
	// Model River's final-attempt crash recovery without an application callback.
	if _, err := pool.Exec(ctx, `UPDATE river_job SET state = 'discarded', attempt = 1, finalized_at = NOW() WHERE id = $1`, discardedJob); err != nil {
		t.Fatalf("discard River job: %v", err)
	}
	cancelled, cancelledJob := enqueue()
	if _, err := pool.Exec(ctx, `UPDATE river_job SET state = 'cancelled', finalized_at = NOW() WHERE id = $1`, cancelledJob); err != nil {
		t.Fatalf("cancel River job: %v", err)
	}
	orphaned, orphanedJob := enqueue()
	if _, err := pool.Exec(ctx, `DELETE FROM river_job WHERE id = $1`, orphanedJob); err != nil {
		t.Fatalf("remove orphaned River job: %v", err)
	}
	active, _ := enqueue()

	rows, err := repo.ReconcileTerminalJobs(ctx, 1)
	if err != nil || len(rows) != 1 || rows[0].ID != discarded || rows[0].Status != StatusFailed || rows[0].FinishedAt == nil {
		t.Fatalf("bounded reconciliation = %+v, err=%v", rows, err)
	}
	assertState(cancelled, StatusPending)
	if err := svc.reconcileTerminalJobs(ctx); err != nil {
		t.Fatalf("reconcile remaining tasks: %v", err)
	}
	assertState(cancelled, StatusCancelled)
	assertState(orphaned, StatusFailed)
	assertState(active, StatusPending)

	if _, err := svc.Retry(ctx, owner, false, discarded, i18n.LocaleEnUS); err != nil {
		t.Fatalf("retry reconciled task: %v", err)
	}
	encodedArgs, err := json.Marshal(testFlakyArgs{TaskID: discarded})
	if err != nil {
		t.Fatalf("marshal old job args: %v", err)
	}
	oldJob := &rivertype.JobRow{ID: discardedJob, Attempt: 1, MaxAttempts: 1, EncodedArgs: encodedArgs}
	(&riverErrorHandler{svc: svc, log: log}).HandleError(ctx, oldJob, errors.New("late failure"))
	if err := svc.RunTask(ctx, discarded, oldJob, func(context.Context, TaskInfo, ProgressReporter) (TaskOutput, error) {
		t.Fatal("stale worker ran after retry")
		return TaskOutput{}, nil
	}); err != nil {
		t.Fatalf("stale worker returned error: %v", err)
	}
	if err := svc.reconcileTerminalJobs(ctx); err != nil {
		t.Fatalf("reconcile after retry: %v", err)
	}
	assertState(discarded, StatusPending)
}
