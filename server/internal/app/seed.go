package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/platform/database"
)

const (
	superAdminRoleCode       = "super_admin"
	seedAdvisoryLockID int64 = 0x7469616e736875 // "tianshu" ASCII bytes
)

type seedPerm struct {
	code      string
	parent    string
	name      string
	permType  string
	path      string
	icon      string
	sortOrder int32
}

type seedDefaults struct {
	oauthEnabled bool
	refreshTTL   time.Duration
	maxUpload    int64
	maxAvatar    int64
	exportTTL    time.Duration
	artifactTTL  time.Duration
}

// seedRBAC idempotently initializes the super_admin role, base permissions,
// and default system parameters/dictionaries.
func seedRBAC(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger, defaults seedDefaults) error {
	return database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		// Serialize concurrent replica startups so check-then-insert seed helpers cannot race on unique indexes.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, seedAdvisoryLockID); err != nil {
			return fmt.Errorf("acquire seed advisory lock: %w", err)
		}

		if _, err := ensureSuperAdminRole(ctx, tx); err != nil {
			return err
		}

		if permErr := ensureBasePermissions(ctx, tx); permErr != nil {
			return permErr
		}

		if cfgErr := ensureBaseConfigs(ctx, tx, log, defaults); cfgErr != nil {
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
		{code: "security", name: "Access & Security", permType: "menu", icon: "Shield", sortOrder: 10},
		{code: "system:users", parent: "security", name: "User Management", permType: "menu", path: "/system/users", icon: "Users", sortOrder: 10},
		{code: "user:read", parent: "system:users", name: "View Users", permType: "button", sortOrder: 1},
		{code: "user:create", parent: "system:users", name: "Create User", permType: "button", sortOrder: 2},
		{code: "user:update", parent: "system:users", name: "Update User", permType: "button", sortOrder: 3},
		{code: "user:delete", parent: "system:users", name: "Delete User", permType: "button", sortOrder: 4},
		{code: "user:assign", parent: "system:users", name: "Assign User Roles", permType: "button", sortOrder: 5},
		{code: "system:roles", parent: "security", name: "Role Management", permType: "menu", path: "/system/roles", icon: "Shield", sortOrder: 20},
		{code: "role:read", parent: "system:roles", name: "View Roles", permType: "button", sortOrder: 1},
		{code: "role:create", parent: "system:roles", name: "Create Role", permType: "button", sortOrder: 2},
		{code: "role:update", parent: "system:roles", name: "Update Role", permType: "button", sortOrder: 3},
		{code: "role:delete", parent: "system:roles", name: "Delete Role", permType: "button", sortOrder: 4},
		{code: "role:assign", parent: "system:roles", name: "Assign Role Permissions", permType: "button", sortOrder: 5},
		{code: "system:permissions", parent: "security", name: "Permission Management", permType: "menu", path: "/system/permissions", icon: "KeyRound", sortOrder: 30},
		{code: "permission:read", parent: "system:permissions", name: "View Permissions", permType: "button", sortOrder: 1},
		{code: "permission:create", parent: "system:permissions", name: "Create Permission", permType: "button", sortOrder: 2},
		{code: "permission:update", parent: "system:permissions", name: "Update Permission", permType: "button", sortOrder: 3},
		{code: "permission:delete", parent: "system:permissions", name: "Delete Permission", permType: "button", sortOrder: 4},
		{code: "system:audit-logs", parent: "security", name: "Audit Logs", permType: "menu", path: "/system/audit-logs", icon: "ScrollText", sortOrder: 40},
		{code: "audit_log:read", parent: "system:audit-logs", name: "View Audit Logs", permType: "button", sortOrder: 1},
		{code: "operations", name: "Operations", permType: "menu", icon: "FolderOpen", sortOrder: 20},
		{code: "system:announcements", parent: "operations", name: "Announcements", permType: "menu", path: "/system/announcements", icon: "Megaphone", sortOrder: 10},
		{code: "announcement:read", parent: "system:announcements", name: "View Announcements", permType: "button", sortOrder: 1},
		{code: "announcement:create", parent: "system:announcements", name: "Create Announcement", permType: "button", sortOrder: 2},
		{code: "announcement:update", parent: "system:announcements", name: "Update Announcement", permType: "button", sortOrder: 3},
		{code: "announcement:delete", parent: "system:announcements", name: "Delete Announcement", permType: "button", sortOrder: 4},
		{code: "system:files", parent: "operations", name: "File Storage", permType: "menu", path: "/system/files", icon: "FolderOpen", sortOrder: 20},
		{code: "file:read_all", parent: "system:files", name: "View All Files", permType: "button", sortOrder: 1},
		{code: "file:download_all", parent: "system:files", name: "Download Any File", permType: "button", sortOrder: 2},
		{code: "file:manage", parent: "system:files", name: "Manage All Files", permType: "button", sortOrder: 3},
		{code: "system:tasks", parent: "operations", name: "Async Tasks", permType: "menu", path: "/system/tasks", icon: "ListChecks", sortOrder: 30},
		{code: "async_task:read_all", parent: "system:tasks", name: "View All Tasks", permType: "button", sortOrder: 1},
		{code: "async_task:manage", parent: "system:tasks", name: "Manage All Tasks", permType: "button", sortOrder: 2},
		{code: "async_task:download_all", parent: "system:tasks", name: "Download Any Artifact", permType: "button", sortOrder: 3},
		{code: "config", name: "Configuration", permType: "menu", icon: "SlidersHorizontal", sortOrder: 30},
		{code: "system:configs", parent: "config", name: "System Parameters", permType: "menu", path: "/system/configs", icon: "SlidersHorizontal", sortOrder: 10},
		{code: "config:read", parent: "system:configs", name: "View Parameters", permType: "button", sortOrder: 1},
		{code: "config:create", parent: "system:configs", name: "Create Parameter", permType: "button", sortOrder: 2},
		{code: "config:update", parent: "system:configs", name: "Update Parameter", permType: "button", sortOrder: 3},
		{code: "config:delete", parent: "system:configs", name: "Delete Parameter", permType: "button", sortOrder: 4},
		{code: "system:dicts", parent: "config", name: "Data Dictionaries", permType: "menu", path: "/system/dicts", icon: "BookText", sortOrder: 20},
		{code: "dict:read", parent: "system:dicts", name: "View Dictionaries", permType: "button", sortOrder: 1},
		{code: "dict:create", parent: "system:dicts", name: "Create Dictionary", permType: "button", sortOrder: 2},
		{code: "dict:update", parent: "system:dicts", name: "Update Dictionary", permType: "button", sortOrder: 3},
		{code: "dict:delete", parent: "system:dicts", name: "Delete Dictionary", permType: "button", sortOrder: 4},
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

	return migrateLegacySystemRoot(ctx, tx, perms, idByCode)
}

