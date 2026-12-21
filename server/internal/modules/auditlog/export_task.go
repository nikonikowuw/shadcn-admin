package auditlog

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"tianshu/server/internal/modules/asynctask"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/i18n"
	"tianshu/server/internal/platform/security"
	platformstorage "tianshu/server/internal/platform/storage"
)

// ExportOperationLogsTaskType is the stable task type / River job kind for audit log CSV exports.
const ExportOperationLogsTaskType = "audit_log.export_operations"

const (
	exportBatchSize     = 500
	maxAuditExportBytes = int64(256 << 20)
)

// ExportOperationLogsRequest specifies optional filters for an async CSV export job.
type ExportOperationLogsRequest struct {
	Search  string `json:"search" validate:"omitempty,max=100"`
	Module  string `json:"module" validate:"omitempty,max=64"`
	Method  string `json:"method" validate:"omitempty,oneof=GET POST PUT PATCH DELETE get post put patch delete"`
	Status  string `json:"status" validate:"omitempty,oneof=success failed SUCCESS FAILED"`
	StartAt string `json:"start_at" validate:"omitempty,max=64"`
	EndAt   string `json:"end_at" validate:"omitempty,max=64"`
}

// OperationLogExportParams is stored in async_tasks.params and passed to River retries.
type OperationLogExportParams struct {
	Search  string     `json:"search,omitempty"`
	Module  string     `json:"module,omitempty"`
	Method  string     `json:"method,omitempty"`
	Status  string     `json:"status,omitempty"`
	StartAt *time.Time `json:"start_at,omitempty"`
	EndAt   *time.Time `json:"end_at,omitempty"`
}

// OperationLogExportArgs is the River job payload for exporting operation logs to CSV.
type OperationLogExportArgs struct {
	TaskID uuid.UUID                `json:"task_id"`
	Params OperationLogExportParams `json:"params"`
}

// Kind implements river.JobArgs.
func (OperationLogExportArgs) Kind() string {
	return ExportOperationLogsTaskType
}

// OperationLogExportResult summarizes the completed export task.
type OperationLogExportResult struct {
	ExportedRows int64 `json:"exported_rows"`
}

// OperationLogExportWorker executes keyset-paginated operation log CSV exports.
type OperationLogExportWorker struct {
	river.WorkerDefaults[OperationLogExportArgs]
	taskSvc *asynctask.Service
	repo    *Repo
	log     *slog.Logger
}

// RegisterExportWorker registers the audit log export River worker and generic retry builder.
func RegisterExportWorker(taskSvc *asynctask.Service, workers *river.Workers, repo *Repo, log *slog.Logger) {
	if log == nil {
		log = slog.Default()
	}
	river.AddWorker(workers, &OperationLogExportWorker{
		taskSvc: taskSvc,
		repo:    repo,
		log:     log,
	})
	taskSvc.RegisterRetryBuilder(ExportOperationLogsTaskType, func(_ context.Context, taskID uuid.UUID, raw json.RawMessage) (asynctask.RetrySpec, error) {
		var params OperationLogExportParams
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &params); err != nil {
				return asynctask.RetrySpec{}, fmt.Errorf("unmarshal audit export params: %w", err)
			}
		}
		return asynctask.RetrySpec{
			Args: OperationLogExportArgs{
				TaskID: taskID,
				Params: params,
			},
			Queue:       asynctask.QueueExport,
			MaxAttempts: 3,
		}, nil
	})
}

