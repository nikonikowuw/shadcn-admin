package logger_test

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"tianshu/server/internal/platform/logger"
)

func TestLoggerPropagatesRequestID(t *testing.T) {
	var buf bytes.Buffer
	log := logger.New(logger.Options{
		Level:  "debug",
		Format: "json",
		Output: &buf,
	})

	ctx := logger.WithRequestID(context.Background(), "req-test-123")
	log.InfoContext(ctx, "hello structured log")

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("failed to decode JSON log entry: %v", err)
	}
	if entry["request_id"] != "req-test-123" {
		t.Fatalf("expected request_id=req-test-123, got %v", entry["request_id"])
	}
	if entry["msg"] != "hello structured log" {
		t.Fatalf("unexpected msg: %v", entry["msg"])
	}
}
