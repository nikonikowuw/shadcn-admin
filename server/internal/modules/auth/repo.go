package auth

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/modules/auth/internal/authdb"
	"tianshu/server/internal/platform/database"
)

// Repo wraps PostgreSQL persistence for users and refresh tokens.
type Repo struct {
	pool    *pgxpool.Pool
	queries *authdb.Queries
}

// NewRepo creates an auth repository backed by pool.
func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{
		pool:    pool,
		queries: authdb.New(pool),
	}
}

// ListOAuthProviders returns all configured OAuth/OIDC providers ordered for display.
func (r *Repo) ListOAuthProviders(ctx context.Context) ([]authdb.OauthProvider, error) {
	rows, err := r.queries.ListOAuthProviders(ctx)
	if err != nil {
		return nil, database.MapError(err)
	}
	return rows, nil
}

// GetOAuthProviderByKey loads a single OAuth/OIDC provider configuration.
func (r *Repo) GetOAuthProviderByKey(ctx context.Context, key string) (authdb.OauthProvider, error) {
	row, err := r.queries.GetOAuthProviderByKey(ctx, key)
	if err != nil {
		return authdb.OauthProvider{}, database.MapError(err)
	}
	return row, nil
}

// UpsertOAuthProvider creates or updates an OAuth/OIDC provider configuration.
func (r *Repo) UpsertOAuthProvider(ctx context.Context, arg *authdb.UpsertOAuthProviderParams) (authdb.OauthProvider, error) {
	row, err := r.queries.UpsertOAuthProvider(ctx, *arg)
	if err != nil {
		return authdb.OauthProvider{}, database.MapError(err)
	}
	return row, nil
}

// DeleteOAuthProvider deletes a custom OAuth/OIDC provider and returns affected rows.
func (r *Repo) DeleteOAuthProvider(ctx context.Context, key string) (int64, error) {
	n, err := r.queries.DeleteOAuthProvider(ctx, key)
	if err != nil {
		return 0, database.MapError(err)
	}
	return n, nil
}

// GetUserByOAuthIdentity resolves a user bound to the given (provider, providerUserID) pair.
func (r *Repo) GetUserByOAuthIdentity(ctx context.Context, provider, providerUserID string) (authdb.User, error) {
	u, err := r.queries.GetUserByOAuthIdentity(ctx, authdb.GetUserByOAuthIdentityParams{
		Provider:       provider,
		ProviderUserID: providerUserID,
	})
	if err != nil {
		return authdb.User{}, database.MapError(err)
	}
	return u, nil
}

// CreateUserWithIdentityAndRefreshToken atomically creates a passwordless user,
// binds the external OAuth identity, and opens an initial refresh token family.
func (r *Repo) CreateUserWithIdentityAndRefreshToken(
	ctx context.Context,
	userParams *authdb.CreateUserParams,
	identityParams *authdb.CreateUserIdentityParams,
	tokenParams *authdb.CreateRefreshTokenParams,
) (authdb.User, error) {
	var created authdb.User
	err := database.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.queries.WithTx(tx)
		u, err := q.CreateUser(ctx, *userParams)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return errOAuthAccountExists().WithCause(err)
			}
			return database.MapError(err)
		}
		if _, err := q.CreateUserIdentity(ctx, *identityParams); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return errOAuthFailed(err)
			}
			return database.MapError(err)
		}
		if _, err := q.CreateRefreshToken(ctx, *tokenParams); err != nil {
			return database.MapError(err)
		}
		created = u
		return nil
	})
	return created, err
}

// CreateUserWithRefreshToken atomically creates a new user and initial refresh token row.
func (r *Repo) CreateUserWithRefreshToken(
	ctx context.Context,
	userParams *authdb.CreateUserParams,
	tokenParams *authdb.CreateRefreshTokenParams,
) (authdb.User, error) {
	var created authdb.User
	err := database.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.queries.WithTx(tx)
		u, err := q.CreateUser(ctx, *userParams)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return errEmailAlreadyExists().WithCause(err)
			}
			return database.MapError(err)
		}
		if _, err := q.CreateRefreshToken(ctx, *tokenParams); err != nil {
			return database.MapError(err)
		}
		created = u
		return nil
	})
	return created, err
}

