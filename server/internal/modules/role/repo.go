package role

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/modules/role/internal/roledb"
	"tianshu/server/internal/platform/database"
)

const pgCodeForeignKeyViolation = "23503"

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

// ListActivePermissionIDs returns IDs of all active permissions (used for super_admin).
func (r *Repo) ListActivePermissionIDs(ctx context.Context) ([]uuid.UUID, error) {
	ids, err := r.queries.ListActivePermissionIDs(ctx)
	if err != nil {
		return nil, database.MapError(err)
	}
	return ids, nil
}

// ListPermissionCodesByIDs returns the permission codes for the given IDs.
func (r *Repo) ListPermissionCodesByIDs(ctx context.Context, ids []uuid.UUID) ([]string, error) {
	if len(ids) == 0 {
		return []string{}, nil
	}
	codes, err := r.queries.ListPermissionCodesByIDs(ctx, dedupeUUIDs(ids))
	if err != nil {
		return nil, database.MapError(err)
	}
	return codes, nil
}

// SetPermissions atomically replaces all permissions assigned to a non-system role.
func (r *Repo) SetPermissions(ctx context.Context, roleID uuid.UUID, permissionIDs []uuid.UUID) error {
	// 在同一事务内先对角色加行锁校验存在性与系统角色状态，再清空旧关联并批量写入新关联，消除 TOCTOU 竞态与 N+1 往返。
	return database.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.queries.WithTx(tx)

		locked, err := q.LockRoleByID(ctx, roleID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errNotFound()
			}
			return database.MapError(err)
		}
		if locked.IsSystem {
			return errSystemImmutable()
		}

		if err := q.DeleteRolePermissions(ctx, roleID); err != nil {
			return database.MapError(err)
		}

		if len(permissionIDs) > 0 {
			if err := q.AddRolePermissions(ctx, roledb.AddRolePermissionsParams{
				RoleID:        roleID,
				PermissionIds: dedupeUUIDs(permissionIDs),
			}); err != nil {
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) && pgErr.Code == pgCodeForeignKeyViolation {
					return errPermissionNotFound()
				}
				return database.MapError(err)
			}
		}

		return nil
	})
}

func dedupeUUIDs(ids []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]struct{}, len(ids))
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
