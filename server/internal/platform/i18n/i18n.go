// Package i18n provides lightweight backend API error message localization
// driven by the Accept-Language request header as a frontend fallback.
package i18n

import (
	"context"
	"strings"
)

const (
	// LocaleEnUS is the default English locale.
	LocaleEnUS = "en-US"
	// LocaleZhCN is the Simplified Chinese locale.
	LocaleZhCN = "zh-CN"
)

type localeCtxKey struct{}

// Catalog holds embedded error message translations keyed by locale and error code.
type Catalog struct {
	messages map[string]map[string]string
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
