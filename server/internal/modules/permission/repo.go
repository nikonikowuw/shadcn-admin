package permission

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/modules/permission/internal/permissiondb"
	"tianshu/server/internal/platform/database"
)

// Repo provides PostgreSQL persistence for permissions.
type Repo struct {
	queries *permissiondb.Queries
}

// NewRepo constructs a permission repository.
func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{
		queries: permissiondb.New(pool),
	}
}

// Create inserts a new permission record.
func (r *Repo) Create(ctx context.Context, arg *permissiondb.CreatePermissionParams) (permissiondb.Permission, error) {
	p, err := r.queries.CreatePermission(ctx, *arg)
	if err != nil {
		return permissiondb.Permission{}, database.MapError(err)
	}
	return p, nil
}

// GetByID fetches a permission by primary key.
func (r *Repo) GetByID(ctx context.Context, id uuid.UUID) (permissiondb.Permission, error) {
	p, err := r.queries.GetPermissionByID(ctx, id)
	if err != nil {
		return permissiondb.Permission{}, database.MapError(err)
	}
	return p, nil
}

// GetByCode fetches a permission by its unique code.
func (r *Repo) GetByCode(ctx context.Context, code string) (permissiondb.Permission, error) {
	p, err := r.queries.GetPermissionByCode(ctx, code)
	if err != nil {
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

// Update updates an existing permission record.
func (r *Repo) Update(ctx context.Context, arg *permissiondb.UpdatePermissionParams) (permissiondb.Permission, error) {
	p, err := r.queries.UpdatePermission(ctx, *arg)
	if err != nil {
		return permissiondb.Permission{}, database.MapError(err)
	}
	return p, nil
}

// CountChildren returns the number of direct child permissions.
func (r *Repo) CountChildren(ctx context.Context, parentID uuid.UUID) (int64, error) {
	n, err := r.queries.CountChildPermissions(ctx, &parentID)
	if err != nil {
		return 0, database.MapError(err)
	}
	return n, nil
}

// Delete removes a permission by ID.
func (r *Repo) Delete(ctx context.Context, id uuid.UUID) (int64, error) {
	n, err := r.queries.DeletePermission(ctx, id)
	if err != nil {
		return 0, database.MapError(err)
	}
	return n, nil
}