// Work implements river.Worker.
func (w *OperationLogExportWorker) Work(ctx context.Context, job *river.Job[OperationLogExportArgs]) error {
	return w.taskSvc.RunTask(ctx, job.Args.TaskID, job.Attempt, job.MaxAttempts, func(ctx context.Context, taskInfo asynctask.TaskInfo, reporter asynctask.ProgressReporter) (asynctask.TaskOutput, error) {
		tr, rangeErr := normalizeTimeRange(job.Args.Params.StartAt, job.Args.Params.EndAt)
		if rangeErr != nil {
			return asynctask.TaskOutput{}, rangeErr
		}
		filter := &OperationLogFilter{
			Search:  strings.TrimSpace(job.Args.Params.Search),
			Module:  strings.TrimSpace(job.Args.Params.Module),
			Method:  strings.ToUpper(strings.TrimSpace(job.Args.Params.Method)),
			Status:  strings.ToLower(strings.TrimSpace(job.Args.Params.Status)),
			StartAt: tr.start,
			EndAt:   tr.end,
		}

		reporter.Report(ctx, 5, "counting")
		total, err := w.repo.CountOperationLogs(ctx, filter)
		if err != nil {
			return asynctask.TaskOutput{}, err
		}

		artifactKey, keyErr := operationLogExportArtifactKey(&taskInfo)
		if keyErr != nil {
			return asynctask.TaskOutput{}, keyErr
		}
		if reserveErr := w.taskSvc.ReserveArtifact(ctx, taskInfo.ID, artifactKey); reserveErr != nil {
			return asynctask.TaskOutput{}, reserveErr
		}

		// Stream CSV directly into the artifact store; MaxBytes also caps the S3 spool.
		pr, pw := io.Pipe()
		writeCtx, cancelWrite := context.WithCancel(ctx)
		var exported int64
		writeDone := make(chan error, 1)
		go func() {
			writeErr := w.streamOperationLogsCSV(writeCtx, pw, filter, total, reporter, &exported)
			if closeErr := pw.CloseWithError(writeErr); closeErr != nil && writeErr == nil {
				writeErr = closeErr
			}
			writeDone <- writeErr
		}()

		putRes, putErr := w.taskSvc.ArtifactStore().Put(ctx, artifactKey, pr, platformstorage.PutOptions{MaxBytes: maxAuditExportBytes})
		size := putRes.Size
		cancelWrite()
		if closeErr := pr.CloseWithError(putErr); closeErr != nil && putErr == nil {
			putErr = closeErr
		}
		writeErr := <-writeDone
		if putErr != nil {
			return asynctask.TaskOutput{}, mapExportPutError(putErr)
		}
		if writeErr != nil {
			return asynctask.TaskOutput{}, writeErr
		}

		fileName := fmt.Sprintf("operation-logs-%s.csv", time.Now().UTC().Format("20060102-150405"))
		return asynctask.TaskOutput{
			Stage:  "completed",
			Result: OperationLogExportResult{ExportedRows: exported},
			Artifact: &asynctask.ArtifactMeta{
				Name: fileName,
				Key:  artifactKey,
				Mime: "text/csv; charset=utf-8",
				Size: size,
			},
		}, nil
	})
}

func operationLogExportArtifactKey(taskInfo *asynctask.TaskInfo) (string, error) {
	if taskInfo.ArtifactKey != nil && strings.TrimSpace(*taskInfo.ArtifactKey) != "" {
		return *taskInfo.ArtifactKey, nil
	}
	key, err := platformstorage.BuildKey("audit-operation-logs", taskInfo.ID)
	if err != nil {
		return "", fmt.Errorf("build artifact key: %w", err)
	}
	return key, nil
}

func mapExportPutError(err error) error {
	if errors.Is(err, platformstorage.ErrTooLarge) {
		return asynctask.NonRetryableError(errExportTooLarge())
	}
	return err
}

