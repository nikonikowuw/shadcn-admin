// Package modules aggregates embedded module-owned locale catalogs while
// keeping each module's translation JSON files inside its own directory.
package modules

import (
	"embed"
	"fmt"
	"io/fs"
	"path"
	"sort"

	"tianshu/server/internal/platform/i18n"
)

//go:embed */locales/*.json
var localeFS embed.FS

// LocaleBundles loads the embedded error message catalogs for one module.
func LocaleBundles(module string) ([]i18n.Bundle, error) {
	return i18n.LoadBundleFS(localeFS, path.Join(module, "locales"))
}

// AllLocaleBundles loads every module's embedded error message catalogs in deterministic order.
func AllLocaleBundles() ([]i18n.Bundle, error) {
	dirs, err := fs.Glob(localeFS, "*/locales")
	if err != nil {
		return nil, fmt.Errorf("discover module locale directories: %w", err)
	}
	sort.Strings(dirs)
	var out []i18n.Bundle
	for _, dir := range dirs {
		bundles, err := i18n.LoadBundleFS(localeFS, dir)
		if err != nil {
			return nil, fmt.Errorf("load %s: %w", dir, err)
		}
		out = append(out, bundles...)
	}
	return out, nil
}
