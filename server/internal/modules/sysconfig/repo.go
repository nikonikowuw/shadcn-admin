package sysconfig

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/modules/sysconfig/internal/sysconfigdb"
	"tianshu/server/internal/platform/database"
)

// configPolicyLockID serializes paired cross-field policy checks and batch config upserts.
const configPolicyLockID int64 = 0x5449414e53485501

// Repo provides PostgreSQL persistence for system parameters and dictionaries.
type Repo struct {
	pool    *pgxpool.Pool
	queries *sysconfigdb.Queries
}

// NewRepo constructs a sysconfig repository.
func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool, queries: sysconfigdb.New(pool)}
}

// WithConfigLock executes fn inside a PostgreSQL transaction guarded by an advisory lock
// so paired policy constraints and batch upserts remain atomic across replicas.
func (r *Repo) WithConfigLock(ctx context.Context, fn func(s Store) error) error {
	if r.pool == nil {
		return fn(r)
	}
	return database.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", configPolicyLockID); err != nil {
			return database.MapError(err)
		}
		return fn(&Repo{queries: sysconfigdb.New(tx)})
	})
}

// ListConfigs returns system parameters matching optional group and search filters.
func (r *Repo) ListConfigs(ctx context.Context, group, search string) ([]ConfigDTO, error) {
	rows, err := r.queries.ListConfigs(ctx, sysconfigdb.ListConfigsParams{
		GroupName: group,
		Search:    database.EscapeLikePattern(search),
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	out := make([]ConfigDTO, 0, len(rows))
	for i := range rows {
		out = append(out, mapConfig(&rows[i]))
	}
	return out, nil
}

// ListConfigGroups returns all distinct parameter group names in ascending order.
func (r *Repo) ListConfigGroups(ctx context.Context) ([]string, error) {
	groups, err := r.queries.ListConfigGroups(ctx)
	if err != nil {
		return nil, database.MapError(err)
	}
	return groups, nil
}

// ListPublicConfigs returns only parameters marked is_public = true.
func (r *Repo) ListPublicConfigs(ctx context.Context) ([]PublicConfigDTO, error) {
	rows, err := r.queries.ListPublicConfigs(ctx)
	if err != nil {
		return nil, database.MapError(err)
	}
	out := make([]PublicConfigDTO, 0, len(rows))
	for _, row := range rows {
		out = append(out, PublicConfigDTO{
			Key:       row.ConfigKey,
			Value:     row.ConfigValue,
			ValueType: row.ValueType,
		})
	}
	return out, nil
}

// GetConfigByID fetches a parameter by UUID.
func (r *Repo) GetConfigByID(ctx context.Context, id uuid.UUID) (ConfigDTO, error) {
	row, err := r.queries.GetConfigByID(ctx, id)
	if err != nil {
		return ConfigDTO{}, database.MapError(err)
	}
	return mapConfig(&row), nil
}

// GetConfigByKey fetches a parameter by case-insensitive key.
func (r *Repo) GetConfigByKey(ctx context.Context, key string) (ConfigDTO, error) {
	row, err := r.queries.GetConfigByKey(ctx, key)
	if err != nil {
		return ConfigDTO{}, database.MapError(err)
	}
	return mapConfig(&row), nil
}

// CreateConfig inserts a new dynamic parameter.
func (r *Repo) CreateConfig(ctx context.Context, arg *sysconfigdb.CreateConfigParams) (ConfigDTO, error) {
	row, err := r.queries.CreateConfig(ctx, *arg)
	if err != nil {
		return ConfigDTO{}, database.MapError(err)
	}
	return mapConfig(&row), nil
}

// UpdateConfig updates an existing parameter.
func (r *Repo) UpdateConfig(ctx context.Context, arg *sysconfigdb.UpdateConfigParams) (ConfigDTO, error) {
	row, err := r.queries.UpdateConfig(ctx, *arg)
	if err != nil {
		return ConfigDTO{}, database.MapError(err)
	}
	return mapConfig(&row), nil
}

// DeleteConfig deletes a parameter by UUID and reports affected rows.
func (r *Repo) DeleteConfig(ctx context.Context, id uuid.UUID) (int64, error) {
	n, err := r.queries.DeleteConfig(ctx, id)
	if err != nil {
		return 0, database.MapError(err)
	}
	return n, nil
}

// ListDictTypes returns dictionary types with item counts.
func (r *Repo) ListDictTypes(ctx context.Context, search, status string) ([]DictTypeDTO, error) {
	rows, err := r.queries.ListDictTypes(ctx, sysconfigdb.ListDictTypesParams{
		Search: database.EscapeLikePattern(search),
		Status: status,
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	out := make([]DictTypeDTO, 0, len(rows))
	for i := range rows {
		row := &rows[i]
		out = append(out, DictTypeDTO{
			ID:          row.ID,
			Code:        row.Code,
			Name:        row.Name,
			Description: row.Description,
			IsSystem:    row.IsSystem,
			Status:      row.Status,
			ItemCount:   row.ItemCount,
			CreatedAt:   row.CreatedAt,
			UpdatedAt:   row.UpdatedAt,
		})
	}
	return out, nil
}

// GetDictTypeByID fetches a dictionary type by UUID.
func (r *Repo) GetDictTypeByID(ctx context.Context, id uuid.UUID) (DictTypeDTO, error) {
	row, err := r.queries.GetDictTypeByID(ctx, id)
	if err != nil {
		return DictTypeDTO{}, database.MapError(err)
	}
	return mapDictType(&row), nil
}

// GetDictTypeByCode fetches a dictionary type by case-insensitive code.
func (r *Repo) GetDictTypeByCode(ctx context.Context, code string) (DictTypeDTO, error) {
	row, err := r.queries.GetDictTypeByCode(ctx, code)
	if err != nil {
		return DictTypeDTO{}, database.MapError(err)
	}
	return mapDictType(&row), nil
}

// CreateDictType inserts a new dictionary type.
func (r *Repo) CreateDictType(ctx context.Context, arg *sysconfigdb.CreateDictTypeParams) (DictTypeDTO, error) {
	row, err := r.queries.CreateDictType(ctx, *arg)
	if err != nil {
		return DictTypeDTO{}, database.MapError(err)
	}
	return mapDictType(&row), nil
}

// UpdateDictType updates an existing dictionary type and returns its current item count.
func (r *Repo) UpdateDictType(ctx context.Context, arg *sysconfigdb.UpdateDictTypeParams) (DictTypeDTO, error) {
	row, err := r.queries.UpdateDictType(ctx, *arg)
	if err != nil {
		return DictTypeDTO{}, database.MapError(err)
	}
	return DictTypeDTO{
		ID:          row.ID,
		Code:        row.Code,
		Name:        row.Name,
		Description: row.Description,
		IsSystem:    row.IsSystem,
		Status:      row.Status,
		ItemCount:   row.ItemCount,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}, nil
}

// DeleteDictType deletes a dictionary type (cascades to its items).
func (r *Repo) DeleteDictType(ctx context.Context, id uuid.UUID) (int64, error) {
	n, err := r.queries.DeleteDictType(ctx, id)
	if err != nil {
		return 0, database.MapError(err)
	}
	return n, nil
}

// ListDictItemsByType returns all items under a dictionary type.
func (r *Repo) ListDictItemsByType(ctx context.Context, typeID uuid.UUID) ([]DictItemDTO, error) {
	rows, err := r.queries.ListDictItemsByType(ctx, typeID)
	if err != nil {
		return nil, database.MapError(err)
	}
	out := make([]DictItemDTO, 0, len(rows))
	for i := range rows {
		out = append(out, mapDictItem(&rows[i]))
	}
	return out, nil
}

// ListActiveDictItemsByTypeCode returns active items of an active dictionary type.
func (r *Repo) ListActiveDictItemsByTypeCode(ctx context.Context, code string) ([]DictItemDTO, error) {
	rows, err := r.queries.ListActiveDictItemsByTypeCode(ctx, code)
	if err != nil {
		return nil, database.MapError(err)
	}
	out := make([]DictItemDTO, 0, len(rows))
	for i := range rows {
		out = append(out, mapDictItem(&rows[i]))
	}
	return out, nil
}

// GetDictItemByID fetches a dictionary item by UUID.
func (r *Repo) GetDictItemByID(ctx context.Context, id uuid.UUID) (DictItemDTO, error) {
	row, err := r.queries.GetDictItemByID(ctx, id)
	if err != nil {
		return DictItemDTO{}, database.MapError(err)
	}
	return mapDictItem(&row), nil
}

// CreateDictItem inserts a dictionary item.
func (r *Repo) CreateDictItem(ctx context.Context, arg *sysconfigdb.CreateDictItemParams) (DictItemDTO, error) {
	row, err := r.queries.CreateDictItem(ctx, *arg)
	if err != nil {
		return DictItemDTO{}, database.MapError(err)
	}
	return mapDictItem(&row), nil
}

// UpdateDictItem updates a dictionary item.
func (r *Repo) UpdateDictItem(ctx context.Context, arg *sysconfigdb.UpdateDictItemParams) (DictItemDTO, error) {
	row, err := r.queries.UpdateDictItem(ctx, *arg)
	if err != nil {
		return DictItemDTO{}, database.MapError(err)
	}
	return mapDictItem(&row), nil
}

// DeleteDictItem deletes a dictionary item by UUID.
func (r *Repo) DeleteDictItem(ctx context.Context, id uuid.UUID) (int64, error) {
	n, err := r.queries.DeleteDictItem(ctx, id)
	if err != nil {
		return 0, database.MapError(err)
	}
	return n, nil
}

func mapConfig(row *sysconfigdb.SysConfig) ConfigDTO {
	return ConfigDTO{
		ID:          row.ID,
		Key:         row.ConfigKey,
		Value:       row.ConfigValue,
		ValueType:   row.ValueType,
		GroupName:   row.GroupName,
		Description: row.Description,
		IsPublic:    row.IsPublic,
		IsSystem:    row.IsSystem,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}
}

func mapDictType(row *sysconfigdb.DictType) DictTypeDTO {
	return DictTypeDTO{
		ID:          row.ID,
		Code:        row.Code,
		Name:        row.Name,
		Description: row.Description,
		IsSystem:    row.IsSystem,
		Status:      row.Status,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}
}

func mapDictItem(row *sysconfigdb.DictItem) DictItemDTO {
	return DictItemDTO{
		ID:        row.ID,
		TypeID:    row.TypeID,
		Label:     row.Label,
		Value:     row.Value,
		Color:     row.Color,
		SortOrder: row.SortOrder,
		IsSystem:  row.IsSystem,
		Status:    row.Status,
		Remark:    row.Remark,
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
}
