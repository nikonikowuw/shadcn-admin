package auth_test

import (
	"slices"
	"strings"
	"testing"

	"tianshu/server/internal/modules"
	"tianshu/server/internal/modules/auth"
	"tianshu/server/internal/platform/i18n"
)

func TestLocaleBundlesCoverAuthErrorCodes(t *testing.T) {
	bundles, err := modules.LocaleBundles("auth")
	if err != nil {
		t.Fatalf("LocaleBundles: %v", err)
	}

	codes := []string{
		auth.CodeEmailAlreadyExists,
		auth.CodeInvalidCredentials,
		auth.CodeTokenInvalid,
		auth.CodeTokenExpired,
		auth.CodeRefreshInvalid,
		auth.CodeRefreshReused,
		auth.CodeRefreshStale,
		auth.CodeForbiddenRole,
		auth.CodeInvalidCurrentPassword,
		auth.CodePasswordUnchanged,
		auth.CodeSessionNotFound,
		auth.CodeRegistrationDisabled,
		auth.CodeEmailDomainNotAllowed,
		auth.CodeAvatarTooLarge,
		auth.CodeAvatarInvalidMultipart,
		auth.CodeAvatarMissing,
		auth.CodeOAuthDisabled,
		auth.CodeOAuthProviderNotFound,
		auth.CodeOAuthStateInvalid,
		auth.CodeOAuthCancelled,
		auth.CodeOAuthFailed,
		auth.CodeOAuthEmailRequired,
		auth.CodeOAuthEmailUnverified,
		auth.CodeOAuthAccountExists,
		auth.CodeOAuthNotInitialized,
		auth.CodeOAuthEncryptionKeyMissing,
		auth.CodeOAuthBuiltinDelete,
		auth.CodeOAuthSecretRequired,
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

func TestModuleCatalogTranslatesAuthCodes(t *testing.T) {
	platformBundles, err := i18n.DefaultBundles()
	if err != nil {
		t.Fatalf("DefaultBundles: %v", err)
	}
	moduleBundles, err := modules.LocaleBundles("auth")
	if err != nil {
		t.Fatalf("LocaleBundles: %v", err)
	}
	cat, err := i18n.NewCatalog(append(platformBundles, moduleBundles...)...)
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}

	if got := cat.Translate(i18n.LocaleZhCN, auth.CodeTokenExpired, "fallback"); got != "访问令牌已过期" {
		t.Fatalf("unexpected zh-CN auth translation: %q", got)
	}
	if got := cat.Translate(i18n.LocaleEnUS, auth.CodeForbiddenRole, "fallback"); got != "You do not have the required role for this action" {
		t.Fatalf("unexpected en-US auth translation: %q", got)
	}
}
