package app

import (
	"testing"

	"tianshu/server/internal/modules/asynctask"
	"tianshu/server/internal/modules/auditlog"
	"tianshu/server/internal/modules/auth"
	"tianshu/server/internal/modules/storage"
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
		{i18n.LocaleZhCN, auditlog.CodeOperationLogNotFound, "操作日志不存在。"},
		{i18n.LocaleZhCN, asynctask.CodeTaskNotFound, "异步任务不存在。"},
		{i18n.LocaleZhCN, storage.CodeFileNotFound, "文件不存在。"},
		{i18n.LocaleEnUS, auth.CodeRefreshReused, "Suspicious session activity detected, please sign in again"},
	}
	for _, tc := range cases {
		if got := catalog.Translate(tc.locale, tc.code, "fallback"); got != tc.want {
			t.Errorf("Translate(%s, %s) = %q, want %q", tc.locale, tc.code, got, tc.want)
		}
	}
}
