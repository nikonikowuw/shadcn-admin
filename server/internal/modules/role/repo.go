package role

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/modules/role/internal/roledb"
	"tianshu/server/internal/platform/database"
)

// Repo provides PostgreSQL persistence for roles.
type Repo struct {
	pool    *pgxpool.Pool
	queries *roledb.Queries
}

// NewRepo constructs a role repository.
func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{
		pool:    pool,
		queries: roledb.New(pool),
	}
}

// Create inserts a new role.
func (r *Repo) Create(ctx context.Context, arg *roledb.CreateRoleParams) (roledb.Role, error) {
	row, err := r.queries.CreateRole(ctx, *arg)
	if err != nil {
		return roledb.Role{}, database.MapError(err)
	}
	return row, nil
}

// GetByID fetches a role by primary key.
func (r *Repo) GetByID(ctx context.Context, id uuid.UUID) (roledb.Role, error) {
	row, err := r.queries.GetRoleByID(ctx, id)
	if err != nil {
		return roledb.Role{}, database.MapError(err)
	}
	return row, nil
}

// List returns all roles.
func (r *Repo) List(ctx context.Context) ([]roledb.Role, error) {
	rows, err := r.queries.ListRoles(ctx)
	if err != nil {
		return nil, database.MapError(err)
	}
	return rows, nil
}

// Update updates a role.
func (r *Repo) Update(ctx context.Context, arg roledb.UpdateRoleParams) (roledb.Role, error) {
	row, err := r.queries.UpdateRole(ctx, arg)
	if err != nil {
		return roledb.Role{}, database.MapError(err)
	}
	return row, nil
}

// Delete removes a non-system role.
func (r *Repo) Delete(ctx context.Context, id uuid.UUID) (int64, error) {
	n, err := r.queries.DeleteRole(ctx, id)
	if err != nil {
		return 0, database.MapError(err)
	}
	return n, nil
}

// ListPermissionIDs returns all permission IDs assigned to a role.
func (r *Repo) ListPermissionIDs(ctx context.Context, roleID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := r.queries.ListRolePermissionIDs(ctx, roleID)
	if err != nil {
		return nil, database.MapError(err)
	}
	return ids, nil
}

// SetPermissions atomically replaces all permissions assigned to a role.
func (r *Repo) SetPermissions(ctx context.Context, roleID uuid.UUID, permissionIDs []uuid.UUID) error {
	// 在同一事务内先清空旧关联再写入新关联，保证角色权限全量覆盖的原子性。
	return database.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.queries.WithTx(tx)
		if err := q.DeleteRolePermissions(ctx, roleID); err != nil {
			return database.MapError(err)
		}
		for _, pid := range permissionIDs {
			if err := q.AddRolePermission(ctx, roledb.AddRolePermissionParams{
				RoleID:       roleID,
				PermissionID: pid,
			}); err != nil {
				return database.MapError(err)
			}
		}
		return nil
	})
}
