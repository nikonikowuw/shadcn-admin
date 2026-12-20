package middleware

import (
	"context"
	"testing"
	"time"
)

func TestMemoryBackendCapsVisitorsAndReclaimsStaleEntries(t *testing.T) {
	b := newMemoryBackend(10, 10)
	b.maxVisitors = 2

	ctx := context.Background()
	if ok, err := b.Allow(ctx, "198.51.100.1"); err != nil || !ok {
		t.Fatalf("first ip expected allowed, got ok=%v err=%v", ok, err)
	}
	if ok, err := b.Allow(ctx, "198.51.100.2"); err != nil || !ok {
		t.Fatalf("second ip expected allowed, got ok=%v err=%v", ok, err)
	}

	// Table is at capacity with active visitors: unseen IP is rejected without growing the map.
	if ok, err := b.Allow(ctx, "198.51.100.3"); err != nil || ok {
		t.Fatalf("third ip at capacity expected rejected, got ok=%v err=%v", ok, err)
	}
	if len(b.visitors) != 2 {
		t.Fatalf("expected visitors map capped at 2, got %d", len(b.visitors))
	}

	// Existing visitors still succeed.
	if ok, err := b.Allow(ctx, "198.51.100.1"); err != nil || !ok {
		t.Fatalf("existing ip expected allowed, got ok=%v err=%v", ok, err)
	}

	// Once an entry is stale, Allow evicts it inline and admits the new IP.
	b.mu.Lock()
	b.visitors["198.51.100.2"].lastSeen = time.Now().Add(-memoryVisitorIdleTTL - time.Second)
	b.mu.Unlock()

	if ok, err := b.Allow(ctx, "198.51.100.3"); err != nil || !ok {
		t.Fatalf("third ip after stale eviction expected allowed, got ok=%v err=%v", ok, err)
	}
	if len(b.visitors) != 2 {
		t.Fatalf("expected 2 visitors after inline eviction, got %d", len(b.visitors))
	}

	// Draining all stale entries resets peak so the map is reallocated fresh.
	b.mu.Lock()
	for _, v := range b.visitors {
		v.lastSeen = time.Now().Add(-memoryVisitorIdleTTL - time.Second)
	}
	b.evictStaleLocked(time.Now().Add(-memoryVisitorIdleTTL))
	remaining := len(b.visitors)
	peak := b.peak
	b.mu.Unlock()

	if remaining != 0 || peak != 0 {
		t.Fatalf("expected empty reset map, got remaining=%d peak=%d", remaining, peak)
	}
}
