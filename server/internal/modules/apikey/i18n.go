package apikey

import (
	"embed"

	"tianshu/server/internal/platform/i18n"
)

//go:embed locales/*.json
var localeFS embed.FS

// LocaleBundles exposes this module's embedded error message catalogs
// for aggregation by the app composition root.
func LocaleBundles() ([]i18n.Bundle, error) {
	return i18n.LoadBundleFS(localeFS, "locales")
}
