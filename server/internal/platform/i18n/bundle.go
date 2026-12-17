package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
)

//go:embed locales/*.json
var defaultLocalesFS embed.FS

var supportedLocales = []string{LocaleEnUS, LocaleZhCN}

// Bundle is one locale's flat error-code-to-message dictionary.
type Bundle struct {
	Locale   string
	Messages map[string]string
}

// DefaultBundles loads the platform-owned error messages embedded in this package.
func DefaultBundles() ([]Bundle, error) {
	return LoadBundleFS(defaultLocalesFS, "locales")
}

// NewDefaultCatalog builds a catalog from platform-owned messages only.
// Application wiring should merge module bundles through NewCatalog instead.
func NewDefaultCatalog() (*Catalog, error) {
	bundles, err := DefaultBundles()
	if err != nil {
		return nil, err
	}
	return NewCatalog(bundles...)
}

// LoadBundleFS loads every supported <locale>.json file from dir within fsys.
// Both supported locales must be present so partial dictionaries fail at startup.
func LoadBundleFS(fsys fs.FS, dir string) ([]Bundle, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, fmt.Errorf("read locale directory: %w", err)
	}

	seen := make(map[string]struct{}, len(supportedLocales))
	bundles := make([]Bundle, 0, len(supportedLocales))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		locale := strings.TrimSuffix(entry.Name(), ".json")
		if !slices.Contains(supportedLocales, locale) {
			return nil, fmt.Errorf("unsupported locale file %s", entry.Name())
		}
		raw, err := fs.ReadFile(fsys, path.Join(dir, entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("read locale file %s: %w", entry.Name(), err)
		}
		var messages map[string]string
		if err := json.Unmarshal(raw, &messages); err != nil {
			return nil, fmt.Errorf("parse locale file %s: %w", entry.Name(), err)
		}
		if len(messages) == 0 {
			return nil, fmt.Errorf("locale file %s contains no messages", entry.Name())
		}
		seen[locale] = struct{}{}
		bundles = append(bundles, Bundle{Locale: locale, Messages: messages})
	}

	for _, locale := range supportedLocales {
		if _, ok := seen[locale]; !ok {
			return nil, fmt.Errorf("missing %s.json in %s", locale, dir)
		}
	}
	return bundles, nil
}

// NewCatalog merges bundles into one lookup table and rejects duplicate or empty entries.
func NewCatalog(bundles ...Bundle) (*Catalog, error) {
	messages := make(map[string]map[string]string, len(supportedLocales))
	for _, bundle := range bundles {
		if !slices.Contains(supportedLocales, bundle.Locale) {
			return nil, fmt.Errorf("unsupported locale %q", bundle.Locale)
		}
		if messages[bundle.Locale] == nil {
			messages[bundle.Locale] = make(map[string]string, len(bundle.Messages))
		}
		for code, msg := range bundle.Messages {
			if strings.TrimSpace(code) == "" {
				return nil, fmt.Errorf("empty i18n key in locale %s", bundle.Locale)
			}
			if strings.TrimSpace(msg) == "" {
				return nil, fmt.Errorf("empty i18n message for key %q in locale %s", code, bundle.Locale)
			}
			if _, exists := messages[bundle.Locale][code]; exists {
				return nil, fmt.Errorf("duplicate i18n key %q in locale %s", code, bundle.Locale)
			}
			messages[bundle.Locale][code] = msg
		}
	}
	for _, locale := range supportedLocales {
		if len(messages[locale]) == 0 {
			return nil, fmt.Errorf("missing i18n messages for locale %s", locale)
		}
	}
	return &Catalog{messages: messages}, nil
}
