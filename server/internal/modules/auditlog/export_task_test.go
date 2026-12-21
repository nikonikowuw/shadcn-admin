package auditlog

import (
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/asynctask"
	"tianshu/server/internal/platform/apperr"
	platformstorage "tianshu/server/internal/platform/storage"
)

func TestMapExportPutError(t *testing.T) {
	mapped := mapExportPutError(fmt.Errorf("wrapped storage error: %w", platformstorage.ErrTooLarge))
	var appErr *apperr.AppError
	if !errors.As(mapped, &appErr) {
		t.Fatalf("mapped error type = %T, want AppError", mapped)
	}
	if appErr.Code != CodeExportTooLarge {
		t.Fatalf("mapped error code = %q, want %q", appErr.Code, CodeExportTooLarge)
	}
	if appErr.HTTPStatus != 413 {
		t.Fatalf("mapped error status = %d, want 413", appErr.HTTPStatus)
	}
}

func TestOperationLogExportArtifactKeyStableAcrossRetry(t *testing.T) {
	taskID := uuid.New()
	legacyKey := uuid.NewString()
	for _, tc := range []struct {
		name string
		info asynctask.TaskInfo
		want string
	}{
		{
			name: "reuse reserved key from previous attempt",
			info: asynctask.TaskInfo{ID: taskID, ArtifactKey: &legacyKey},
			want: legacyKey,
		},
		{
			name: "build task-scoped key on first attempt",
			info: asynctask.TaskInfo{ID: taskID},
			want: "audit-operation-logs/" + taskID.String(),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := operationLogExportArtifactKey(&tc.info)
			if err != nil {
				t.Fatalf("operationLogExportArtifactKey: %v", err)
			}
			if got != tc.want {
				t.Fatalf("operationLogExportArtifactKey = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestEscapeCSVCell(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"normal text", "normal text"},
		{"=SUM(A1:A2)", "'=SUM(A1:A2)"},
		{"+1234", "'+1234"},
		{"-cmd", "'-cmd"},
		{"@exec", "'@exec"},
		{"\tleading", "'\tleading"},
		{"\rleading", "'\rleading"},
	}
	for _, tc := range cases {
		if got := escapeCSVCell(tc.in); got != tc.want {
			t.Errorf("escapeCSVCell(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