// GetUserByEmailLower looks up a user case-insensitively by email.
func (r *Repo) GetUserByEmailLower(ctx context.Context, email string) (authdb.User, error) {
	u, err := r.queries.GetUserByEmailLower(ctx, email)
	if err != nil {
		return authdb.User{}, database.MapError(err)
	}
	return u, nil
}

// GetUserByID fetches a user by primary key.
func (r *Repo) GetUserByID(ctx context.Context, id uuid.UUID) (authdb.User, error) {
	u, err := r.queries.GetUserByID(ctx, id)
	if err != nil {
		return authdb.User{}, database.MapError(err)
	}
	return u, nil
}

// UpdateUserDisplayName updates display_name for user id.
func (r *Repo) UpdateUserDisplayName(ctx context.Context, id uuid.UUID, displayName string) (authdb.User, error) {
	u, err := r.queries.UpdateUserDisplayName(ctx, authdb.UpdateUserDisplayNameParams{
		ID:          id,
		DisplayName: displayName,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			current, currentErr := r.queries.GetUserByID(ctx, id)
			if currentErr == nil && current.Status != "active" {
				return authdb.User{}, errTokenInvalid()
			}
			if currentErr != nil && !errors.Is(currentErr, pgx.ErrNoRows) {
				return authdb.User{}, database.MapError(currentErr)
			}
		}
		return authdb.User{}, database.MapError(err)
	}
	return u, nil
}

// UpdateUserAvatar atomically locks the active user row, reads the previous avatar_file_id,
// and updates it to avatarFileID so concurrent uploads never orphan a newer avatar.
func (r *Repo) UpdateUserAvatar(ctx context.Context, id uuid.UUID, avatarFileID *uuid.UUID) (authdb.User, *uuid.UUID, error) {
	var updated authdb.User
	var prevAvatarID *uuid.UUID
	err := database.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.queries.WithTx(tx)
		prev, txErr := q.GetUserAvatarForUpdate(ctx, id)
		if txErr != nil {
			if errors.Is(txErr, pgx.ErrNoRows) {
				return errTokenInvalid()
			}
			return database.MapError(txErr)
		}
		prevAvatarID = prev

		u, txErr := q.UpdateUserAvatar(ctx, authdb.UpdateUserAvatarParams{
			ID:           id,
			AvatarFileID: avatarFileID,
		})
		if txErr != nil {
			return database.MapError(txErr)
		}
		updated = u
		return nil
	})
	if err != nil {
		return authdb.User{}, nil, err
	}
	return updated, prevAvatarID, nil
}

// UpdateUserPasswordAndRevokeTokens atomically updates password_hash and revokes all active refresh tokens for user id.
func (r *Repo) UpdateUserPasswordAndRevokeTokens(ctx context.Context, id uuid.UUID, passwordHash string) error {
	return database.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.queries.WithTx(tx)
		if err := q.UpdateUserPassword(ctx, authdb.UpdateUserPasswordParams{
			ID:           id,
			PasswordHash: &passwordHash,
		}); err != nil {
			return database.MapError(err)
		}
		if err := q.RevokeRefreshTokensByUser(ctx, id); err != nil {
			return database.MapError(err)
		}
		return nil
	})
}

// CreateRefreshToken inserts a hashed refresh token record.
func (r *Repo) CreateRefreshToken(ctx context.Context, params *authdb.CreateRefreshTokenParams) error {
	if _, err := r.queries.CreateRefreshToken(ctx, *params); err != nil {
		return database.MapError(err)
	}
	return nil
}

// RevokeRefreshTokenFamilyByHash signs out the entire session, even if its cookie was just rotated.
func (r *Repo) RevokeRefreshTokenFamilyByHash(ctx context.Context, tokenHash string) error {
	return database.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.queries.WithTx(tx)
		familyID, err := q.LockRefreshOwnerByHash(ctx, tokenHash)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return database.MapError(err)
		}
		return database.MapError(q.RevokeRefreshTokenFamily(ctx, familyID))
	})
}

// RevokeRefreshTokensByUser revokes all active refresh tokens owned by userID.
func (r *Repo) RevokeRefreshTokensByUser(ctx context.Context, userID uuid.UUID) error {
	return r.withRefreshOwnerLock(ctx, userID, func(q *authdb.Queries) error {
		return q.RevokeRefreshTokensByUser(ctx, userID)
	})
}

