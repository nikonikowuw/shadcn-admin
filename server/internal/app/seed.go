package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/platform/database"
)

const superAdminRoleCode = "super_admin"

type seedPerm struct {
	code      string
	parent    string
	name      string
	permType  string
	path      string
	icon      string
	sortOrder int32
}

// seedRBAC idempotently initializes the super_admin role and base system menus/permissions.
func seedRBAC(ctx context.Context, pool *pgxpool.Pool, _ *slog.Logger) error {
	return database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		if _, err := ensureSuperAdminRole(ctx, tx); err != nil {
			return err
		}

		if permErr := ensureBasePermissions(ctx, tx); permErr != nil {
			return permErr
		}
		return nil
	})
}

func ensureSuperAdminRole(ctx context.Context, tx pgx.Tx) (uuid.UUID, error) {
	var roleID uuid.UUID
	err := tx.QueryRow(ctx, `SELECT id FROM roles WHERE lower(code) = lower($1)`, superAdminRoleCode).Scan(&roleID)
	if err == nil {
		return roleID, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, fmt.Errorf("query super_admin role: %w", err)
	}

	roleID, err = uuid.NewV7()
	if err != nil {
		return uuid.Nil, fmt.Errorf("generate super_admin role id: %w", err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO roles (id, code, name, description, is_system, status)
		VALUES ($1, $2, 'Super Admin', 'System built-in super administrator', TRUE, 'active')
	`, roleID, superAdminRoleCode)
	if err != nil {
		return uuid.Nil, fmt.Errorf("insert super_admin role: %w", err)
	}
	return roleID, nil
}

func ensureBasePermissions(ctx context.Context, tx pgx.Tx) error {
	perms := []seedPerm{
		{code: "system", name: "System Management", permType: "menu", path: "/system", icon: "Settings", sortOrder: 100},
		{code: "system:users", parent: "system", name: "User Management", permType: "menu", path: "/system/users", icon: "Users", sortOrder: 10},
		{code: "user:read", parent: "system:users", name: "View Users", permType: "button", sortOrder: 1},
		{code: "user:create", parent: "system:users", name: "Create User", permType: "button", sortOrder: 2},
		{code: "user:update", parent: "system:users", name: "Update User", permType: "button", sortOrder: 3},
		{code: "user:delete", parent: "system:users", name: "Delete User", permType: "button", sortOrder: 4},
		{code: "user:assign", parent: "system:users", name: "Assign User Roles", permType: "button", sortOrder: 5},
		{code: "system:roles", parent: "system", name: "Role Management", permType: "menu", path: "/system/roles", icon: "Shield", sortOrder: 20},
		{code: "role:read", parent: "system:roles", name: "View Roles", permType: "button", sortOrder: 1},
		{code: "role:create", parent: "system:roles", name: "Create Role", permType: "button", sortOrder: 2},
		{code: "role:update", parent: "system:roles", name: "Update Role", permType: "button", sortOrder: 3},
		{code: "role:delete", parent: "system:roles", name: "Delete Role", permType: "button", sortOrder: 4},
		{code: "role:assign", parent: "system:roles", name: "Assign Role Permissions", permType: "button", sortOrder: 5},
		{code: "system:permissions", parent: "system", name: "Permission Management", permType: "menu", path: "/system/permissions", icon: "KeyRound", sortOrder: 30},
		{code: "permission:read", parent: "system:permissions", name: "View Permissions", permType: "button", sortOrder: 1},
		{code: "permission:create", parent: "system:permissions", name: "Create Permission", permType: "button", sortOrder: 2},
		{code: "permission:update", parent: "system:permissions", name: "Update Permission", permType: "button", sortOrder: 3},
		{code: "permission:delete", parent: "system:permissions", name: "Delete Permission", permType: "button", sortOrder: 4},
		{code: "system:audit-logs", parent: "system", name: "Audit Logs", permType: "menu", path: "/system/audit-logs", icon: "ScrollText", sortOrder: 40},
		{code: "audit_log:read", parent: "system:audit-logs", name: "View Audit Logs", permType: "button", sortOrder: 1},
	}

	idByCode := make(map[string]uuid.UUID, len(perms))
	for _, p := range perms {
		var existingID uuid.UUID
		err := tx.QueryRow(ctx, `SELECT id FROM permissions WHERE lower(code) = lower($1)`, p.code).Scan(&existingID)
		if err == nil {
			idByCode[p.code] = existingID
			// Ensure pre-existing seeded permissions are marked system-owned on upgrade.
			if _, markErr := tx.Exec(ctx, `UPDATE permissions SET is_system = TRUE WHERE id = $1 AND is_system = FALSE`, existingID); markErr != nil {
				return fmt.Errorf("mark permission %s as system: %w", p.code, markErr)
			}
			continue
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("query permission %s: %w", p.code, err)
		}

		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("generate permission id: %w", err)
		}

		var parentID *uuid.UUID
		if p.parent != "" {
			if pid, ok := idByCode[p.parent]; ok {
				parentID = &pid
			}
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO permissions (id, parent_id, code, name, type, path, icon, sort_order, status, is_system)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'active', TRUE)
		`, id, parentID, p.code, p.name, p.permType, p.path, p.icon, p.sortOrder)
		if err != nil {
			return fmt.Errorf("insert permission %s: %w", p.code, err)
		}
		idByCode[p.code] = id
	}
	return nil
}
