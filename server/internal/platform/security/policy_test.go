package security

import (
	"slices"
	"testing"
)

func TestValidatePasswordPolicy(t *testing.T) {
	pol := PasswordPolicy{
		MinLength:        10,
		RequireUppercase: true,
		RequireLowercase: true,
		RequireDigit:     true,
		RequireSymbol:    true,
	}

	if got := ValidatePasswordPolicy("Strong!123", pol); len(got) != 0 {
		t.Fatalf("expected valid password, got violations: %+v", got)
	}

	got := ValidatePasswordPolicy("weak", pol)
	wantTags := []string{"min", "password_uppercase", "password_digit", "password_symbol"}
	gotTags := make([]string, 0, len(got))
	for _, v := range got {
		gotTags = append(gotTags, v.Tag)
	}
	if !slices.Equal(gotTags, wantTags) {
		t.Fatalf("expected tags %v, got %v", wantTags, gotTags)
	}
}

func TestEmailDomainHelpers(t *testing.T) {
	domains, err := ParseEmailDomainsJSON(`["@Example.COM", " sub.example.com ", "example.com"]`)
	if err != nil {
		t.Fatalf("ParseEmailDomainsJSON: %v", err)
	}
	if !slices.Equal(domains, []string{"example.com", "sub.example.com"}) {
		t.Fatalf("unexpected normalized domains: %v", domains)
	}

	for _, bad := range []string{`["*.example.com"]`, `["localhost"]`, `["a/b.com"]`, `"not-an-array"`, `null`, `{}`} {
		if _, parseErr := ParseEmailDomainsJSON(bad); parseErr == nil {
			t.Errorf("expected error for invalid domains JSON %s", bad)
		}
	}

	if !IsEmailDomainAllowed("alice@EXAMPLE.com", domains) {
		t.Fatal("expected alice@EXAMPLE.com to match normalized allowlist")
	}
	if IsEmailDomainAllowed("bob@other.org", domains) {
		t.Fatal("expected bob@other.org to be rejected")
	}
	if !IsEmailDomainAllowed("anyone@anywhere.io", nil) {
		t.Fatal("expected empty allowlist to permit all domains")
	}
}
