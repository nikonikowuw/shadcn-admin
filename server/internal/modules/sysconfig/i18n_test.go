package sysconfig

import (
	"slices"
	"strings"
	"testing"

	"tianshu/server/internal/modules"
	"tianshu/server/internal/platform/i18n"
)

func TestLocaleBundlesCoverSysconfigErrorCodes(t *testing.T) {
	bundles, err := modules.LocaleBundles("sysconfig")
	if err != nil {
		t.Fatalf("LocaleBundles: %v", err)
	}

	codes := []string{
		CodeConfigNotFound,
		CodeConfigAlreadyExists,
		CodeConfigValueInvalid,
		CodeConfigSystemImmutable,
		CodeConfigSensitivePublic,
		CodeSiteLogoNotFound,
		CodeSiteLogoMissing,
		CodeSiteLogoTooLarge,
		CodeSiteLogoInvalidMultipart,
		CodeDictTypeNotFound,
		CodeDictTypeAlreadyExists,
		CodeDictTypeSystemImmutable,
		CodeDictItemNotFound,
		CodeDictItemAlreadyExists,
		CodeDictItemSystemImmutable,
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
