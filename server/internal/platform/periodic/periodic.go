// Package periodic runs background tasks on a fixed ticker until context cancellation.
package periodic

import (
	"context"
	"time"
)

// RunEvery invokes fn once per interval until ctx is cancelled.
// A non-positive interval returns immediately without allocating a ticker.
func RunEvery(ctx context.Context, interval time.Duration, fn func(context.Context)) {
	if interval <= 0 || fn == nil {
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			fn(ctx)
		}
	}
}