// migrateLegacySystemRoot moves seeded children still attached to the historical single
// `system` root into the three domain roots (`security`, `operations`, `config`) and
// removes the legacy root once it has no remaining children. Custom reparenting by admins
// is left untouched because only rows whose parent_id still equals legacyID are updated.
func migrateLegacySystemRoot(ctx context.Context, tx pgx.Tx, perms []seedPerm, idByCode map[string]uuid.UUID) error {
	var legacyID uuid.UUID
	err := tx.QueryRow(ctx, `SELECT id FROM permissions WHERE lower(code) = 'system' AND parent_id IS NULL`).Scan(&legacyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("query legacy system permission root: %w", err)
	}

	for _, p := range perms {
		if p.parent != "security" && p.parent != "operations" && p.parent != "config" {
			continue
		}
		childID, okChild := idByCode[p.code]
		newParentID, okParent := idByCode[p.parent]
		if !okChild || !okParent {
			continue
		}
		if _, err := tx.Exec(ctx, `
			UPDATE permissions
			SET parent_id = $1, sort_order = $2, updated_at = NOW()
			WHERE id = $3 AND parent_id = $4
		`, newParentID, p.sortOrder, childID, legacyID); err != nil {
			return fmt.Errorf("reparent permission %s: %w", p.code, err)
		}
	}

	// Ensure roles granted children under the new roots also receive the root menu node
	// so ListUserPermissions continues to render those menu groups.
	for _, rootCode := range []string{"security", "operations", "config"} {
		rootID, ok := idByCode[rootCode]
		if !ok {
			continue
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO role_permissions (role_id, permission_id)
			SELECT DISTINCT rp.role_id, $1::uuid
			FROM role_permissions rp
			INNER JOIN permissions p ON p.id = rp.permission_id
			WHERE p.parent_id = $1::uuid
			ON CONFLICT DO NOTHING
		`, rootID); err != nil {
			return fmt.Errorf("backfill role_permissions for root %s: %w", rootCode, err)
		}
	}

	var remainingChildren int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM permissions WHERE parent_id = $1`, legacyID).Scan(&remainingChildren); err != nil {
		return fmt.Errorf("count legacy system children: %w", err)
	}
	if remainingChildren == 0 {
		if _, err := tx.Exec(ctx, `DELETE FROM role_permissions WHERE permission_id = $1`, legacyID); err != nil {
			return fmt.Errorf("delete legacy system role_permissions: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM permissions WHERE id = $1`, legacyID); err != nil {
			return fmt.Errorf("delete legacy system root: %w", err)
		}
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

// exactTTLHours returns the duration in whole hours only when it fits the sysconfig
// policy range [1, 720] without truncation or clamping. Sub-hour or >720h startup
// configs are left unseeded so runtime fallback preserves the operator's exact value.
func exactTTLHours(d time.Duration) (int, bool) {
	if d < time.Hour || d > 720*time.Hour || d%time.Hour != 0 {
		return 0, false
	}
	return int(d / time.Hour), true
}

func buildBaseConfigs(ctx context.Context, log *slog.Logger, defaults seedDefaults) []seedConfig {
	oauthDefault := "false"
	if defaults.oauthEnabled {
		oauthDefault = "true"
	}
	maxUpload := defaults.maxUpload
	if maxUpload < 1024 {
		maxUpload = 20 << 20
	}
	maxAvatar := defaults.maxAvatar
	if maxAvatar < 1024 || maxAvatar > maxUpload {
		maxAvatar = min(int64(2<<20), maxUpload)
	}

	configs := []seedConfig{
		{key: "site.name", value: "Tianshu", valueType: "string", groupName: "general", description: "Workspace display name", isPublic: true},
		{key: "site.logo_file_id", value: "", valueType: "string", groupName: "general", description: "Managed file ID for the custom site logo", isPublic: false},
		{key: "security.password_min_length", value: "8", valueType: "number", groupName: "security", description: "Minimum password length policy", isPublic: true},
		{key: "security.password_require_uppercase", value: "false", valueType: "boolean", groupName: "security", description: "Require at least one uppercase letter in passwords", isPublic: true},
		{key: "security.password_require_lowercase", value: "false", valueType: "boolean", groupName: "security", description: "Require at least one lowercase letter in passwords", isPublic: true},
		{key: "security.password_require_digit", value: "false", valueType: "boolean", groupName: "security", description: "Require at least one digit in passwords", isPublic: true},
		{key: "security.password_require_symbol", value: "false", valueType: "boolean", groupName: "security", description: "Require at least one symbol character in passwords", isPublic: true},
		{key: "security.login_max_attempts", value: "5", valueType: "number", groupName: "security", description: "Consecutive failed login attempts before lockout", isPublic: false},
		{key: "security.login_lock_base_seconds", value: "30", valueType: "number", groupName: "security", description: "Initial login lockout duration in seconds (exponential backoff)", isPublic: false},
		{key: "security.login_lock_max_seconds", value: "900", valueType: "number", groupName: "security", description: "Maximum login lockout duration in seconds", isPublic: false},
		{key: "security.allowed_email_domains", value: "[]", valueType: "json", groupName: "security", description: "Allowed email domains for registration (empty allows all)", isPublic: false},
		{key: "feature.registration_enabled", value: "true", valueType: "boolean", groupName: "feature", description: "Feature switch for self-service registration", isPublic: true},
		{key: "feature.oauth_enabled", value: oauthDefault, valueType: "boolean", groupName: "feature", description: "Global switch for third-party OAuth/OIDC sign-in", isPublic: true},
		{key: "storage.max_upload_bytes", value: strconv.FormatInt(maxUpload, 10), valueType: "number", groupName: "storage", description: "Maximum allowed upload size in bytes", isPublic: false},
		{key: "storage.max_avatar_bytes", value: strconv.FormatInt(maxAvatar, 10), valueType: "number", groupName: "storage", description: "Maximum allowed avatar image size in bytes", isPublic: false},
		{key: "retention.audit_log_days", value: "90", valueType: "number", groupName: "retention", description: "Audit log retention period in days", isPublic: false},
		{key: "retention.notification_days", value: "90", valueType: "number", groupName: "retention", description: "Personal notification retention period in days", isPublic: false},
	}

	appendTTLConfig := func(key, groupName, description string, d time.Duration) {
		hours, ok := exactTTLHours(d)
		if !ok {
			if log != nil && d > 0 {
				log.WarnContext(ctx, "skipping default sysconfig seed to preserve non-hour or out-of-range startup TTL",
					slog.String("key", key),
					slog.Duration("configured", d),
				)
			}
			return
		}
		configs = append(configs, seedConfig{
			key:         key,
			value:       strconv.Itoa(hours),
			valueType:   "number",
			groupName:   groupName,
			description: description,
			isPublic:    false,
		})
	}

	appendTTLConfig("auth.refresh_token_ttl_hours", "security", "Refresh token session lifetime in hours", defaults.refreshTTL)
	appendTTLConfig("storage.default_export_ttl_hours", "storage", "Default retention lifetime for exported files in hours", defaults.exportTTL)
	appendTTLConfig("task.artifact_ttl_hours", "task", "Retention lifetime for generated task artifacts in hours", defaults.artifactTTL)

	return configs
}

func ensureBaseConfigs(ctx context.Context, tx pgx.Tx, log *slog.Logger, defaults seedDefaults) error {
	configs := buildBaseConfigs(ctx, log, defaults)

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
