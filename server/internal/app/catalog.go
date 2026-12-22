package app

import (
	"fmt"

	"tianshu/server/internal/modules"
	"tianshu/server/internal/platform/i18n"
)

// loadCatalog merges platform default messages with every module's embedded bundles
// and fails fast on duplicate keys.
func loadCatalog() (*i18n.Catalog, error) {
	bundles, err := i18n.DefaultBundles()
	if err != nil {
		return nil, fmt.Errorf("load platform i18n bundles: %w", err)
	}
	moduleBundles, err := modules.AllLocaleBundles()
	if err != nil {
		return nil, fmt.Errorf("load module i18n bundles: %w", err)
	}
	return i18n.NewCatalog(append(bundles, moduleBundles...)...)
}
