package asynctask

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"testing"

	"github.com/google/uuid"
)

func TestLocalDiskStoreRoundTripAndTraversalGuard(t *testing.T) {
	ctx := context.Background()
	store, err := NewLocalDiskStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocalDiskStore: %v", err)
	}

	key := uuid.NewString()
	want := []byte("id,name\n1,alice\n")
	size, err := store.Put(ctx, key, bytes.NewReader(want))
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if size != int64(len(want)) {
		t.Fatalf("size = %d, want %d", size, len(want))
	}

	rc, err := store.Open(ctx, key)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	got, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("content = %q, want %q", got, want)
	}

	if err := store.Delete(ctx, key); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := store.Open(ctx, key); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Open after Delete err = %v, want os.ErrNotExist", err)
	}

	badKeys := []string{"", "../etc/passwd", "not-a-uuid", key + "/../other"}
	for _, bad := range badKeys {
		if _, err := store.Put(ctx, bad, bytes.NewReader([]byte("x"))); err == nil {
			t.Errorf("expected Put(%q) to fail", bad)
		}
		if _, err := store.Open(ctx, bad); err == nil {
			t.Errorf("expected Open(%q) to fail", bad)
		}
		if err := store.Delete(ctx, bad); err == nil {
			t.Errorf("expected Delete(%q) to fail", bad)
		}
	}
}
