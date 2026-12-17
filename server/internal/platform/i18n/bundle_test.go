package i18n_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"tianshu/server/internal/platform/i18n"
)

func TestNewCatalogRejectsDuplicateKey(t *testing.T) {
	bundles := []i18n.Bundle{
		{Locale: i18n.LocaleEnUS, Messages: map[string]string{"SHARED": "one"}},
		{Locale: i18n.LocaleZhCN, Messages: map[string]string{"SHARED": "一"}},
		{Locale: i18n.LocaleEnUS, Messages: map[string]string{"SHARED": "two"}},
	}
	_, err := i18n.NewCatalog(bundles...)
	if err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("expected duplicate key error, got %v", err)
	}
}

func TestLoadBundleFSRequiresBothLocales(t *testing.T) {
	fsys := fstest.MapFS{
		"locales/en-US.json": {Data: []byte(`{"CODE":"Message"}`)},
	}
	_, err := i18n.LoadBundleFS(fsys, "locales")
	if err == nil || !strings.Contains(err.Error(), "missing zh-CN.json") {
		t.Fatalf("expected missing locale error, got %v", err)
	}
}

func TestLoadBundleFSRejectsUnsupportedLocale(t *testing.T) {
	fsys := fstest.MapFS{
		"locales/en-US.json": {Data: []byte(`{"CODE":"Message"}`)},
		"locales/zh-CN.json": {Data: []byte(`{"CODE":"消息"}`)},
		"locales/fr-FR.json": {Data: []byte(`{"CODE":"Message"}`)},
	}
	_, err := i18n.LoadBundleFS(fsys, "locales")
	if err == nil || !strings.Contains(err.Error(), "unsupported locale") {
		t.Fatalf("expected unsupported locale error, got %v", err)
	}
}
