package sysconfig

import (
	"strings"
	"unicode"
)

var (
	sensitiveSingleSegments = map[string]struct{}{
		"secret":           {},
		"secrets":          {},
		"token":            {},
		"tokens":           {},
		"apikey":           {},
		"apikeys":          {},
		"secretkey":        {},
		"secretkeys":       {},
		"accesskey":        {},
		"accesskeys":       {},
		"signingkey":       {},
		"signingkeys":      {},
		"masterkey":        {},
		"masterkeys":       {},
		"encryptionkey":    {},
		"encryptionkeys":   {},
		"authkey":          {},
		"authkeys":         {},
		"webhooksecret":    {},
		"webhooksecrets":   {},
		"sshkey":           {},
		"sshkeys":          {},
		"bearer":           {},
		"passphrase":       {},
		"dsn":              {},
		"connstring":       {},
		"connectionstring": {},
		"databaseurl":      {},
		"dburl":            {},
		"redisurl":         {},
		"credential":       {},
		"credentials":      {},
		"jwt":              {},
		"privatekey":       {},
		"privatekeys":      {},
		"clientsecret":     {},
		"clientsecrets":    {},
	}
	sensitivePairSegments = map[string]struct{}{
		"api:key":           {},
		"api:keys":          {},
		"private:key":       {},
		"private:keys":      {},
		"access:key":        {},
		"access:keys":       {},
		"secret:key":        {},
		"secret:keys":       {},
		"client:secret":     {},
		"client:secrets":    {},
		"signing:key":       {},
		"signing:keys":      {},
		"master:key":        {},
		"master:keys":       {},
		"encryption:key":    {},
		"encryption:keys":   {},
		"auth:key":          {},
		"auth:keys":         {},
		"webhook:secret":    {},
		"webhook:secrets":   {},
		"ssh:key":           {},
		"ssh:keys":          {},
		"conn:string":       {},
		"connection:string": {},
		"database:url":      {},
		"db:url":            {},
		"redis:url":         {},
	}
	passwordSegments = map[string]struct{}{
		"password":  {},
		"passwords": {},
		"passwd":    {},
		"pwd":       {},
	}
	passwordPolicyQualifiers = map[string]struct{}{
		"min":        {},
		"max":        {},
		"length":     {},
		"policy":     {},
		"ttl":        {},
		"expire":     {},
		"expiry":     {},
		"age":        {},
		"history":    {},
		"complexity": {},
		"rules":      {},
	}
	passwordValueQualifiers = map[string]struct{}{
		"default": {},
		"value":   {},
		"raw":     {},
		"hash":    {},
		"plain":   {},
	}

	publicPasswordPolicyKeys = map[string]struct{}{
		"security.password_min_length":        {},
		"security.password_require_uppercase": {},
		"security.password_require_lowercase": {},
		"security.password_require_digit":     {},
		"security.password_require_symbol":    {},
	}

	// publicFeatureKeys are bootstrap feature switches consumed by anonymous clients through
	// /configs/public (the sign-in page hides sign-up/OAuth entry points based on them).
	// They carry no credentials, so public exposure is required even though they remain booleans
	// validated by knownBoolKeys.
	publicFeatureKeys = map[string]struct{}{
		"feature.registration_enabled": {},
		"feature.oauth_enabled":        {},
	}
)

func keyTrimLower(key string) string {
	return strings.ToLower(strings.TrimSpace(key))
}

func splitConfigKeyParts(key string) []string {
	raw := strings.TrimSpace(key)
	if raw == "" {
		return nil
	}
	rawParts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == '.' || r == '_' || r == '-' || r == ':'
	})
	parts := make([]string, 0, len(rawParts))
	for _, seg := range rawParts {
		runes := []rune(seg)
		start := 0
		for i := 1; i < len(runes); i++ {
			prev := runes[i-1]
			curr := runes[i]
			nextIsLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
			// Split on lower/digit -> Upper (smtpPassword, v2Token) and ACRONYM -> Word (HTTPAuthKey).
			isBoundary := (unicode.IsUpper(curr) && (unicode.IsLower(prev) || unicode.IsDigit(prev))) ||
				(unicode.IsUpper(curr) && unicode.IsUpper(prev) && nextIsLower)
			if isBoundary {
				parts = append(parts, strings.ToLower(string(runes[start:i])))
				start = i
			}
		}
		if start < len(runes) {
			parts = append(parts, strings.ToLower(string(runes[start:])))
		}
	}
	return parts
}

// IsSensitiveKey reports whether a configuration key likely holds credentials or secrets
// and must therefore be blocked from public exposure and redacted in audit logs.
// Policy knobs such as "security.password_min_length" are intentionally allowed.
func IsSensitiveKey(key string) bool {
	if isPublicPasswordPolicyKey(keyTrimLower(key)) {
		return false
	}
	parts := splitConfigKeyParts(key)
	if len(parts) == 0 {
		return false
	}
	hasPassword := false
	hasPolicyQualifier := false
	hasValueQualifier := false
	for i, part := range parts {
		if _, ok := sensitiveSingleSegments[part]; ok {
			return true
		}
		if i+1 < len(parts) {
			if _, ok := sensitivePairSegments[part+":"+parts[i+1]]; ok {
				return true
			}
		}
		if _, ok := passwordSegments[part]; ok {
			hasPassword = true
		}
		if _, ok := passwordPolicyQualifiers[part]; ok {
			hasPolicyQualifier = true
		}
		if _, ok := passwordValueQualifiers[part]; ok {
			hasValueQualifier = true
		}
	}
	return hasPassword && (!hasPolicyQualifier || hasValueQualifier)
}

func isPublicPasswordPolicyKey(normKey string) bool {
	_, ok := publicPasswordPolicyKeys[normKey]
	return ok
}

func isPublicFeatureKey(normKey string) bool {
	_, ok := publicFeatureKeys[normKey]
	return ok
}

func isManagedLogoKey(normKey string) bool {
	return normKey == KeySiteLogoFileID || normKey == PublicKeySiteLogoURL
}

func isPublicExposureForbidden(key string) bool {
	normKey := keyTrimLower(key)
	if normKey == KeySiteLogoFileID {
		return true
	}
	if isPublicPasswordPolicyKey(normKey) || isPublicFeatureKey(normKey) {
		return false
	}
	if isKnownPolicyKey(normKey) {
		return true
	}
	return IsSensitiveKey(key)
}

func isKnownPolicyKey(normKey string) bool {
	if _, ok := knownIntRangeRules[normKey]; ok {
		return true
	}
	if _, ok := knownBoolKeys[normKey]; ok {
		return true
	}
	return normKey == "security.allowed_email_domains"
}
