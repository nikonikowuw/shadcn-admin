package security

import (
	"strings"
	"testing"
)

func TestEncryptDecryptSecretRoundTrip(t *testing.T) {
	key := DeriveEncryptionKey("my-strong-master-secret-0123456789", "tianshu-oauth-secret-v1")
	plain := "ghp_super_secret_token_9876"

	enc, err := EncryptSecret(key, plain)
	if err != nil {
		t.Fatalf("EncryptSecret: %v", err)
	}
	if enc == plain || !strings.HasPrefix(enc, "v1:") {
		t.Fatalf("expected versioned ciphertext, got %q", enc)
	}

	got, err := DecryptSecret(key, enc)
	if err != nil {
		t.Fatalf("DecryptSecret: %v", err)
	}
	if got != plain {
		t.Fatalf("DecryptSecret = %q, want %q", got, plain)
	}

	wrongKey := DeriveEncryptionKey("different-master-secret-0123456789", "tianshu-oauth-secret-v1")
	if _, err := DecryptSecret(wrongKey, enc); err == nil {
		t.Fatal("expected decryption failure with wrong key")
	}

	if _, err := DecryptSecret(key, enc+"tampered"); err == nil {
		t.Fatal("expected decryption failure for tampered ciphertext")
	}
}

func TestSecretHint(t *testing.T) {
	if got := SecretHint(""); got != "" {
		t.Fatalf("expected empty hint, got %q", got)
	}
	if got := SecretHint("abc"); got != "••••" {
		t.Fatalf("expected masked short hint, got %q", got)
	}
	if got := SecretHint("super-secret-abcd"); got != "••••abcd" {
		t.Fatalf("expected last-4 hint, got %q", got)
	}
}
