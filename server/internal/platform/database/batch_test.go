package database

import (
	"context"
	"errors"
	"testing"
)

func TestDeleteInBatchesStopsOnShortBatch(t *testing.T) {
	results := []int64{3, 3, 1, 99}
	calls := 0
	total, err := DeleteInBatches(context.Background(), 3, func(_ context.Context, size int32) (int64, error) {
		if size != 3 {
			t.Fatalf("batch size = %d, want 3", size)
		}
		n := results[calls]
		calls++
		return n, nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total != 7 || calls != 3 {
		t.Fatalf("total=%d calls=%d, want total=7 calls=3", total, calls)
	}
}

func TestDeleteInBatchesDefaultsBatchSize(t *testing.T) {
	_, err := DeleteInBatches(context.Background(), 0, func(_ context.Context, size int32) (int64, error) {
		if size != DefaultDeleteBatchSize {
			t.Fatalf("batch size = %d, want %d", size, DefaultDeleteBatchSize)
		}
		return 0, nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDeleteInBatchesPropagatesErrorWithPartialTotal(t *testing.T) {
	boom := errors.New("boom")
	calls := 0
	total, err := DeleteInBatches(context.Background(), 2, func(context.Context, int32) (int64, error) {
		calls++
		if calls == 2 {
			return 0, boom
		}
		return 2, nil
	})
	if !errors.Is(err, boom) || total != 2 {
		t.Fatalf("total=%d err=%v, want total=2 err=boom", total, err)
	}
}

func TestDeleteInBatchesHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	total, err := DeleteInBatches(ctx, 1, func(context.Context, int32) (int64, error) {
		calls++
		cancel()
		return 1, nil
	})
	if !errors.Is(err, context.Canceled) || total != 1 || calls != 1 {
		t.Fatalf("total=%d calls=%d err=%v", total, calls, err)
	}
}
