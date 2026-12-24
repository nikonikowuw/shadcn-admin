package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"strings"
	"sync"
	"time"
)

const (
	loginGuardThreshold = 5
	loginGuardBaseDelay = 30 * time.Second
	loginGuardMaxDelay  = 15 * time.Minute
	loginGuardStaleTTL  = 30 * time.Minute
)

// LoginGuardPolicy configures consecutive-failure lockout thresholds dynamically.
type LoginGuardPolicy struct {
	MaxAttempts int
	BaseDelay   time.Duration
	MaxDelay    time.Duration
}

// loginGuard hashes (email, clientIP) keys and delegates lockout state to Store.
// Keying by email+IP prevents an attacker from locking a legitimate user out from
// a different IP while blunting slow credential-guessing against the same account.
type loginGuard struct {
	mu        sync.RWMutex
	threshold int
	baseDelay time.Duration
	maxDelay  time.Duration
	store     Store
}

func newLoginGuard(store Store) *loginGuard {
	return &loginGuard{
		threshold: loginGuardThreshold,
		baseDelay: loginGuardBaseDelay,
		maxDelay:  loginGuardMaxDelay,
		store:     store,
	}
}

// ApplyPolicy updates lockout thresholds at runtime while preserving active backoff entries.
func (g *loginGuard) ApplyPolicy(p LoginGuardPolicy) {
	threshold := p.MaxAttempts
	if threshold < 3 {
		threshold = loginGuardThreshold
	}
	baseDelay := p.BaseDelay
	if baseDelay <= 0 {
		baseDelay = loginGuardBaseDelay
	}
	maxDelay := p.MaxDelay
	if maxDelay < baseDelay {
		maxDelay = baseDelay
	}
	g.mu.Lock()
	g.threshold = threshold
	g.baseDelay = baseDelay
	g.maxDelay = maxDelay
	g.mu.Unlock()
}

func (g *loginGuard) AllowContext(ctx context.Context, email, clientIP string) (bool, error) {
	locked, err := g.store.IsLoginGuardLocked(ctx, hashLoginGuardKey(email, clientIP))
	return !locked, err
}

func (g *loginGuard) RecordFailureContext(ctx context.Context, email, clientIP string) error {
	g.mu.RLock()
	policy := LoginGuardPolicy{
		MaxAttempts: g.threshold,
		BaseDelay:   g.baseDelay,
		MaxDelay:    g.maxDelay,
	}
	g.mu.RUnlock()
	return g.store.RecordLoginGuardFailure(ctx, hashLoginGuardKey(email, clientIP), policy, loginGuardStaleTTL)
}

func (g *loginGuard) ResetContext(ctx context.Context, email, clientIP string) error {
	return g.store.ResetLoginGuardFailures(ctx, hashLoginGuardKey(email, clientIP))
}

func (g *loginGuard) CleanupContext(ctx context.Context) (int64, error) {
	return g.store.DeleteStaleLoginGuardFailures(ctx, time.Now().UTC().Add(-loginGuardStaleTTL))
}

func hashLoginGuardKey(email, clientIP string) string {
	sum := sha256.Sum256([]byte(loginGuardKey(email, clientIP)))
	return hex.EncodeToString(sum[:])
}

func loginGuardKey(email, clientIP string) string {
	normEmail := strings.ToLower(strings.TrimSpace(email))
	normIP := strings.TrimSpace(clientIP)
	if host, _, err := net.SplitHostPort(normIP); err == nil {
		normIP = host
	}
	if normIP == "" {
		normIP = "unknown"
	}
	return normEmail + "\x00" + normIP
}
