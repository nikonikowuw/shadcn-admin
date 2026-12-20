package i18n_test

import (
	"context"
	"testing"

	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/i18n"
)

func TestDefaultCatalogParity(t *testing.T) {
	cat, err := i18n.NewDefaultCatalog()
	if err != nil {
		t.Fatalf("failed to load default catalog: %v", err)
	}

	enKeys := cat.Keys(i18n.LocaleEnUS)
	zhKeys := cat.Keys(i18n.LocaleZhCN)

	if len(enKeys) == 0 {
		t.Fatal("en-US catalog must not be empty")
	}

	for k := range enKeys {
		if _, ok := zhKeys[k]; !ok {
			t.Errorf("key %q present in en-US but missing in zh-CN", k)
		}
	}
	for k := range zhKeys {
		if _, ok := enKeys[k]; !ok {
			t.Errorf("key %q present in zh-CN but missing in en-US", k)
		}
	}
}

func TestParseAcceptLanguageAndTranslate(t *testing.T) {
	cat, err := i18n.NewDefaultCatalog()
	if err != nil {
		t.Fatalf("failed to load catalog: %v", err)
	}

	cases := []struct {
		header string
		want   string
	}{
		{"", i18n.LocaleEnUS},
		{"zh-CN,zh;q=0.9,en;q=0.8", i18n.LocaleZhCN},
		{"zh-Hans", i18n.LocaleZhCN},
		{"fr-FR,zh-CN;q=0.8", i18n.LocaleZhCN},
		{"en-US,en;q=0.9", i18n.LocaleEnUS},
		{"ja-JP", i18n.LocaleEnUS},
		{"zh-CN;q=0.5, en-US;q=0.9", i18n.LocaleEnUS},
		{"en-US;q=0.7, zh-CN;q=0.9", i18n.LocaleZhCN},
		{"zh-CN;q=0, en-US;q=0.5", i18n.LocaleEnUS},
		{"zh-CN;q=0", i18n.LocaleEnUS},
		{"zh-CN;q=NaN, en-US;q=0.5", i18n.LocaleEnUS},
	}

	for _, tc := range cases {
		if got := i18n.ParseAcceptLanguage(tc.header); got != tc.want {
			t.Errorf("ParseAcceptLanguage(%q) = %q, want %q", tc.header, got, tc.want)
		}
	}

	zhMsg := cat.Translate(i18n.LocaleZhCN, apperr.CodeValidationFailed, "fallback")
	if zhMsg != "请求参数校验失败" {
		t.Fatalf("unexpected zh-CN translation: %q", zhMsg)
	}

	fb := cat.Translate(i18n.LocaleZhCN, "UNKNOWN_CODE", "custom fallback")
	if fb != "custom fallback" {
		t.Fatalf("expected fallback message, got %q", fb)
	}

	ctx := i18n.WithLocale(context.Background(), "zh")
	if got := i18n.LocaleFromContext(ctx); got != i18n.LocaleZhCN {
		t.Fatalf("expected LocaleZhCN from context, got %q", got)
	}
}
