// Package i18n provides lightweight backend API error message localization
// driven by the Accept-Language request header as a frontend fallback.
package i18n

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"strings"
)

const (
	// LocaleEnUS is the default English locale.
	LocaleEnUS = "en-US"
	// LocaleZhCN is the Simplified Chinese locale.
	LocaleZhCN = "zh-CN"
)

//go:embed locales/*.json
var defaultLocalesFS embed.FS

type localeCtxKey struct{}

// Catalog holds embedded error message translations keyed by locale and error code.
type Catalog struct {
	messages map[string]map[string]string
}

// NewDefaultCatalog loads the embedded zh-CN and en-US backend error catalogs.
func NewDefaultCatalog() (*Catalog, error) {
	return LoadCatalog(defaultLocalesFS, "locales")
}

// LoadCatalog loads JSON translation dictionaries from dir within fsys.
func LoadCatalog(fsys fs.FS, dir string) (*Catalog, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, fmt.Errorf("read locale directory: %w", err)
	}

	messages := make(map[string]map[string]string, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		locale := strings.TrimSuffix(entry.Name(), ".json")
		raw, err := fs.ReadFile(fsys, path.Join(dir, entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("read locale file %s: %w", entry.Name(), err)
		}
		var dict map[string]string
		if err := json.Unmarshal(raw, &dict); err != nil {
			return nil, fmt.Errorf("parse locale file %s: %w", entry.Name(), err)
		}
		messages[locale] = dict
	}

	return &Catalog{messages: messages}, nil
}

// Translate resolves code in the requested locale, falling back to en-US and then fallback.
func (c *Catalog) Translate(locale, code, fallback string) string {
	if c != nil {
		if dict, ok := c.messages[NormalizeLocale(locale)]; ok {
			if msg, found := dict[code]; found && msg != "" {
				return msg
			}
		}
		if dict, ok := c.messages[LocaleEnUS]; ok {
			if msg, found := dict[code]; found && msg != "" {
				return msg
			}
		}
	}
	if fallback != "" {
		return fallback
	}
	return code
}

// Keys returns the map of loaded locale keys for parity checks in tests.
func (c *Catalog) Keys(locale string) map[string]struct{} {
	out := make(map[string]struct{})
	if c == nil {
		return out
	}
	for k := range c.messages[locale] {
		out[k] = struct{}{}
	}
	return out
}

// ParseAcceptLanguage inspects an HTTP Accept-Language header and maps it to a supported locale.
func ParseAcceptLanguage(header string) string {
	for part := range strings.SplitSeq(header, ",") {
		tag := strings.TrimSpace(part)
		if idx := strings.IndexByte(tag, ';'); idx >= 0 {
			tag = strings.TrimSpace(tag[:idx])
		}
		if tag == "" {
			continue
		}
		lower := strings.ToLower(tag)
		switch {
		case strings.HasPrefix(lower, "zh"):
			return LocaleZhCN
		case strings.HasPrefix(lower, "en"):
			return LocaleEnUS
		}
	}
	return LocaleEnUS
}

// NormalizeLocale maps any supported locale variant to its canonical BCP 47 tag.
func NormalizeLocale(locale string) string {
	lower := strings.ToLower(strings.TrimSpace(locale))
	if strings.HasPrefix(lower, "zh") {
		return LocaleZhCN
	}
	return LocaleEnUS
}

// WithLocale attaches a normalized locale string to ctx.
func WithLocale(ctx context.Context, locale string) context.Context {
	return context.WithValue(ctx, localeCtxKey{}, NormalizeLocale(locale))
}

// LocaleFromContext retrieves the locale stored in ctx, defaulting to en-US.
func LocaleFromContext(ctx context.Context) string {
	if ctx == nil {
		return LocaleEnUS
	}
	if locale, ok := ctx.Value(localeCtxKey{}).(string); ok && locale != "" {
		return locale
	}
	return LocaleEnUS
}
