package app

import (
	"fmt"

	"tianshu/server/internal/modules/apikey"
	"tianshu/server/internal/modules/asynctask"
	"tianshu/server/internal/modules/auditlog"
	"tianshu/server/internal/modules/auth"
	"tianshu/server/internal/modules/notification"
	"tianshu/server/internal/modules/permission"
	"tianshu/server/internal/modules/role"
	"tianshu/server/internal/modules/storage"
	"tianshu/server/internal/modules/sysconfig"
	"tianshu/server/internal/modules/user"
	"tianshu/server/internal/platform/i18n"
)

// loadCatalog merges platform default messages with each module's embedded bundles.
// Explicit wiring keeps locale ownership inside modules and fails fast on duplicates.
func loadCatalog() (*i18n.Catalog, error) {
	bundles, err := i18n.DefaultBundles()
	if err != nil {
		return nil, fmt.Errorf("load platform i18n bundles: %w", err)
	}

	loaders := []struct {
		name string
		load func() ([]i18n.Bundle, error)
	}{
		{name: "apikey", load: apikey.LocaleBundles},
		{name: "asynctask", load: asynctask.LocaleBundles},
		{name: "auditlog", load: auditlog.LocaleBundles},
		{name: "auth", load: auth.LocaleBundles},
		{name: "notification", load: notification.LocaleBundles},
		{name: "permission", load: permission.LocaleBundles},
		{name: "role", load: role.LocaleBundles},
		{name: "storage", load: storage.LocaleBundles},
		{name: "sysconfig", load: sysconfig.LocaleBundles},
		{name: "user", load: user.LocaleBundles},
	}
	for _, loader := range loaders {
		moduleBundles, err := loader.load()
		if err != nil {
			return nil, fmt.Errorf("load %s i18n bundles: %w", loader.name, err)
		}
		bundles = append(bundles, moduleBundles...)
	}

	return i18n.NewCatalog(bundles...)
}
