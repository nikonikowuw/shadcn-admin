package app

import (
	"context"
	"testing"
	"time"
)

func TestExactTTLHoursAndBuildBaseConfigs(t *testing.T) {
	if hours, ok := exactTTLHours(24 * time.Hour); !ok || hours != 24 {
		t.Fatalf("expected 24h -> (24, true), got (%d, %v)", hours, ok)
	}
	for _, d := range []time.Duration{0, 30 * time.Minute, 90 * time.Minute, 721 * time.Hour} {
		if _, ok := exactTTLHours(d); ok {
			t.Errorf("expected %v to be skipped from integer-hour seeding", d)
		}
	}

	configs := buildBaseConfigs(context.Background(), nil, seedDefaults{
		refreshTTL:  30 * time.Minute,
		maxUpload:   20 << 20,
		maxAvatar:   2 << 20,
		exportTTL:   168 * time.Hour,
		artifactTTL: 900 * time.Hour,
	})
	byKey := make(map[string]string, len(configs))
	for _, c := range configs {
		byKey[c.key] = c.value
	}
	if _, exists := byKey["security.session_ttl_display"]; exists {
		t.Fatal("security.session_ttl_display should no longer be seeded")
	}
	if _, exists := byKey["auth.refresh_token_ttl_hours"]; exists {
		t.Fatal("sub-hour refresh TTL must not be seeded as a default integer hour value")
	}
	if _, exists := byKey["task.artifact_ttl_hours"]; exists {
		t.Fatal(">720h artifact TTL must not be seeded as a clamped integer hour value")
	}
	if byKey["storage.default_export_ttl_hours"] != "168" {
		t.Fatalf("expected exact 168h export TTL seeded, got %q", byKey["storage.default_export_ttl_hours"])
	}
}

func TestFormatSessionTTL(t *testing.T) {
	cases := map[time.Duration]string{
		0:                  "",
		30 * time.Second:   "30s",
		45 * time.Minute:   "45m",
		36 * time.Hour:     "36h",
		7 * 24 * time.Hour: "7d",
	}
	for d, want := range cases {
		if got := formatSessionTTL(d); got != want {
			t.Errorf("formatSessionTTL(%v) = %q, want %q", d, got, want)
		}
	}
}
