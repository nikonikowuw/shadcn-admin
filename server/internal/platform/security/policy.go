package security

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"tianshu/server/internal/platform/apperr"
)

// PasswordPolicy defines dynamic length and character-class rules for passwords.
type PasswordPolicy struct {
	MinLength        int
	RequireUppercase bool
	RequireLowercase bool
	RequireDigit     bool
	RequireSymbol    bool
}

// PasswordViolation represents a single password policy failure mapped to an API validation tag.
type PasswordViolation struct {
	Tag   string
	Param string
}

// ValidatePasswordPolicy validates password against policy and returns all violated rules.
func ValidatePasswordPolicy(password string, policy PasswordPolicy) []PasswordViolation {
	minLen := ClampPasswordMinLength(policy.MinLength)
	var violations []PasswordViolation

	if utf8.RuneCountInString(password) < minLen {
		violations = append(violations, PasswordViolation{
			Tag:   "min",
			Param: strconv.Itoa(minLen),
		})
	}

	var hasUpper, hasLower, hasDigit, hasSymbol bool
	for _, r := range password {
		switch {
		case unicode.IsUpper(r):
			hasUpper = true
		case unicode.IsLower(r):
			hasLower = true
		case unicode.IsDigit(r):
			hasDigit = true
		case unicode.IsPunct(r) || unicode.IsSymbol(r):
			hasSymbol = true
		}
	}

	if policy.RequireUppercase && !hasUpper {
		violations = append(violations, PasswordViolation{Tag: "password_uppercase"})
	}
	if policy.RequireLowercase && !hasLower {
		violations = append(violations, PasswordViolation{Tag: "password_lowercase"})
	}
	if policy.RequireDigit && !hasDigit {
		violations = append(violations, PasswordViolation{Tag: "password_digit"})
	}
	if policy.RequireSymbol && !hasSymbol {
		violations = append(violations, PasswordViolation{Tag: "password_symbol"})
	}

	return violations
}

// PasswordPolicyError validates password against policy and returns a VALIDATION_FAILED
// error containing every violated rule for field, or nil when valid.
func PasswordPolicyError(field, password string, policy PasswordPolicy) *apperr.AppError {
	violations := ValidatePasswordPolicy(password, policy)
	if len(violations) == 0 {
		return nil
	}
	details := make([]apperr.FieldDetail, 0, len(violations))
	for _, v := range violations {
		details = append(details, apperr.FieldDetail{
			Field: field,
			Tag:   v.Tag,
			Param: v.Param,
		})
	}
	return apperr.ValidationFailed(details)
}

var emailDomainLabelRe = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

// NormalizeEmailDomain trims whitespace, removes a single leading '@', lowercases,
// and validates that the result is an explicit DNS domain name (no wildcards or paths).
func NormalizeEmailDomain(raw string) (string, error) {
	d := strings.ToLower(strings.TrimSpace(raw))
	d = strings.TrimPrefix(d, "@")
	if d == "" {
		return "", errors.New("email domain must not be empty")
	}
	if len(d) > 253 {
		return "", errors.New("email domain exceeds 253 characters")
	}
	if strings.ContainsAny(d, "*@/?#: \t\r\n") {
		return "", fmt.Errorf("email domain %q contains disallowed characters", raw)
	}
	labels := strings.Split(d, ".")
	if len(labels) < 2 {
		return "", fmt.Errorf("email domain %q must contain at least one dot", raw)
	}
	for _, label := range labels {
		if !emailDomainLabelRe.MatchString(label) {
			return "", fmt.Errorf("email domain %q has an invalid label", raw)
		}
	}
	return d, nil
}

// ParseEmailDomainsJSON parses, normalizes, validates, and deduplicates a JSON array
// of allowed email domains. An empty array means all domains are permitted.
func ParseEmailDomainsJSON(raw string) ([]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return []string{}, nil
	}
	if !strings.HasPrefix(trimmed, "[") {
		return nil, errors.New("allowed email domains must be a JSON array of domain strings")
	}
	var items []string
	if err := json.Unmarshal([]byte(trimmed), &items); err != nil {
		return nil, errors.New("allowed email domains must be a JSON array of domain strings")
	}
	out := make([]string, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		domain, err := NormalizeEmailDomain(item)
		if err != nil {
			return nil, err
		}
		if _, exists := seen[domain]; exists {
			continue
		}
		seen[domain] = struct{}{}
		out = append(out, domain)
	}
	slices.Sort(out)
	return out, nil
}

// IsEmailDomainAllowed reports whether email matches one of the explicit allowed domains.
// An empty allowlist permits every valid email domain.
func IsEmailDomainAllowed(email string, allowedDomains []string) bool {
	if len(allowedDomains) == 0 {
		return true
	}
	norm := strings.ToLower(strings.TrimSpace(email))
	if parsed, err := mail.ParseAddress(norm); err == nil {
		norm = strings.ToLower(strings.TrimSpace(parsed.Address))
	}
	at := strings.LastIndex(norm, "@")
	if at <= 0 || at >= len(norm)-1 {
		return false
	}
	domain := norm[at+1:]
	for _, allowed := range allowedDomains {
		if domain == strings.ToLower(strings.TrimSpace(allowed)) {
			return true
		}
	}
	return false
}
