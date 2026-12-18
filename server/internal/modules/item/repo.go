package item

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/modules/item/internal/itemdb"
	"tianshu/server/internal/platform/database"
)

// Static allowlist mapping client sort keys to safe SQL column names.
var sortColumns = map[string]string{
	"created_at": "created_at",
	"updated_at": "updated_at",
	"title":      "title",
	"status":     "status",
}

// ListFilter carries normalized repository filter options for dynamic item queries.
type ListFilter struct {
	OwnerID  *uuid.UUID
	Status   string
	Keyword  string
	SortBy   string
	SortDir  string
	Page     int
	PageSize int
}

// Repo manages PostgreSQL persistence for items via sqlc (static) and pgx.NamedArgs (dynamic).
type Repo struct {
	pool    *pgxpool.Pool
	queries *itemdb.Queries
}

// NewRepo creates an item repository backed by pool.
func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{
		pool:    pool,
		queries: itemdb.New(pool),
	}
}

// Create inserts a new item row using sqlc.
func (r *Repo) Create(ctx context.Context, params *itemdb.CreateItemParams) (itemdb.Item, error) {
	row, err := r.queries.CreateItem(ctx, *params)
	if err != nil {
		return itemdb.Item{}, database.MapError(err)
	}
	return row, nil
}

// GetByID fetches a single item by primary key using sqlc.
func (r *Repo) GetByID(ctx context.Context, id uuid.UUID) (itemdb.Item, error) {
	row, err := r.queries.GetItemByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return itemdb.Item{}, errNotFound()
		}
		return itemdb.Item{}, database.MapError(err)
	}
	return row, nil
}

// Update updates mutable fields of an item row using sqlc.
func (r *Repo) Update(ctx context.Context, params *itemdb.UpdateItemParams) (itemdb.Item, error) {
	row, err := r.queries.UpdateItem(ctx, *params)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return itemdb.Item{}, errNotFound()
		}
		return itemdb.Item{}, database.MapError(err)
	}
	return row, nil
}

// Delete removes an item row by primary key using sqlc.
func (r *Repo) Delete(ctx context.Context, id uuid.UUID) error {
	affected, err := r.queries.DeleteItem(ctx, id)
	if err != nil {
		return database.MapError(err)
	}
	if affected == 0 {
		return errNotFound()
	}
	return nil
}

// List executes a dynamic filtered, allowlist-sorted, bounded-pagination query via pgx.NamedArgs.
func (r *Repo) List(ctx context.Context, filter *ListFilter) ([]itemdb.Item, int64, error) {
	_, limit, offset := database.NormalizePagination(filter.Page, filter.PageSize)

	wb := database.NewWhereBuilder()
	if filter.OwnerID != nil {
		wb.And("owner_id = @owner_id", "owner_id", *filter.OwnerID)
	}
	if status := strings.TrimSpace(filter.Status); status != "" {
		wb.And("status = @status", "status", status)
	}
	if kw := strings.TrimSpace(filter.Keyword); kw != "" {
		// Escape LIKE metacharacters and declare the escape character so keyword search matches literally.
		wb.And(`title ILIKE @keyword ESCAPE '\'`, "keyword", "%"+escapeLikePattern(kw)+"%")
	}

	whereSQL := wb.SQL()
	countArgs := wb.Args()

	countSQL := fmt.Sprintf("SELECT COUNT(*) FROM items %s", whereSQL)
	var total int64
	if err := r.pool.QueryRow(ctx, countSQL, countArgs).Scan(&total); err != nil {
		return nil, 0, database.MapError(err)
	}
	if total == 0 {
		return []itemdb.Item{}, 0, nil
	}

	orderBy := database.ResolveOrderBy(filter.SortBy, filter.SortDir, sortColumns, "created_at DESC, id DESC")

	listArgs := make(pgx.NamedArgs, len(countArgs)+2)
	for k, v := range countArgs {
		listArgs[k] = v
	}
	listArgs["limit"] = limit
	listArgs["offset"] = offset

	// Order clause is strictly mapped from static sortColumns allowlist above.
	//nolint:gosec // Column and direction are validated via static allowlist.
	listSQL := fmt.Sprintf(
		"SELECT id, owner_id, title, description, status, created_at, updated_at FROM items %s ORDER BY %s LIMIT @limit OFFSET @offset",
		whereSQL,
		orderBy,
	)

	rows, err := r.pool.Query(ctx, listSQL, listArgs)
	if err != nil {
		return nil, 0, database.MapError(err)
	}
	defer rows.Close()

	items, err := pgx.CollectRows(rows, pgx.RowToStructByName[itemdb.Item])
	if err != nil {
		return nil, 0, database.MapError(err)
	}

	return items, total, nil
}

// BatchDelete deletes multiple items owned by the given owner.
func (r *Repo) BatchDelete(ctx context.Context, ids []uuid.UUID, ownerID uuid.UUID) (int64, error) {
	affected, err := r.queries.BatchDeleteItems(ctx, itemdb.BatchDeleteItemsParams{
		Column1: ids,
		OwnerID: ownerID,
	})
	if err != nil {
		return 0, database.MapError(err)
	}
	return affected, nil
}

// BatchUpdateStatus updates the status of multiple items owned by the given owner.
func (r *Repo) BatchUpdateStatus(ctx context.Context, ids []uuid.UUID, ownerID uuid.UUID, status string) (int64, error) {
	affected, err := r.queries.BatchUpdateItemsStatus(ctx, itemdb.BatchUpdateItemsStatusParams{
		Column1: ids,
		OwnerID: ownerID,
		Status:  status,
	})
	if err != nil {
		return 0, database.MapError(err)
	}
	return affected, nil
}

// BatchDeleteByIDs deletes items across all owners; callers must enforce admin authorization.
func (r *Repo) BatchDeleteByIDs(ctx context.Context, ids []uuid.UUID) (int64, error) {
	affected, err := r.queries.BatchDeleteItemsByIDs(ctx, ids)
	if err != nil {
		return 0, database.MapError(err)
	}
	return affected, nil
}

// BatchUpdateStatusByIDs updates status across all owners; callers must enforce admin authorization.
func (r *Repo) BatchUpdateStatusByIDs(ctx context.Context, ids []uuid.UUID, status string) (int64, error) {
	affected, err := r.queries.BatchUpdateItemsStatusByIDs(ctx, itemdb.BatchUpdateItemsStatusByIDsParams{
		Column1: ids,
		Status:  status,
	})
	if err != nil {
		return 0, database.MapError(err)
	}
	return affected, nil
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// escapeLikePattern escapes LIKE/ILIKE metacharacters so user keywords are matched literally under ESCAPE '\'.
func escapeLikePattern(keyword string) string {
	return likeEscaper.Replace(keyword)
}
