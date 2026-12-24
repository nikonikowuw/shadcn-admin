package auth

import (
	"net/netip"
	"strings"
	"testing"
	"unicode/utf8"

	"tianshu/server/internal/platform/httpx"
)

func TestIsDisallowedOAuthAddr(t *testing.T) {
	blocked := []string{
		"127.0.0.1",
		"10.0.0.1",
		"172.16.5.4",
		"192.168.1.10",
		"169.254.169.254",
		"100.64.0.1",
		"0.0.0.0",
		"::1",
		"fc00::1",
		"fe80::1",
		"::ffff:127.0.0.1",
		"::ffff:169.254.169.254",
	}
	for _, raw := range blocked {
		addr := netip.MustParseAddr(raw)
		if !isDisallowedOAuthAddr(addr) {
			t.Errorf("expected %s to be disallowed", raw)
		}
	}

	allowed := []string{
		"93.184.216.34",
		"1.1.1.1",
		"2606:2800:220:1:248:1893:25c8:1946",
	}
	for _, raw := range allowed {
		addr := netip.MustParseAddr(raw)
		if isDisallowedOAuthAddr(addr) {
			t.Errorf("expected %s to be allowed", raw)
		}
	}
}

func TestValidateOAuthURLHost(t *testing.T) {
	for _, raw := range []string{
		"https://localhost/idp",
		"https://sub.localhost/idp",
		"https://127.0.0.1/idp",
		"https://169.254.169.254/latest/meta-data",
		"https://10.0.0.8/oidc",
		"https://[::1]/oidc",
	} {
		if err := validateOAuthURLHost(raw); err == nil {
			t.Errorf("expected %q to be rejected", raw)
		}
	}
	if err := validateOAuthURLHost("https://accounts.google.com"); err != nil {
		t.Fatalf("expected public host to pass, got %v", err)
	}
}

func TestTruncateUTF8(t *testing.T) {
	// 171 copies of a 3-byte rune = 513 bytes; byte 512 falls mid-rune.
	input := strings.Repeat("鱼", 171)
	got := httpx.TruncateUTF8(input, 512)
	if len(got) > 512 {
		t.Fatalf("expected len <= 512, got %d", len(got))
	}
	if !utf8.ValidString(got) {
		t.Fatalf("expected valid UTF-8 after truncation, got invalid bytes at tail")
	}
	if len(got) != 510 {
		t.Fatalf("expected 510 bytes (170 runes), got %d", len(got))
	}
}