func (r *Repo) withRefreshOwnerLock(ctx context.Context, userID uuid.UUID, revoke func(*authdb.Queries) error) error {
	return database.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.queries.WithTx(tx)
		if _, err := q.LockRefreshOwner(ctx, userID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return database.MapError(err)
		}
		return database.MapError(revoke(q))
	})
}

// ListActiveRefreshTokensByUser returns active, unexpired refresh token rows for userID.
func (r *Repo) ListActiveRefreshTokensByUser(ctx context.Context, userID uuid.UUID) ([]authdb.ListActiveRefreshTokensByUserRow, error) {
	rows, err := r.queries.ListActiveRefreshTokensByUser(ctx, userID)
	if err != nil {
		return nil, database.MapError(err)
	}
	return rows, nil
}

// GetActiveRefreshTokenFamilyByHash resolves the active family_id for userID and tokenHash,
// returning uuid.Nil when no matching active token exists.
func (r *Repo) GetActiveRefreshTokenFamilyByHash(ctx context.Context, userID uuid.UUID, tokenHash string) (uuid.UUID, error) {
	familyID, err := r.queries.GetActiveRefreshTokenFamilyByHash(ctx, authdb.GetActiveRefreshTokenFamilyByHashParams{
		UserID:    userID,
		TokenHash: tokenHash,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, nil
		}
		return uuid.Nil, database.MapError(err)
	}
	return familyID, nil
}

// RevokeRefreshTokenFamilyByUser revokes all active tokens in familyID owned by userID.
func (r *Repo) RevokeRefreshTokenFamilyByUser(ctx context.Context, familyID, userID uuid.UUID) (int64, error) {
	var n int64
	err := r.withRefreshOwnerLock(ctx, userID, func(q *authdb.Queries) error {
		var err error
		n, err = q.RevokeRefreshTokenFamilyByUser(ctx, authdb.RevokeRefreshTokenFamilyByUserParams{
			FamilyID: familyID,
			UserID:   userID,
		})
		return err
	})
	return n, err
}

// RevokeOtherRefreshTokensByUser revokes all active tokens for userID except keepFamilyID.
func (r *Repo) RevokeOtherRefreshTokensByUser(ctx context.Context, userID, keepFamilyID uuid.UUID) error {
	return r.withRefreshOwnerLock(ctx, userID, func(q *authdb.Queries) error {
		return q.RevokeOtherRefreshTokensByUser(ctx, authdb.RevokeOtherRefreshTokensByUserParams{
			UserID:   userID,
			FamilyID: keepFamilyID,
		})
	})
}

// refreshReuseGrace is the window after a rotation during which replaying the
// just-revoked token is treated as a benign concurrent-tab race (stale) rather
// than token theft. Replays outside this window still revoke the whole family.
const refreshReuseGrace = 10 * time.Second

// RotateOutcome captures the committed result of an atomic refresh token rotation attempt.
type RotateOutcome struct {
	UserID        uuid.UUID
	ReuseDetected bool
	Stale         bool
	Expired       bool
}

