package notification

import (
	"testing"
	"time"
)

func TestEffectiveNotificationRetentionClamps(t *testing.T) {
	if got := effectiveNotificationRetention(0); got != DefaultRetentionDays*24*time.Hour {
		t.Fatalf("zero retention = %v, want %dd", got, DefaultRetentionDays)
	}
	if got := effectiveNotificationRetention(-24 * time.Hour); got != DefaultRetentionDays*24*time.Hour {
		t.Fatalf("negative retention = %v, want %dd", got, DefaultRetentionDays)
	}
	if got := effectiveNotificationRetention(2 * 24 * time.Hour); got != 7*24*time.Hour {
		t.Fatalf("short retention = %v, want 7d", got)
	}
	if got := effectiveNotificationRetention(30 * 24 * time.Hour); got != 30*24*time.Hour {
		t.Fatalf("valid retention = %v, want 30d", got)
	}
}
