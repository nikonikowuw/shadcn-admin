package app

import (
	"testing"

	"tianshu/server/internal/modules/auth"
	"tianshu/server/internal/modules/item"
	"tianshu/server/internal/platform/i18n"
)

func TestLoadCatalogIncludesModuleBundles(t *testing.T) {
	catalog, err := loadCatalog()
	if err != nil {
		t.Fatalf("loadCatalog: %v", err)
	}

	cases := []struct {
		locale string
		code   string
		want   string
	}{
		{i18n.LocaleZhCN, auth.CodeTokenExpired, "访问令牌已过期"},
		{i18n.LocaleZhCN, item.CodeNotFound, "目标条目不存在"},
		{i18n.LocaleEnUS, auth.CodeRefreshReused, "Suspicious session activity detected, please sign in again"},
	}
	for _, tc := range cases {
		if got := catalog.Translate(tc.locale, tc.code, "fallback"); got != tc.want {
			t.Errorf("Translate(%s, %s) = %q, want %q", tc.locale, tc.code, got, tc.want)
		}
	}
}
