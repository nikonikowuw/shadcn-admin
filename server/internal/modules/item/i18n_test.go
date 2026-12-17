package item

import (
	"slices"
	"strings"
	"testing"

	"tianshu/server/internal/platform/i18n"
)

func TestLocaleBundlesCoverItemErrorCodes(t *testing.T) {
	bundles, err := LocaleBundles()
	if err != nil {
		t.Fatalf("LocaleBundles: %v", err)
	}

	codes := []string{CodeNotFound, CodeForbidden}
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

func TestModuleCatalogTranslatesItemCodes(t *testing.T) {
	platformBundles, err := i18n.DefaultBundles()
	if err != nil {
		t.Fatalf("DefaultBundles: %v", err)
	}
	moduleBundles, err := LocaleBundles()
	if err != nil {
		t.Fatalf("LocaleBundles: %v", err)
	}
	cat, err := i18n.NewCatalog(append(platformBundles, moduleBundles...)...)
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}

	if got := cat.Translate(i18n.LocaleZhCN, CodeNotFound, "fallback"); got != "目标条目不存在" {
		t.Fatalf("unexpected zh-CN item translation: %q", got)
	}
	if got := cat.Translate(i18n.LocaleEnUS, CodeForbidden, "fallback"); got != "You do not have permission to access this item" {
		t.Fatalf("unexpected en-US item translation: %q", got)
	}
}
