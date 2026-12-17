//go:build !embed_web

// Package web exposes the embedded SPA HTTP handler when built with -tags embed_web.
package web

import "net/http"

// Handler returns nil in default builds so backend-only runs and tests do not require web/dist.
func Handler() http.Handler {
	return nil
}
