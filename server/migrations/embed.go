// Package migrations embeds versioned goose SQL migration files into the server binary.
package migrations

import "embed"

// FS exposes all SQL migration files under server/migrations.
//
//go:embed *.sql
var FS embed.FS
