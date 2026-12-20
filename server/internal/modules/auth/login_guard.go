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
	loginGuardThreshold  = 5
	loginGuardBaseDelay  = 30 * time.Second
	loginGuardMaxDelay   = 15 * time.Minute
	loginGuardStaleTTL   = 30 * time.Minute
	loginGuardMaxEntries = 10000
)

type loginFailureEntry struct {
	failures    int
	lockedUntil time.Time
	lastSeen    time.Time
}

// LoginGuardPolicy configures consecutive-failure lockout thresholds dynamically.
type LoginGuardPolicy struct {
	MaxAttempts int
	BaseDelay   time.Duration
	MaxDelay    time.Duration
}

type loginGuardStore interface {
	IsLoginGuardLocked(context.Context, string) (bool, error)
	RecordLoginGuardFailure(context.Context, string, LoginGuardPolicy, time.Duration) error
	ResetLoginGuardFailures(context.Context, string) error
	DeleteStaleLoginGuardFailures(context.Context, time.Time) (int64, error)
}

// loginGuard tracks consecutive failed logins per (email, clientIP) pair and applies
// exponential backoff once the threshold is reached. Keying by email+IP prevents an
// attacker from locking a legitimate user out from a different IP while blunting
// slow credential-guessing against the same target account.
type loginGuard struct {
	mu         sync.RWMutex
	entries    map[string]*loginFailureEntry
	nowFn      func() time.Time
	threshold  int
	baseDelay  time.Duration
	maxDelay   time.Duration
	staleTTL   time.Duration
	maxEntries int
	store      loginGuardStore
}

func newLoginGuard() *loginGuard {
	return &loginGuard{
		entries:    make(map[string]*loginFailureEntry),
		nowFn:      time.Now,
		threshold:  loginGuardThreshold,
		baseDelay:  loginGuardBaseDelay,
		maxDelay:   loginGuardMaxDelay,
		staleTTL:   loginGuardStaleTTL,
		maxEntries: loginGuardMaxEntries,
	}
}

// ApplyPolicy updates lockout thresholds at runtime while preserving active backoff entries.
func (g *loginGuard) ApplyPolicy(p LoginGuardPolicy) {
	if g == nil {
		return
	}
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
	g.mu.RLock()
	unchanged := g.threshold == threshold && g.baseDelay == baseDelay && g.maxDelay == maxDelay
	g.mu.RUnlock()
	if unchanged {
		return
	}
	g.mu.Lock()
	g.threshold = threshold
	g.baseDelay = baseDelay
	g.maxDelay = maxDelay
	g.mu.Unlock()
}

// Allow reports whether a login attempt for (email, clientIP) is currently permitted.
func (g *loginGuard) Allow(email, clientIP string) bool {
	if g == nil {
		return true
	}
	now := g.nowFn()
	key := loginGuardKey(email, clientIP)

	g.mu.Lock()
	defer g.mu.Unlock()

	entry, ok := g.entries[key]
	if !ok {
		return true
	}
	if now.Sub(entry.lastSeen) >= g.staleTTL && now.After(entry.lockedUntil) {
		delete(g.entries, key)
		return true
	}
	return !now.Before(entry.lockedUntil)
}

// RecordFailure increments the failure count for (email, clientIP) and locks the pair
// with exponential backoff once the failure threshold is reached.
func (g *loginGuard) RecordFailure(email, clientIP string) {
	if g == nil {
		return
	}
	now := g.nowFn()
	key := loginGuardKey(email, clientIP)

	g.mu.Lock()
	defer g.mu.Unlock()

	entry, ok := g.entries[key]
	if !ok {
		if len(g.entries) >= g.maxEntries {
			g.evictLocked(now)
		}
		entry = &loginFailureEntry{}
		g.entries[key] = entry
	} else if now.Sub(entry.lastSeen) >= g.staleTTL && now.After(entry.lockedUntil) {
		entry.failures = 0
		entry.lockedUntil = time.Time{}
	}

	entry.failures++
	entry.lastSeen = now
	if entry.failures >= g.threshold {
		shift := entry.failures - g.threshold
		delay := g.baseDelay
		for range shift {
			delay *= 2
			if delay >= g.maxDelay {
				delay = g.maxDelay
				break
			}
		}
		entry.lockedUntil = now.Add(delay)
	}
}

// Reset clears any tracked failures after a successful login for (email, clientIP).
func (g *loginGuard) Reset(email, clientIP string) {
	if g == nil {
		return
	}
	key := loginGuardKey(email, clientIP)

	g.mu.Lock()
	delete(g.entries, key)
	g.mu.Unlock()
}

func (g *loginGuard) AllowContext(ctx context.Context, email, clientIP string) (bool, error) {
	if g == nil || g.store == nil {
		return g.Allow(email, clientIP), nil
	}
	locked, err := g.store.IsLoginGuardLocked(ctx, hashLoginGuardKey(email, clientIP))
	return !locked, err
}

func (g *loginGuard) RecordFailureContext(ctx context.Context, email, clientIP string) error {
	if g == nil || g.store == nil {
		g.RecordFailure(email, clientIP)
		return nil
	}
	g.mu.RLock()
	policy := LoginGuardPolicy{
		MaxAttempts: g.threshold,
		BaseDelay:   g.baseDelay,
		MaxDelay:    g.maxDelay,
	}
	staleTTL := g.staleTTL
	g.mu.RUnlock()
	return g.store.RecordLoginGuardFailure(ctx, hashLoginGuardKey(email, clientIP), policy, staleTTL)
}

func (g *loginGuard) ResetContext(ctx context.Context, email, clientIP string) error {
	if g == nil || g.store == nil {
		g.Reset(email, clientIP)
		return nil
	}
	return g.store.ResetLoginGuardFailures(ctx, hashLoginGuardKey(email, clientIP))
}

func (g *loginGuard) CleanupContext(ctx context.Context) (int64, error) {
	if g == nil || g.store == nil {
		return 0, nil
	}
	return g.store.DeleteStaleLoginGuardFailures(ctx, time.Now().UTC().Add(-g.staleTTL))
}

func hashLoginGuardKey(email, clientIP string) string {
	sum := sha256.Sum256([]byte(loginGuardKey(email, clientIP)))
	return hex.EncodeToString(sum[:])
}

// evictLocked removes stale entries and one oldest entry when local fallback storage is full.
func (g *loginGuard) evictLocked(now time.Time) {
	for k, v := range g.entries {
		if now.Sub(v.lastSeen) >= g.staleTTL && now.After(v.lockedUntil) {
			delete(g.entries, k)
		}
	}
	if len(g.entries) < g.maxEntries {
		return
	}
	// If the table is still saturated by active entries, drop the oldest entry so
	// memory stays strictly bounded under spoofed-email floods.
	var oldestKey string
	var oldestTime time.Time
	first := true
	for k, v := range g.entries {
		if first || v.lastSeen.Before(oldestTime) {
			oldestKey = k
			oldestTime = v.lastSeen
			first = false
		}
	}
	if !first {
		delete(g.entries, oldestKey)
	}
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