func (w *OperationLogExportWorker) streamOperationLogsCSV(
	ctx context.Context,
	dst io.Writer,
	filter *OperationLogFilter,
	total int64,
	reporter asynctask.ProgressReporter,
	exported *int64,
) error {
	// Write UTF-8 BOM so Excel opens localized characters correctly.
	if _, err := io.WriteString(dst, "\xEF\xBB\xBF"); err != nil {
		return fmt.Errorf("write bom: %w", err)
	}

	csvWriter := csv.NewWriter(dst)
	header := []string{
		"id", "created_at", "request_id", "user_id", "actor_email", "user_role",
		"module", "action", "method", "path", "query",
		"status_code", "latency_ms", "client_ip", "error_message",
	}
	if err := csvWriter.Write(header); err != nil {
		return fmt.Errorf("write csv header: %w", err)
	}

	var (
		cursorCreatedAt *time.Time
		cursorID        *uuid.UUID
	)

	reporter.Report(ctx, 10, "exporting")
	for {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}

		batch, batchErr := w.repo.ListOperationLogsBatch(ctx, filter, cursorCreatedAt, cursorID, exportBatchSize)
		if batchErr != nil {
			return batchErr
		}
		if len(batch) == 0 {
			break
		}

		for i := range batch {
			row := batch[i]
			userIDStr := ""
			if row.UserID != nil {
				userIDStr = row.UserID.String()
			}
			record := []string{
				row.ID.String(),
				row.CreatedAt.UTC().Format(time.RFC3339),
				escapeCSVCell(row.RequestID),
				userIDStr,
				escapeCSVCell(row.ActorEmail),
				escapeCSVCell(row.UserRole),
				escapeCSVCell(row.Module),
				escapeCSVCell(row.Action),
				escapeCSVCell(row.Method),
				escapeCSVCell(row.Path),
				escapeCSVCell(row.Query),
				strconv.FormatInt(int64(row.StatusCode), 10),
				strconv.FormatInt(row.LatencyMs, 10),
				escapeCSVCell(row.ClientIP),
				escapeCSVCell(row.ErrorMessage),
			}
			if writeErr := csvWriter.Write(record); writeErr != nil {
				return fmt.Errorf("write csv row: %w", writeErr)
			}
			*exported++
		}

		last := batch[len(batch)-1]
		lastTime := last.CreatedAt
		lastID := last.ID
		cursorCreatedAt = &lastTime
		cursorID = &lastID

		if total > 0 {
			pct := int16(10 + (*exported*80)/total) //nolint:gosec // G115: clamped to [10, 90]
			if pct > 90 {
				pct = 90
			}
			reporter.Report(ctx, pct, "exporting")
		}

		if len(batch) < exportBatchSize {
			break
		}
	}

	csvWriter.Flush()
	if err := csvWriter.Error(); err != nil {
		return fmt.Errorf("flush csv: %w", err)
	}
	reporter.Report(ctx, 95, "finishing")
	return nil
}

// escapeCSVCell mitigates CSV formula injection in spreadsheet applications.
func escapeCSVCell(value string) string {
	if value == "" {
		return ""
	}
	switch value[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + value
	default:
		return value
	}
}

// WithTaskSubmitter attaches the async task service used to enqueue audit log exports.
func (h *Handler) WithTaskSubmitter(taskSvc *asynctask.Service) *Handler {
	h.taskSvc = taskSvc
	return h
}

// CreateOperationExport handles POST /api/v1/audit-logs/exports.
func (h *Handler) CreateOperationExport(w http.ResponseWriter, r *http.Request) error {
	if h.taskSvc == nil {
		return apperr.New(http.StatusServiceUnavailable, apperr.CodeServiceUnavailable, "async task service unavailable")
	}
	principal, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "unauthorized")
	}

	req, err := httpx.BindJSON[ExportOperationLogsRequest](w, r)
	if err != nil {
		return err
	}
	tr, err := parseTimeRange(req.StartAt, req.EndAt)
	if err != nil {
		return err
	}

	params := OperationLogExportParams{
		Search:  strings.TrimSpace(req.Search),
		Module:  strings.TrimSpace(req.Module),
		Method:  strings.ToUpper(strings.TrimSpace(req.Method)),
		Status:  strings.ToLower(strings.TrimSpace(req.Status)),
		StartAt: tr.start,
		EndAt:   tr.end,
	}

	title := fmt.Sprintf("Operation Logs Export (%s)", time.Now().UTC().Format("2006-01-02 15:04"))
	locale := i18n.LocaleFromContext(r.Context())
	task, err := h.taskSvc.Enqueue(r.Context(), &asynctask.EnqueueRequest{
		TaskType:    ExportOperationLogsTaskType,
		Queue:       asynctask.QueueExport,
		Title:       title,
		Params:      params,
		MaxAttempts: 3,
		CreatedBy:   principal.UserID,
		BuildArgs: func(taskID uuid.UUID) (river.JobArgs, error) {
			return OperationLogExportArgs{
				TaskID: taskID,
				Params: params,
			}, nil
		},
	}, locale)
	if err != nil {
		return err
	}

	httpx.JSON(w, http.StatusAccepted, task)
	return nil
}
