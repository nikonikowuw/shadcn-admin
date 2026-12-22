//go:build integration

package auditlog

import (
	"context"
	"encoding/csv"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"tianshu/server/internal/modules"
	"tianshu/server/internal/modules/asynctask"
	"tianshu/server/internal/modules/auditlog/internal/auditlogdb"
	"tianshu/server/internal/platform/config"
	"tianshu/server/internal/platform/i18n"
	platformstorage "tianshu/server/internal/platform/storage"
)

func TestIntegrationAuditLogCSVExport(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	pool := testPool(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	userID := uuid.Must(uuid.NewV7())
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (id, email, display_name, password_hash, status)
		VALUES ($1, $2, 'Exporter', 'not-used', 'active')
	`, userID, "exporter-"+userID.String()[:8]+"@example.com"); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM async_tasks WHERE created_by = $1`, userID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM operation_logs WHERE module = 'export_test_mod'`)
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, userID)
	})

	repo := NewRepo(pool)
	for i := 0; i < 3; i++ {
		if err := repo.InsertOperationLog(ctx, &auditlogdb.InsertOperationLogParams{
			ID:           uuid.Must(uuid.NewV7()),
			RequestID:    "req-export-" + uuid.NewString()[:8],
			Module:       "export_test_mod",
			Action:       "POST /items",
			Method:       "POST",
			Path:         "/api/v1/items",
			Query:        "",
			StatusCode:   201,
			LatencyMs:    12,
			ClientIp:     "127.0.0.1",
			UserAgent:    "test-agent",
			RequestBody:  "{}",
			ErrorMessage: "=SUM(1,2)",
		}); err != nil {
			t.Fatalf("insert operation log: %v", err)
		}
	}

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
	taskSvc := asynctask.NewService(asynctask.NewRepo(pool), store, nil, catalog, time.Hour, log)
	workers := river.NewWorkers()
	RegisterExportWorker(taskSvc, workers, repo, log)

	rt, err := asynctask.NewRuntime(pool, config.TaskConfig{
		WorkerEnabled:      true,
		DefaultConcurrency: 2,
		ExportConcurrency:  2,
		ArtifactDir:        t.TempDir(),
		ArtifactTTL:        time.Hour,
		SSEHeartbeat:       time.Second,
	}, workers, taskSvc, log)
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

	created, err := taskSvc.Enqueue(ctx, &asynctask.EnqueueRequest{
		TaskType:    ExportOperationLogsTaskType,
		Queue:       asynctask.QueueExport,
		Title:       "Test Export",
		Params:      OperationLogExportParams{Module: "export_test_mod"},
		MaxAttempts: 2,
		CreatedBy:   userID,
		BuildArgs: func(taskID uuid.UUID) (river.JobArgs, error) {
			return OperationLogExportArgs{
				TaskID: taskID,
				Params: OperationLogExportParams{Module: "export_test_mod"},
			}, nil
		},
	}, i18n.LocaleEnUS)
	if err != nil {
		t.Fatalf("Enqueue export: %v", err)
	}

	deadline := time.Now().Add(10 * time.Second)
	var done asynctask.TaskDTO
	for time.Now().Before(deadline) {
		done, err = taskSvc.Get(ctx, userID, false, created.ID, i18n.LocaleEnUS)
		if err != nil {
			t.Fatalf("Get export task: %v", err)
		}
		if done.Status == asynctask.StatusSucceeded {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if done.Status != asynctask.StatusSucceeded || !done.HasArtifact {
		t.Fatalf("expected succeeded export with artifact, got %+v", done)
	}

	dl, err := taskSvc.OpenArtifact(ctx, userID, false, created.ID)
	if err != nil {
		t.Fatalf("OpenArtifact: %v", err)
	}
	raw, err := io.ReadAll(dl.Reader)
	_ = dl.Reader.Close()
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}

	content := strings.TrimPrefix(string(raw), "\xEF\xBB\xBF")
	records, err := csv.NewReader(strings.NewReader(content)).ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	// Header + 3 rows
	if len(records) != 4 {
		t.Fatalf("csv rows = %d, want 4", len(records))
	}
	// Last column is error_message, must be escaped against CSV formula injection.
	if got := records[1][len(records[1])-1]; got != "'=SUM(1,2)" {
		t.Fatalf("escaped formula cell = %q, want '=SUM(1,2)", got)
	}
}