// RotateRefreshToken serializes session changes by owner, and prepares the response before committing.
func (r *Repo) RotateRefreshToken(
	ctx context.Context,
	oldHash string,
	newID uuid.UUID,
	newHash string,
	newExpiresAt time.Time,
	meta SessionMetadata,
	prepare func(*authdb.User, userResponseStore) error,
) (RotateOutcome, error) {
	var outcome RotateOutcome

	err := database.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.queries.WithTx(tx)

		// Lock the owner before touching tokens, matching account administration's lock order.
		// The subsequent statement sees the latest token state after any lock wait.
		if _, err := q.LockRefreshOwnerByHash(ctx, oldHash); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errRefreshInvalid()
			}
			return database.MapError(err)
		}

		stored, err := q.GetRefreshTokenByHashForUpdate(ctx, oldHash)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errRefreshInvalid()
			}
			return database.MapError(err)
		}

		// A revoked token whose replacement happened within the grace window is
		// most likely a concurrent tab replaying the previous cookie: commit with
		// no mutations and let the handler answer STALE without clearing the new
		// cookie. Reuse outside the window (or a revocation without replacement,
		// e.g. logout or family revocation) triggers full family revocation.
		// Compare against PostgreSQL's own NOW() from the FOR UPDATE query so clock
		// skew across API replicas cannot shrink the grace window or extend expiry.
		dbNow := stored.DbNow
		if stored.RevokedAt != nil {
			if stored.ReplacedBy != nil && dbNow.Sub(*stored.RevokedAt) <= refreshReuseGrace {
				outcome.Stale = true
				return nil
			}
			if revErr := q.RevokeRefreshTokenFamily(ctx, stored.FamilyID); revErr != nil {
				return database.MapError(revErr)
			}
			outcome.UserID = stored.UserID
			outcome.ReuseDetected = true
			return nil
		}

		if !stored.ExpiresAt.After(dbNow) {
			if revErr := q.RevokeRefreshToken(ctx, authdb.RevokeRefreshTokenParams{
				ID:         stored.ID,
				ReplacedBy: nil,
			}); revErr != nil {
				return database.MapError(revErr)
			}
			outcome.Expired = true
			return nil
		}

		user, err := q.GetUserByID(ctx, stored.UserID)
		if err != nil {
			return database.MapError(err)
		}
		if user.Status != "active" {
			return errRefreshInvalid()
		}
		if err := prepare(&user, q); err != nil {
			return err
		}

		if _, createErr := q.CreateRefreshToken(ctx, authdb.CreateRefreshTokenParams{
			ID:        newID,
			UserID:    stored.UserID,
			FamilyID:  stored.FamilyID,
			TokenHash: newHash,
			ExpiresAt: newExpiresAt,
			UserAgent: meta.UserAgent,
			IpAddress: meta.IPAddress,
		}); createErr != nil {
			return database.MapError(createErr)
		}

		if revErr := q.RevokeRefreshToken(ctx, authdb.RevokeRefreshTokenParams{
			ID:         stored.ID,
			ReplacedBy: &newID,
		}); revErr != nil {
			return database.MapError(revErr)
		}

		return nil
	})
	if err != nil {
		return RotateOutcome{}, err
	}

	return outcome, nil
}

// DeleteExpiredRefreshTokens removes refresh tokens expired or revoked over 7 days ago.
func (r *Repo) DeleteExpiredRefreshTokens(ctx context.Context) (int64, error) {
	n, err := r.queries.DeleteExpiredRefreshTokens(ctx)
	if err != nil {
		return 0, database.MapError(err)
	}
	return n, nil
}

// ListUserRoleCodes returns active role codes assigned to a user.
func (r *Repo) ListUserRoleCodes(ctx context.Context, userID uuid.UUID) ([]string, error) {
	codes, err := r.queries.ListUserRoleCodes(ctx, userID)
	if err != nil {
		return nil, database.MapError(err)
	}
	return codes, nil
}

// ListUserPermissions returns active permissions assigned to a user via active roles.
func (r *Repo) ListUserPermissions(ctx context.Context, userID uuid.UUID) ([]authdb.ListUserPermissionsRow, error) {
	rows, err := r.queries.ListUserPermissions(ctx, userID)
	if err != nil {
		return nil, database.MapError(err)
	}
	return rows, nil
}

// ListAllActivePermissions returns all active permissions (used for super_admin).
func (r *Repo) ListAllActivePermissions(ctx context.Context) ([]authdb.ListAllActivePermissionsRow, error) {
	rows, err := r.queries.ListAllActivePermissions(ctx)
	if err != nil {
		return nil, database.MapError(err)
	}
	return rows, nil
}

// CountSuperAdminUsers returns the number of users assigned to the super_admin role.
func (r *Repo) CountSuperAdminUsers(ctx context.Context) (int64, error) {
	n, err := r.queries.CountSuperAdminUsers(ctx)
	if err != nil {
		return 0, database.MapError(err)
	}
	return n, nil
}

// IsSystemSetupComplete reports whether the one-time super_admin setup flag is set.
func (r *Repo) IsSystemSetupComplete(ctx context.Context) (bool, error) {
	completed, err := r.queries.GetSystemSetupComplete(ctx)
	if err != nil {
		return false, database.MapError(err)
	}
	return completed, nil
}

