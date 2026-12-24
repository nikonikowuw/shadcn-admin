package permission

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/modules/permission/internal/permissiondb"
	"tianshu/server/internal/platform/database"
)

const (
	pgCodeUniqueViolation     = "23505"
	pgCodeForeignKeyViolation = "23503"
	pgCodeRestrictViolation   = "23001"

	// "PERM" transaction-scoped advisory lock key serializing permission hierarchy mutations
	// without locking every row in the permissions table.
	permissionHierarchyLockKey int64 = 0x5045524D
)

// Repo provides PostgreSQL persistence for permissions.
type Repo struct {
	pool    *pgxpool.Pool
	queries *permissiondb.Queries
}

// NewRepo constructs a permission repository.
func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{
		pool:    pool,
		queries: permissiondb.New(pool),
	}
}

// Create inserts a new permission record.
func (r *Repo) Create(ctx context.Context, arg *permissiondb.CreatePermissionParams) (permissiondb.Permission, error) {
	p, err := r.queries.CreatePermission(ctx, *arg)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			switch pgErr.Code {
			case pgCodeUniqueViolation:
				return permissiondb.Permission{}, errAlreadyExists()
			case pgCodeForeignKeyViolation:
				return permissiondb.Permission{}, errParentNotFound()
			}
		}
		return permissiondb.Permission{}, database.MapError(err)
	}
	return p, nil
}

// GetByID fetches a permission by primary key.
func (r *Repo) GetByID(ctx context.Context, id uuid.UUID) (permissiondb.Permission, error) {
	p, err := r.queries.GetPermissionByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return permissiondb.Permission{}, errNotFound()
		}
		return permissiondb.Permission{}, database.MapError(err)
	}
	return p, nil
}

// ListAll returns all permissions ordered by sort_order.
func (r *Repo) ListAll(ctx context.Context) ([]permissiondb.Permission, error) {
	rows, err := r.queries.ListPermissions(ctx)
	if err != nil {
		return nil, database.MapError(err)
	}
	return rows, nil
}

// Update applies a partial permission update atomically. Hierarchy checks are serialized with a
// transaction-scoped advisory lock instead of row-locking the whole table, avoiding blocking
// concurrent FK KEY SHARE checks (child creation and role permission assignment).
func (r *Repo) Update(ctx context.Context, id uuid.UUID, patch *UpdatePatch) (permissiondb.Permission, error) {
	if patch == nil {
		patch = &UpdatePatch{}
	}
	var updated permissiondb.Permission

	err := database.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		if _, lockErr := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", permissionHierarchyLockKey); lockErr != nil {
			return database.MapError(lockErr)
		}
		q := r.queries.WithTx(tx)
		rows, err := q.ListPermissionsForHierarchyUpdate(ctx)
		if err != nil {
			return database.MapError(err)
		}

		parentMap := make(map[uuid.UUID]*uuid.UUID, len(rows))
		var existing permissiondb.Permission
		found := false
		for i := range rows {
			row := rows[i]
			parentMap[row.ID] = row.ParentID
			if row.ID == id {
				existing = row
				found = true
			}
		}
		if !found {
			return errNotFound()
		}

		parentID := existing.ParentID
		if patch.ParentID.Set {
			parentID = patch.ParentID.Value
			if hierErr := validateHierarchy(id, parentID, parentMap); hierErr != nil {
				return hierErr
			}
		}
		if existing.IsSystem && patch.Status != nil && *patch.Status == StatusDisabled {
			return errSystemImmutable()
		}

		params := permissiondb.UpdatePermissionParams{
			ID:        id,
			ParentID:  parentID,
			Name:      existing.Name,
			Type:      existing.Type,
			Path:      existing.Path,
			Icon:      existing.Icon,
			SortOrder: existing.SortOrder,
			Status:    existing.Status,
		}
		if patch.Name != nil {
			params.Name = *patch.Name
		}
		if patch.Type != nil {
			params.Type = *patch.Type
		}
		if patch.Path != nil {
			params.Path = *patch.Path
		}
		if patch.Icon != nil {
			params.Icon = *patch.Icon
		}
		if patch.SortOrder != nil {
			params.SortOrder = *patch.SortOrder
		}
		if patch.Status != nil {
			params.Status = *patch.Status
		}

		p, err := q.UpdatePermission(ctx, params)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				// Target row was concurrently deleted between the hierarchy snapshot and the update.
				return errNotFound()
			}
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == pgCodeForeignKeyViolation {
				return errParentNotFound()
			}
			return database.MapError(err)
		}
		updated = p
		return nil
	})
	if err != nil {
		return permissiondb.Permission{}, err
	}
	return updated, nil
}

// Delete removes a non-system leaf permission by ID.
func (r *Repo) Delete(ctx context.Context, id uuid.UUID) error {
	// 依赖外键 ON DELETE RESTRICT 原子拦截含子节点删除，SQL 侧同时排除系统内置权限；
	// 避免先查 CountChildren 再删除的 TOCTOU 竞态。
	n, err := r.queries.DeletePermission(ctx, id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && (pgErr.Code == pgCodeRestrictViolation || pgErr.Code == pgCodeForeignKeyViolation) {
			return errHasChildren()
		}
		return database.MapError(err)
	}
	if n == 0 {
		return errNotFound()
	}
	return nil
}
