package apikey

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/modules/apikey/internal/apikeydb"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/database"
)

// Repository encapsulates persistence for personal API keys.
type Repository struct {
	q *apikeydb.Queries
}

// NewRepository constructs a Repository backed by the given pgx pool.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{q: apikeydb.New(pool)}
}

// Create persists a key only while its owner is active; the SQL lock serializes with disable.
func (r *Repository) Create(ctx context.Context, params *apikeydb.CreateAPIKeyParams) (apikeydb.CreateAPIKeyRow, error) {
	row, err := r.q.CreateAPIKey(ctx, *params)
	if errors.Is(err, pgx.ErrNoRows) {
		return apikeydb.CreateAPIKeyRow{}, apperr.Unauthorized(CodeUnauthorized, "api key owner is not active")
	}
	if err != nil {
		return apikeydb.CreateAPIKeyRow{}, database.MapError(err)
	}
	return row, nil
}

// ListByUser returns all non-revoked API keys for userID.
func (r *Repository) ListByUser(ctx context.Context, userID uuid.UUID) ([]apikeydb.ListAPIKeysByUserRow, error) {
	rows, err := r.q.ListAPIKeysByUser(ctx, userID)
	if err != nil {
		return nil, database.MapError(err)
	}
	return rows, nil
}

// GetByHash looks up an active API key by its SHA-256 hash.
func (r *Repository) GetByHash(ctx context.Context, keyHash string) (apikeydb.GetAPIKeyByHashRow, error) {
	row, err := r.q.GetAPIKeyByHash(ctx, keyHash)
	if err != nil {
		return apikeydb.GetAPIKeyByHashRow{}, database.MapError(err)
	}
	return row, nil
}

// Revoke marks an API key as revoked for userID.
func (r *Repository) Revoke(ctx context.Context, id, userID uuid.UUID) (int64, error) {
	n, err := r.q.RevokeAPIKey(ctx, apikeydb.RevokeAPIKeyParams{
		ID:     id,
		UserID: userID,
	})
	if err != nil {
		return 0, database.MapError(err)
	}
	return n, nil
}

// RevokeByUser soft-revokes all active API keys belonging to userID.
func (r *Repository) RevokeByUser(ctx context.Context, userID uuid.UUID) error {
	if err := r.q.RevokeAPIKeysByUser(ctx, userID); err != nil {
		return database.MapError(err)
	}
	return nil
}

// TouchLastUsed updates the last_used_at timestamp for an API key.
func (r *Repository) TouchLastUsed(ctx context.Context, id uuid.UUID) error {
	return r.q.TouchAPIKeyLastUsed(ctx, id)
}

func isExpired(expiresAt *time.Time, now time.Time) bool {
	return expiresAt != nil && !expiresAt.After(now)
}