// GetAuthzCacheVersion reads the shared RBAC cache version used to invalidate snapshots across replicas.
func (r *Repo) GetAuthzCacheVersion(ctx context.Context) (int64, error) {
	version, err := r.queries.GetAuthzCacheVersion(ctx)
	if err != nil {
		return 0, database.MapError(err)
	}
	return version, nil
}

// IsUserActive reports whether the user still exists with an active status.
func (r *Repo) IsUserActive(ctx context.Context, userID uuid.UUID) (bool, error) {
	active, err := r.queries.IsUserActive(ctx, userID)
	if err != nil {
		return false, database.MapError(err)
	}
	return active, nil
}

// IsLoginGuardLocked reports whether the hashed login-guard key is currently locked.
func (r *Repo) IsLoginGuardLocked(ctx context.Context, keyHash string) (bool, error) {
	locked, err := r.queries.IsLoginGuardLocked(ctx, keyHash)
	if err != nil {
		return false, database.MapError(err)
	}
	return locked, nil
}

// RecordLoginGuardFailure increments the hashed key's failure count and applies exponential backoff.
func (r *Repo) RecordLoginGuardFailure(ctx context.Context, keyHash string, policy LoginGuardPolicy, staleTTL time.Duration) error {
	return database.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.queries.WithTx(tx)
		if err := q.EnsureLoginGuardEntry(ctx, keyHash); err != nil {
			return database.MapError(err)
		}
		entry, err := q.GetLoginGuardEntryForUpdate(ctx, keyHash)
		if err != nil {
			return database.MapError(err)
		}

		failures := int(entry.FailureCount)
		lockedUntil := entry.LockedUntil
		now := entry.DatabaseNow
		if now.Sub(entry.LastSeenAt) >= staleTTL && (lockedUntil == nil || !now.Before(*lockedUntil)) {
			failures = 0
			lockedUntil = nil
		}
		failures++
		if failures >= policy.MaxAttempts {
			delay := policy.BaseDelay
			for range failures - policy.MaxAttempts {
				delay *= 2
				if delay >= policy.MaxDelay {
					delay = policy.MaxDelay
					break
				}
			}
			until := now.Add(delay)
			lockedUntil = &until
		}
		return database.MapError(q.UpdateLoginGuardEntry(ctx, authdb.UpdateLoginGuardEntryParams{
			KeyHash:      keyHash,
			FailureCount: int32(failures),
			LockedUntil:  lockedUntil,
		}))
	})
}

// ResetLoginGuardFailures clears the hashed key's failure count and lock.
func (r *Repo) ResetLoginGuardFailures(ctx context.Context, keyHash string) error {
	return database.MapError(r.queries.ResetLoginGuardFailures(ctx, keyHash))
}

// DeleteStaleLoginGuardFailures removes entries not seen since cutoff and returns the count.
func (r *Repo) DeleteStaleLoginGuardFailures(ctx context.Context, cutoff time.Time) (int64, error) {
	count, err := r.queries.DeleteStaleLoginGuardFailures(ctx, cutoff)
	if err != nil {
		return 0, database.MapError(err)
	}
	return count, nil
}

var errSystemAlreadyInitialized = errors.New("system is already initialized")

// CreateSuperAdmin atomically creates the initial super_admin user and assigns the super_admin role.
func (r *Repo) CreateSuperAdmin(ctx context.Context, userParams *authdb.CreateUserParams) (authdb.User, error) {
	var created authdb.User
	err := database.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.queries.WithTx(tx)
		completed, err := q.GetSystemSetupCompleteForUpdate(ctx)
		if err != nil {
			return database.MapError(err)
		}
		if completed {
			return errSystemAlreadyInitialized
		}
		roleID, err := q.GetRoleIDByCodeForUpdate(ctx, "super_admin")
		if err != nil {
			return database.MapError(err)
		}
		u, err := q.CreateUser(ctx, *userParams)
		if err != nil {
			return database.MapError(err)
		}
		if err := q.AssignUserRole(ctx, authdb.AssignUserRoleParams{
			UserID: u.ID,
			RoleID: roleID,
		}); err != nil {
			return database.MapError(err)
		}
		if err := q.MarkSystemSetupComplete(ctx); err != nil {
			return database.MapError(err)
		}
		created = u
		return nil
	})
	return created, err
}
