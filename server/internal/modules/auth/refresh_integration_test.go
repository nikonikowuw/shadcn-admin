//go:build integration

package auth

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/auth/internal/authdb"
	"tianshu/server/internal/platform/config"
	"tianshu/server/internal/platform/database"
	"tianshu/server/migrations"
)

func TestIntegrationRefreshRollbackAndLogout(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cfg := config.Default()
	cfg.Database.DSN = dsn
	pool, err := database.NewPool(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := database.MigrateUp(ctx, pool, migrations.FS); err != nil {
		t.Fatal(err)
	}

	r := NewRepo(pool)
	userID, tokenID, familyID := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	oldHash, newHash := uuid.NewString(), uuid.NewString()
	expires := time.Now().Add(time.Hour)
	if _, err := r.CreateUserWithRefreshToken(ctx,
		&authdb.CreateUserParams{ID: userID, Email: userID.String() + "@example.com", DisplayName: "Session test"},
		&authdb.CreateRefreshTokenParams{ID: tokenID, UserID: userID, FamilyID: familyID, TokenHash: oldHash, ExpiresAt: expires},
	); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanupCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer stop()
		if _, err := pool.Exec(cleanupCtx, "DELETE FROM users WHERE id = $1", userID); err != nil {
			t.Error(err)
		}
	}()

	newID := uuid.Must(uuid.NewV7())
	prepErr := errors.New("response preparation failed")
	if _, err := r.RotateRefreshToken(ctx, oldHash, newID, newHash, expires, SessionMetadata{},
		func(*authdb.User, userResponseStore) error { return prepErr },
	); !errors.Is(err, prepErr) {
		t.Fatalf("expected response preparation error, got %v", err)
	}
	sessions, err := r.ListActiveRefreshTokensByUser(ctx, userID)
	if err != nil || len(sessions) != 1 || sessions[0].ID != tokenID {
		t.Fatalf("failed refresh must leave original token active: %v, %v", sessions, err)
	}

	preparing, release := make(chan struct{}), make(chan struct{})
	rotated, loggedOut := make(chan error, 1), make(chan error, 1)
	go func() {
		outcome, err := r.RotateRefreshToken(ctx, oldHash, newID, newHash, expires, SessionMetadata{},
			func(*authdb.User, userResponseStore) error {
				close(preparing)
				select {
				case <-release:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			},
		)
		if err == nil && (outcome.Expired || outcome.ReuseDetected || outcome.Stale) {
			err = errors.New("original refresh token was not eligible for retry")
		}
		rotated <- err
	}()
	select {
	case <-preparing:
	case err := <-rotated:
		t.Fatalf("refresh did not reach preparation: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	go func() { loggedOut <- r.RevokeRefreshTokenFamilyByHash(ctx, oldHash) }()
	close(release)
	if err := <-rotated; err != nil {
		t.Fatalf("refresh failed: %v", err)
	}
	if err := <-loggedOut; err != nil {
		t.Fatalf("logout failed: %v", err)
	}
	sessions, err = r.ListActiveRefreshTokensByUser(ctx, userID)
	if err != nil || len(sessions) != 0 {
		t.Fatalf("logout must revoke the rotated token too: %v, %v", sessions, err)
	}
}
