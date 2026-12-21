package security_test

import (
	"context"
	"testing"
	"time"

	"tianshu/server/internal/platform/security"
)

func TestNewIDIsUUIDv7(t *testing.T) {
	id, err := security.NewID()
	if err != nil {
		t.Fatalf("NewID failed: %v", err)
	}
	if id.Version() != 7 {
		t.Fatalf("expected UUID version 7, got %d", id.Version())
	}
}

func TestPasswordHashAndVerify(t *testing.T) {
	hash, err := security.HashPasswordContext(t.Context(), "S3cur3P@ssw0rd!")
	if err != nil {
		t.Fatalf("HashPasswordContext failed: %v", err)
	}

	ok, err := security.VerifyPasswordContext(t.Context(), "S3cur3P@ssw0rd!", hash)
	if err != nil || !ok {
		t.Fatalf("expected valid password verification, got ok=%v err=%v", ok, err)
	}

	wrong, err := security.VerifyPasswordContext(t.Context(), "wrong-password", hash)
	if err != nil || wrong {
		t.Fatalf("expected wrong password rejection, got ok=%v err=%v", wrong, err)
	}
}

func TestDummyPasswordHashAndVerify(t *testing.T) {
	// The dummy hash must be a valid PHC argon2id string with production parameters,
	// otherwise the timing equalization would fail fast instead of doing the work.
	ok, err := security.VerifyPasswordContext(t.Context(), "any-candidate-password", security.DummyPasswordHash)
	if err != nil {
		t.Fatalf("DummyPasswordHash must be a valid PHC argon2id hash: %v", err)
	}
	if ok {
		t.Fatal("DummyPasswordHash must not accept arbitrary candidate passwords")
	}

	// VerifyDummyPasswordContext must complete without panicking and return nothing.
	security.VerifyDummyPasswordContext(t.Context(), "any-candidate-password")
}

func TestJWTIssueParseAndExpiry(t *testing.T) {
	mgr, err := security.NewJWTManager("test-secret-that-is-at-least-32-bytes-long", "tianshu", 15*time.Minute)
	if err != nil {
		t.Fatalf("NewJWTManager failed: %v", err)
	}

	uid, err := security.NewID()
	if err != nil {
		t.Fatalf("NewID failed: %v", err)
	}

	token, err := mgr.IssueAccessToken(uid, "admin", time.Now())
	if err != nil {
		t.Fatalf("IssueAccessToken failed: %v", err)
	}

	claims, err := mgr.ParseAccessToken(token)
	if err != nil {
		t.Fatalf("ParseAccessToken failed: %v", err)
	}
	if claims.UserID != uid || claims.Role != "admin" {
		t.Fatalf("unexpected claims: %+v", claims)
	}

	expired, err := mgr.IssueAccessToken(uid, "user", time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatalf("IssueAccessToken expired failed: %v", err)
	}
	if _, err := mgr.ParseAccessToken(expired); err == nil {
		t.Fatal("expected expired token to fail verification")
	}
}

func TestRefreshTokenAndHash(t *testing.T) {
	t1, err := security.GenerateRefreshToken()
	if err != nil {
		t.Fatalf("GenerateRefreshToken failed: %v", err)
	}
	t2, err := security.GenerateRefreshToken()
	if err != nil {
		t.Fatalf("GenerateRefreshToken failed: %v", err)
	}
	if t1 == t2 {
		t.Fatal("expected distinct random refresh tokens")
	}
	h1 := security.HashToken(t1)
	if len(h1) != 64 || h1 != security.HashToken(t1) {
		t.Fatalf("unexpected token hash: %q", h1)
	}
}

func TestPrincipalContextRoundTrip(t *testing.T) {
	if _, ok := security.PrincipalFromContext(context.Background()); ok {
		t.Fatal("expected no principal in empty context")
	}

	uid, err := security.NewID()
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}
	ctx := security.WithPrincipal(context.Background(), security.Principal{
		UserID: uid,
		Role:   security.RoleAdmin,
	})
	got, ok := security.PrincipalFromContext(ctx)
	if !ok || got.UserID != uid || got.Role != security.RoleAdmin {
		t.Fatalf("unexpected principal: ok=%v got=%+v", ok, got)
	}
}
