package permission

import (
	"slices"
	"strings"
	"testing"

	"tianshu/server/internal/modules"
	"tianshu/server/internal/platform/i18n"
)

func TestLocaleBundlesCoverPermissionErrorCodes(t *testing.T) {
	bundles, err := modules.LocaleBundles("permission")
	if err != nil {
		t.Fatalf("LocaleBundles: %v", err)
	}

	codes := []string{
		CodeNotFound,
		CodeAlreadyExists,
		CodeHasChildren,
		CodeParentNotFound,
		CodeCyclicHierarchy,
		CodeSystemImmutable,
	}
	byLocale := make(map[string]map[string]string, len(bundles))
	for _, bundle := range bundles {
		byLocale[bundle.Locale] = bundle.Messages
	}

	for _, locale := range []string{i18n.LocaleEnUS, i18n.LocaleZhCN} {
		messages, ok := byLocale[locale]
		if !ok {
			t.Fatalf("missing %s locale bundle", locale)
		}
		for _, code := range codes {
			if strings.TrimSpace(messages[code]) == "" {
				t.Errorf("%s locale missing message for %s", locale, code)
			}
		}
		for key := range messages {
			if !slices.Contains(codes, key) {
				t.Errorf("%s locale has undeclared key %q", locale, key)
			}
		}
	}
}
