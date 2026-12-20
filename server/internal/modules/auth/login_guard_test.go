package auth

import (
	"fmt"
	"testing"
	"time"
)

func TestLoginGuardBackoffAndCrossIPIsolation(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	g := newLoginGuard()
	g.nowFn = func() time.Time { return now }

	// First 4 failures stay unlocked.
	for range 4 {
		if !g.Allow("Alice@Example.com", "10.0.0.1:12345") {
			t.Fatal("expected login to stay allowed before threshold")
		}
		g.RecordFailure("alice@example.com", "10.0.0.1")
	}
	if !g.Allow("alice@example.com", "10.0.0.1") {
		t.Fatal("expected login allowed on 5th attempt before recording 5th failure")
	}

	// 5th failure locks for 30s (base delay).
	g.RecordFailure("ALICE@example.com", "10.0.0.1:54321")
	if g.Allow("alice@example.com", "10.0.0.1") {
		t.Fatal("expected (email, ip) locked after 5th failure")
	}
	// A different IP for the same account must remain unaffected.
	if !g.Allow("alice@example.com", "10.0.0.2") {
		t.Fatal("expected different IP to remain unaffected")
	}

	// Unlocks after 30s.
	now = now.Add(30 * time.Second)
	if !g.Allow("alice@example.com", "10.0.0.1") {
		t.Fatal("expected unlock after 30s backoff")
	}

	// 6th failure doubles delay to 60s.
	g.RecordFailure("alice@example.com", "10.0.0.1")
	now = now.Add(59 * time.Second)
	if g.Allow("alice@example.com", "10.0.0.1") {
		t.Fatal("expected still locked at 59s on 6th failure")
	}
	now = now.Add(1 * time.Second)
	if !g.Allow("alice@example.com", "10.0.0.1") {
		t.Fatal("expected unlock at 60s on 6th failure")
	}

	// Cap at maxDelay (15m).
	for range 20 {
		g.RecordFailure("alice@example.com", "10.0.0.1")
	}
	now = now.Add(15*time.Minute - time.Second)
	if g.Allow("alice@example.com", "10.0.0.1") {
		t.Fatal("expected still locked just before 15m cap")
	}
	now = now.Add(time.Second)
	if !g.Allow("alice@example.com", "10.0.0.1") {
		t.Fatal("expected unlock at 15m cap")
	}

	// Reset clears failures immediately.
	g.RecordFailure("alice@example.com", "10.0.0.1")
	g.Reset("alice@example.com", "10.0.0.1")
	if _, exists := g.entries[loginGuardKey("alice@example.com", "10.0.0.1")]; exists {
		t.Fatal("expected entry deleted on Reset")
	}
}

func TestLoginGuardEvictsWhenSaturated(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	g := newLoginGuard()
	g.maxEntries = 3
	g.nowFn = func() time.Time { return now }

	for i := range 5 {
		g.RecordFailure(fmt.Sprintf("u%d@example.com", i), "10.0.0.1")
		now = now.Add(time.Second)
	}
	if len(g.entries) > 3 {
		t.Fatalf("expected entries bounded at 3, got %d", len(g.entries))
	}
}
