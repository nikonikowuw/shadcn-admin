package auth

import (
	"context"
	"testing"
	"time"
)

type spyLoginGuardStore struct {
	*stubAuthStore
	locked         bool
	lastKeyHash    string
	lastPolicy     LoginGuardPolicy
	lastStaleTTL   time.Duration
	recordCalls    int
	resetCalls     int
	cleanupCalls   int
	cleanupDeleted int64
}

func (s *spyLoginGuardStore) IsLoginGuardLocked(_ context.Context, keyHash string) (bool, error) {
	s.lastKeyHash = keyHash
	return s.locked, nil
}

func (s *spyLoginGuardStore) RecordLoginGuardFailure(_ context.Context, keyHash string, policy LoginGuardPolicy, staleTTL time.Duration) error {
	s.recordCalls++
	s.lastKeyHash = keyHash
	s.lastPolicy = policy
	s.lastStaleTTL = staleTTL
	return nil
}

func (s *spyLoginGuardStore) ResetLoginGuardFailures(_ context.Context, keyHash string) error {
	s.resetCalls++
	s.lastKeyHash = keyHash
	return nil
}

func (s *spyLoginGuardStore) DeleteStaleLoginGuardFailures(_ context.Context, _ time.Time) (int64, error) {
	s.cleanupCalls++
	return s.cleanupDeleted, nil
}

func TestLoginGuardDelegatesToStoreAndNormalizesKeys(t *testing.T) {
	ctx := context.Background()
	store := &spyLoginGuardStore{stubAuthStore: &stubAuthStore{}, cleanupDeleted: 3}
	g := newLoginGuard(store)

	g.ApplyPolicy(LoginGuardPolicy{
		MaxAttempts: 7,
		BaseDelay:   45 * time.Second,
		MaxDelay:    10 * time.Minute,
	})

	if allowed, err := g.AllowContext(ctx, "Alice@Example.com", "10.0.0.1:12345"); err != nil || !allowed {
		t.Fatalf("expected allowed=true, got %v err=%v", allowed, err)
	}
	firstHash := store.lastKeyHash

	store.locked = true
	if allowed, err := g.AllowContext(ctx, "alice@example.com", "10.0.0.1:54321"); err != nil || allowed {
		t.Fatalf("expected locked=true, got allowed=%v err=%v", allowed, err)
	}
	if store.lastKeyHash != firstHash {
		t.Fatal("expected email case and client port to normalize to the same hash")
	}

	if err := g.RecordFailureContext(ctx, "alice@example.com", "10.0.0.2"); err != nil {
		t.Fatalf("RecordFailureContext: %v", err)
	}
	if store.recordCalls != 1 || store.lastPolicy.MaxAttempts != 7 || store.lastPolicy.BaseDelay != 45*time.Second || store.lastPolicy.MaxDelay != 10*time.Minute {
		t.Fatalf("unexpected policy forwarded to store: calls=%d policy=%+v", store.recordCalls, store.lastPolicy)
	}
	if store.lastKeyHash == firstHash {
		t.Fatal("expected different client IP to hash differently")
	}

	if err := g.ResetContext(ctx, "alice@example.com", "10.0.0.1"); err != nil {
		t.Fatalf("ResetContext: %v", err)
	}
	if store.resetCalls != 1 || store.lastKeyHash != firstHash {
		t.Fatalf("unexpected reset call: calls=%d hash=%s", store.resetCalls, store.lastKeyHash)
	}

	deleted, err := g.CleanupContext(ctx)
	if err != nil || deleted != 3 || store.cleanupCalls != 1 {
		t.Fatalf("unexpected cleanup result: deleted=%d calls=%d err=%v", deleted, store.cleanupCalls, err)
	}
}
