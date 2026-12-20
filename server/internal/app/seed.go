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

// seedRBAC idempotently initializes the super_admin role, base permissions,
// and default system parameters/dictionaries.
func seedRBAC(ctx context.Context, pool *pgxpool.Pool, _ *slog.Logger, defaultOAuthEnabled bool) error {
	return database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		if _, err := ensureSuperAdminRole(ctx, tx); err != nil {
			return err
		}

		if permErr := ensureBasePermissions(ctx, tx); permErr != nil {
			return permErr
		}

		if cfgErr := ensureBaseConfigs(ctx, tx, defaultOAuthEnabled); cfgErr != nil {
			return cfgErr
		}

		if dictErr := ensureBaseDicts(ctx, tx); dictErr != nil {
			return dictErr
		}

		if oauthErr := ensureBaseOAuthProviders(ctx, tx); oauthErr != nil {
			return oauthErr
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
		{code: "system:configs", parent: "system", name: "System Parameters", permType: "menu", path: "/system/configs", icon: "SlidersHorizontal", sortOrder: 50},
		{code: "config:read", parent: "system:configs", name: "View Parameters", permType: "button", sortOrder: 1},
		{code: "config:create", parent: "system:configs", name: "Create Parameter", permType: "button", sortOrder: 2},
		{code: "config:update", parent: "system:configs", name: "Update Parameter", permType: "button", sortOrder: 3},
		{code: "config:delete", parent: "system:configs", name: "Delete Parameter", permType: "button", sortOrder: 4},
		{code: "system:dicts", parent: "system", name: "Data Dictionaries", permType: "menu", path: "/system/dicts", icon: "BookText", sortOrder: 60},
		{code: "dict:read", parent: "system:dicts", name: "View Dictionaries", permType: "button", sortOrder: 1},
		{code: "dict:create", parent: "system:dicts", name: "Create Dictionary", permType: "button", sortOrder: 2},
		{code: "dict:update", parent: "system:dicts", name: "Update Dictionary", permType: "button", sortOrder: 3},
		{code: "dict:delete", parent: "system:dicts", name: "Delete Dictionary", permType: "button", sortOrder: 4},
		{code: "system:tasks", parent: "system", name: "Async Tasks", permType: "menu", path: "/system/tasks", icon: "ListChecks", sortOrder: 70},
		{code: "async_task:read_all", parent: "system:tasks", name: "View All Tasks", permType: "button", sortOrder: 1},
		{code: "async_task:manage", parent: "system:tasks", name: "Manage All Tasks", permType: "button", sortOrder: 2},
		{code: "async_task:download_all", parent: "system:tasks", name: "Download Any Artifact", permType: "button", sortOrder: 3},
		{code: "system:files", parent: "system", name: "File Storage", permType: "menu", path: "/system/files", icon: "FolderOpen", sortOrder: 75},
		{code: "file:read_all", parent: "system:files", name: "View All Files", permType: "button", sortOrder: 1},
		{code: "file:download_all", parent: "system:files", name: "Download Any File", permType: "button", sortOrder: 2},
		{code: "file:manage", parent: "system:files", name: "Manage All Files", permType: "button", sortOrder: 3},
		{code: "system:announcements", parent: "system", name: "Announcements", permType: "menu", path: "/system/announcements", icon: "Megaphone", sortOrder: 80},
		{code: "announcement:read", parent: "system:announcements", name: "View Announcements", permType: "button", sortOrder: 1},
		{code: "announcement:create", parent: "system:announcements", name: "Create Announcement", permType: "button", sortOrder: 2},
		{code: "announcement:update", parent: "system:announcements", name: "Update Announcement", permType: "button", sortOrder: 3},
		{code: "announcement:delete", parent: "system:announcements", name: "Delete Announcement", permType: "button", sortOrder: 4},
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

type seedConfig struct {
	key         string
	value       string
	valueType   string
	groupName   string
	description string
	isPublic    bool
}

func ensureBaseConfigs(ctx context.Context, tx pgx.Tx, defaultOAuthEnabled bool) error {
	oauthDefault := "false"
	if defaultOAuthEnabled {
		oauthDefault = "true"
	}
	configs := []seedConfig{
		{key: "site.name", value: "Tianshu", valueType: "string", groupName: "general", description: "Workspace display name", isPublic: true},
		{key: "security.password_min_length", value: "8", valueType: "number", groupName: "security", description: "Minimum password length policy", isPublic: true},
		{key: "security.session_ttl_display", value: "7d", valueType: "string", groupName: "security", description: "Session expiration label shown in console", isPublic: false},
		{key: "feature.registration_enabled", value: "true", valueType: "boolean", groupName: "feature", description: "Feature switch for self-service registration", isPublic: true},
		{key: "feature.oauth_enabled", value: oauthDefault, valueType: "boolean", groupName: "feature", description: "Global switch for third-party OAuth/OIDC sign-in", isPublic: true},
	}

	for _, cfg := range configs {
		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("generate config id for %s: %w", cfg.key, err)
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO sys_configs (id, config_key, config_value, value_type, group_name, description, is_public, is_system)
			VALUES ($1, $2, $3, $4, $5, $6, $7, TRUE)
			ON CONFLICT ((lower(config_key))) DO NOTHING
		`, id, cfg.key, cfg.value, cfg.valueType, cfg.groupName, cfg.description, cfg.isPublic)
		if err != nil {
			return fmt.Errorf("seed config %s: %w", cfg.key, err)
		}
	}
	return nil
}

func ensureBaseOAuthProviders(ctx context.Context, tx pgx.Tx) error {
	defaults := []struct {
		key         string
		typ         string
		displayName string
		issuerURL   string
		scopes      []string
		sortOrder   int32
	}{
		{
			key:         "github",
			typ:         "github",
			displayName: "GitHub",
			scopes:      []string{"read:user", "user:email"},
			sortOrder:   10,
		},
		{
			key:         "google",
			typ:         "oidc",
			displayName: "Google",
			issuerURL:   "https://accounts.google.com",
			scopes:      []string{"openid", "email", "profile"},
			sortOrder:   20,
		},
	}
	for _, p := range defaults {
		_, err := tx.Exec(ctx, `
			INSERT INTO oauth_providers (provider_key, type, display_name, enabled, issuer_url, scopes, sort_order)
			VALUES ($1, $2, $3, FALSE, $4, $5, $6)
			ON CONFLICT (provider_key) DO NOTHING
		`, p.key, p.typ, p.displayName, p.issuerURL, p.scopes, p.sortOrder)
		if err != nil {
			return fmt.Errorf("seed oauth provider %s: %w", p.key, err)
		}
	}
	return nil
}

type seedDictItem struct {
	label     string
	value     string
	color     string
	sortOrder int32
}

type seedDict struct {
	code        string
	name        string
	description string
	items       []seedDictItem
}

func ensureBaseDicts(ctx context.Context, tx pgx.Tx) error {
	dicts := []seedDict{
		{
			code:        "common_status",
			name:        "Common Status",
			description: "Standard enable/disable entity lifecycle state",
			items: []seedDictItem{
				{label: "Enabled", value: "active", color: "emerald", sortOrder: 1},
				{label: "Disabled", value: "disabled", color: "slate", sortOrder: 2},
			},
		},
		{
			code:        "audit_status",
			name:        "Audit Result",
			description: "Outcome classification for audit logs",
			items: []seedDictItem{
				{label: "Success", value: "success", color: "emerald", sortOrder: 1},
				{label: "Failed", value: "failed", color: "rose", sortOrder: 2},
			},
		},
	}

	for _, d := range dicts {
		var typeID uuid.UUID
		err := tx.QueryRow(ctx, `SELECT id FROM dict_types WHERE lower(code) = lower($1)`, d.code).Scan(&typeID)
		if errors.Is(err, pgx.ErrNoRows) {
			typeID, err = uuid.NewV7()
			if err != nil {
				return fmt.Errorf("generate dict type id for %s: %w", d.code, err)
			}
			_, err = tx.Exec(ctx, `
				INSERT INTO dict_types (id, code, name, description, is_system, status)
				VALUES ($1, $2, $3, $4, TRUE, 'active')
			`, typeID, d.code, d.name, d.description)
			if err != nil {
				return fmt.Errorf("seed dict type %s: %w", d.code, err)
			}
		} else if err != nil {
			return fmt.Errorf("query dict type %s: %w", d.code, err)
		}

		for _, item := range d.items {
			itemID, err := uuid.NewV7()
			if err != nil {
				return fmt.Errorf("generate dict item id for %s/%s: %w", d.code, item.value, err)
			}
			_, err = tx.Exec(ctx, `
				INSERT INTO dict_items (id, type_id, label, value, color, sort_order, is_system, status)
				VALUES ($1, $2, $3, $4, $5, $6, TRUE, 'active')
				ON CONFLICT (type_id, value) DO NOTHING
			`, itemID, typeID, item.label, item.value, item.color, item.sortOrder)
			if err != nil {
				return fmt.Errorf("seed dict item %s/%s: %w", d.code, item.value, err)
			}
		}
	}
	return nil
}
