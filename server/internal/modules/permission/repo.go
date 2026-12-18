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

// ListAll returns all permissions ordered by sort_order.
func (r *Repo) ListAll(ctx context.Context) ([]permissiondb.Permission, error) {
	rows, err := r.queries.ListPermissions(ctx)
	if err != nil {
		return nil, database.MapError(err)
	}
	return rows, nil
}

// Update atomically validates parent hierarchy under row locks and updates a permission record.
func (r *Repo) Update(ctx context.Context, arg *permissiondb.UpdatePermissionParams) (permissiondb.Permission, error) {
	var updated permissiondb.Permission

	// 在同一事务内按主键升序锁定权限树拓扑，消除并发换父节点产生环路或删除父节点的 TOCTOU 竞态。
	err := database.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.queries.WithTx(tx)
		rows, err := q.ListPermissionsForUpdate(ctx)
		if err != nil {
			return database.MapError(err)
		}

		parentMap := make(map[uuid.UUID]*uuid.UUID, len(rows))
		for i := range rows {
			parentMap[rows[i].ID] = rows[i].ParentID
		}
		if _, ok := parentMap[arg.ID]; !ok {
			return errNotFound()
		}
		if hierErr := validateHierarchy(arg.ID, arg.ParentID, parentMap); hierErr != nil {
			return hierErr
		}

		p, err := q.UpdatePermission(ctx, *arg)
		if err != nil {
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

// Delete removes a leaf permission by ID.
func (r *Repo) Delete(ctx context.Context, id uuid.UUID) error {
	// 依赖外键 ON DELETE RESTRICT 原子拦截含子节点删除，避免先查 CountChildren 再删除的 TOCTOU 竞态。
	n, err := r.queries.DeletePermission(ctx, id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgCodeForeignKeyViolation {
			return errHasChildren()
		}
		return database.MapError(err)
	}
	if n == 0 {
		return errNotFound()
	}
	return nil
}
