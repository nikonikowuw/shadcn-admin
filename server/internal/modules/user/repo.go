package user

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/modules/user/internal/userdb"
	"tianshu/server/internal/platform/database"
)

// Repo provides PostgreSQL persistence for users.
type Repo struct {
	pool    *pgxpool.Pool
	queries *userdb.Queries
}

// NewRepo constructs a user repository.
func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{
		pool:    pool,
		queries: userdb.New(pool),
	}
}

// Create inserts a new user.
func (r *Repo) Create(ctx context.Context, arg *userdb.CreateUserParams) (userdb.CreateUserRow, error) {
	u, err := r.queries.CreateUser(ctx, *arg)
	if err != nil {
		return userdb.CreateUserRow{}, database.MapError(err)
	}
	return u, nil
}

// GetByID fetches a user by primary key.
func (r *Repo) GetByID(ctx context.Context, id uuid.UUID) (userdb.GetUserByIDRow, error) {
	u, err := r.queries.GetUserByID(ctx, id)
	if err != nil {
		return userdb.GetUserByIDRow{}, database.MapError(err)
	}
	return u, nil
}

// resolveUserListOrder maps API sort/order values onto static SQL fragments.
// Only allowlisted column identifiers ever reach the query string.
func resolveUserListOrder(sort, order string) (column, direction string) {
	column = "created_at"
	switch strings.ToLower(strings.TrimSpace(sort)) {
	case "email":
		column = "email"
	case "display_name":
		column = "display_name"
	case "status":
		column = "status"
	case "updated_at":
		column = "updated_at"
	case "created_at":
		column = "created_at"
	}
	direction = "DESC"
	if strings.EqualFold(strings.TrimSpace(order), "asc") {
		direction = "ASC"
	}
	return column, direction
}

// List returns paginated users matching optional search and status filters.
func (r *Repo) List(ctx context.Context, search, status, sort, order string, page, limit int) ([]DTO, int64, error) {
	wb := database.NewWhereBuilder()
	if search != "" {
		wb.And(`(email ILIKE @search ESCAPE '\' OR display_name ILIKE @search ESCAPE '\')`, "search", "%"+database.EscapeLikePattern(search)+"%")
	}
	if status != "" {
		wb.And("status = @status", "status", status)
	}

	whereSQL := wb.SQL()
	args := wb.Args()
	countSQL := fmt.Sprintf("SELECT COUNT(*) FROM users %s", whereSQL)

	var total int64
	if err := r.pool.QueryRow(ctx, countSQL, args).Scan(&total); err != nil {
		return nil, 0, database.MapError(err)
	}

	sortColumn, direction := resolveUserListOrder(sort, order)
	args["limit"] = limit
	args["offset"] = (page - 1) * limit
	listSQL := fmt.Sprintf(`
		SELECT
			u.id,
			u.email,
			u.display_name,
			COALESCE((
				SELECT r.code
				FROM user_roles ur
				INNER JOIN roles r ON r.id = ur.role_id
				WHERE ur.user_id = u.id
				  AND r.status = 'active'
				ORDER BY CASE lower(r.code)
				  WHEN 'super_admin' THEN 0
				  WHEN 'admin' THEN 1
				  ELSE 2
				END, r.code ASC
				LIMIT 1
			), 'user')::text AS role,
			ARRAY(
				SELECT r.code
				FROM user_roles ur
				INNER JOIN roles r ON r.id = ur.role_id
				WHERE ur.user_id = u.id
				  AND r.status = 'active'
				ORDER BY CASE lower(r.code)
				  WHEN 'super_admin' THEN 0
				  WHEN 'admin' THEN 1
				  ELSE 2
				END, r.code ASC
			)::text[] AS role_codes,
			u.status,
			u.created_at,
			u.updated_at
		FROM users u
		%s
		ORDER BY u.%s %s, u.id %s
		LIMIT @limit OFFSET @offset
	`, whereSQL, sortColumn, direction, direction)

	rows, err := r.pool.Query(ctx, listSQL, args)
	if err != nil {
		return nil, 0, database.MapError(err)
	}
	defer rows.Close()

	items := make([]DTO, 0)
	for rows.Next() {
		var u DTO
		if err := rows.Scan(&u.ID, &u.Email, &u.DisplayName, &u.Role, &u.RoleCodes, &u.Status, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, 0, database.MapError(err)
		}
		if u.RoleCodes == nil {
			u.RoleCodes = []string{}
		}
		items = append(items, u)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, database.MapError(err)
	}

	return items, total, nil
}

// Update updates a user's profile and status.
func (r *Repo) Update(ctx context.Context, arg userdb.UpdateUserParams) (userdb.UpdateUserRow, error) {
	u, err := r.queries.UpdateUser(ctx, arg)
	if err != nil {
		return userdb.UpdateUserRow{}, database.MapError(err)
	}
	return u, nil
}

// UpdatePassword updates a user's password hash and returns the affected row count.
func (r *Repo) UpdatePassword(ctx context.Context, id uuid.UUID, passwordHash string) (int64, error) {
	n, err := r.queries.UpdateUserPassword(ctx, userdb.UpdateUserPasswordParams{
		ID:           id,
		PasswordHash: &passwordHash,
	})
	if err != nil {
		return 0, database.MapError(err)
	}
	return n, nil
}

// DeleteReturningAvatar removes a user by ID and returns their previous avatar_file_id
// so callers can soft-delete the orphaned avatar file safely.
func (r *Repo) DeleteReturningAvatar(ctx context.Context, id uuid.UUID) (*uuid.UUID, bool, error) {
	avatarID, err := r.queries.DeleteUserReturningAvatar(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, false, nil
		}
		return nil, false, database.MapError(err)
	}
	return avatarID, true, nil
}

// ListRoleIDs returns all role IDs assigned to a user.
func (r *Repo) ListRoleIDs(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := r.queries.ListUserRoleIDs(ctx, userID)
	if err != nil {
		return nil, database.MapError(err)
	}
	return ids, nil
}

// SetRoles atomically replaces all roles assigned to a user.
func (r *Repo) SetRoles(ctx context.Context, userID uuid.UUID, roleIDs []uuid.UUID) error {
	// 在同一事务内先清空旧角色再写入新角色，避免并发或部分失败导致用户权限处于中间态。
	return database.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.queries.WithTx(tx)
		if err := q.DeleteUserRoles(ctx, userID); err != nil {
			return database.MapError(err)
		}
		if len(roleIDs) > 0 {
			if err := q.AddUserRoles(ctx, userdb.AddUserRolesParams{
				UserID:  userID,
				RoleIds: roleIDs,
			}); err != nil {
				return database.MapError(err)
			}
		}
		return nil
	})
}
