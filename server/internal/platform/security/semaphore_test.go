package security

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestDefaultArgon2ConcurrencyBounds(t *testing.T) {
	got := defaultArgon2Concurrency()
	want := max(1, runtime.GOMAXPROCS(0)/int(argonParallelism))
	if got != want {
		t.Fatalf("defaultArgon2Concurrency() = %d, want %d", got, want)
	}
	if cap(argon2Sem) != got {
		t.Fatalf("cap(argon2Sem) = %d, want %d", cap(argon2Sem), got)
	}
}

func TestAcquireArgon2SlotLimitsConcurrency(t *testing.T) {
	const limit = 2
	sem := make(chan struct{}, limit)

	var active atomic.Int32
	var peak atomic.Int32
	var wg sync.WaitGroup

	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			release, err := acquireArgon2Slot(context.Background(), sem)
			if err != nil {
				t.Errorf("acquireArgon2Slot unexpected error: %v", err)
				return
			}
			defer release()

			cur := active.Add(1)
			for {
				prev := peak.Load()
				if cur <= prev || peak.CompareAndSwap(prev, cur) {
					break
				}
			}
			time.Sleep(5 * time.Millisecond)
			active.Add(-1)
		}()
	}

	wg.Wait()
	if peak.Load() > limit {
		t.Fatalf("peak concurrency %d exceeded limit %d", peak.Load(), limit)
	}
	if len(sem) != 0 {
		t.Fatalf("expected all slots released, got %d in use", len(sem))
	}
}

func TestAcquireArgon2SlotRespectsCancellation(t *testing.T) {
	sem := make(chan struct{}, 1)

	// Pre-cancelled context must fail fast without taking the free slot.
	preCtx, preCancel := context.WithCancel(context.Background())
	preCancel()
	if _, err := acquireArgon2Slot(preCtx, sem); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled for pre-cancelled ctx, got %v", err)
	}
	if len(sem) != 0 {
		t.Fatalf("pre-cancelled acquire leaked a slot: len=%d", len(sem))
	}

	// Occupy the only slot, then confirm a queued caller aborts when cancelled.
	release, err := acquireArgon2Slot(context.Background(), sem)
	if err != nil {
		t.Fatalf("initial acquire failed: %v", err)
	}
	defer release()

	waitCtx, waitCancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer waitCancel()
	if _, err := acquireArgon2Slot(waitCtx, sem); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded while waiting, got %v", err)
	}
}

func TestArgon2SemaphoreRealConcurrentBurst(t *testing.T) {
	semCap := cap(argon2Sem)
	const normalWorkers = 16
	const timeoutWorkers = 8

	runtime.GC()
	var memBefore, memPeak runtime.MemStats
	runtime.ReadMemStats(&memBefore)

	var maxOccupancy atomic.Int32
	var doneSampling atomic.Bool
	var samplerWG sync.WaitGroup
	samplerWG.Add(1)
	go func() {
		defer samplerWG.Done()
		for !doneSampling.Load() {
			if cur := int32(len(argon2Sem)); cur > maxOccupancy.Load() {
				maxOccupancy.Store(cur)
			}
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			if m.HeapInuse > memPeak.HeapInuse {
				memPeak.HeapInuse = m.HeapInuse
			}
			time.Sleep(2 * time.Millisecond)
		}
	}()

	start := time.Now()
	var wg sync.WaitGroup
	var succeeded atomic.Int32
	var timedOut atomic.Int32
	var unexpectedErrs atomic.Int32

	// Saturate with real argon2id hash + verify work.
	for i := range normalWorkers {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			h, err := HashPasswordContext(context.Background(), "BurstPass!123")
			if err != nil {
				unexpectedErrs.Add(1)
				t.Errorf("worker %d HashPasswordContext failed: %v", idx, err)
				return
			}
			ok, err := VerifyPasswordContext(context.Background(), "BurstPass!123", h)
			if err != nil || !ok {
				unexpectedErrs.Add(1)
				t.Errorf("worker %d VerifyPasswordContext failed: ok=%v err=%v", idx, ok, err)
				return
			}
			succeeded.Add(1)
		}(i)
	}

	// Wait briefly until semaphore slots are occupied, then fire short-deadline callers.
	deadline := time.Now().Add(200 * time.Millisecond)
	for len(argon2Sem) < semCap && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	for range timeoutWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
			defer cancel()
			_, err := HashPasswordContext(ctx, "TimeoutPass!123")
			if errors.Is(err, context.DeadlineExceeded) {
				timedOut.Add(1)
				return
			}
			if err == nil {
				// Fast host may occasionally slip in right as a slot releases.
				return
			}
			unexpectedErrs.Add(1)
			t.Errorf("timeout worker unexpected error: %v", err)
		}()
	}

	wg.Wait()
	elapsed := time.Since(start)
	doneSampling.Store(true)
	samplerWG.Wait()

	if unexpectedErrs.Load() != 0 {
		t.Fatalf("expected 0 unexpected errors, got %d", unexpectedErrs.Load())
	}
	if succeeded.Load() != normalWorkers {
		t.Fatalf("expected %d succeeded workers, got %d", normalWorkers, succeeded.Load())
	}
	if int(maxOccupancy.Load()) > semCap {
		t.Fatalf("observed semaphore occupancy %d > cap %d", maxOccupancy.Load(), semCap)
	}
	if len(argon2Sem) != 0 {
		t.Fatalf("semaphore leaked slots: len=%d", len(argon2Sem))
	}

	totalOps := int(succeeded.Load()) * 2
	throughput := float64(totalOps) / elapsed.Seconds()
	deltaMiB := float64(int64(memPeak.HeapInuse)-int64(memBefore.HeapInuse)) / (1024 * 1024)
	t.Logf(
		"GOMAXPROCS=%d semCap=%d maxObserved=%d normalOps=%d timedOut=%d elapsed=%v throughput=%.1f ops/s heapInuseDelta=%.1f MiB",
		runtime.GOMAXPROCS(0),
		semCap,
		maxOccupancy.Load(),
		totalOps,
		timedOut.Load(),
		elapsed.Round(time.Millisecond),
		throughput,
		deltaMiB,
	)
}
