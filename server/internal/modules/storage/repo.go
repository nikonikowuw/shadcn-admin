package storage

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/modules/storage/internal/storagedb"
	"tianshu/server/internal/platform/database"
)

// resolveFileListOrder maps API sort_by/sort_order values onto static SQL
// fragments matching idx_stored_files_active_created_id (created_at DESC, id DESC)
// in both forward and backward index scan directions.
func resolveFileListOrder(sortBy, sortOrder string) string {
	switch strings.ToLower(strings.TrimSpace(sortBy)) {
	case "", "created_at":
		if strings.EqualFold(strings.TrimSpace(sortOrder), "asc") {
			return "created_at ASC, id ASC"
		}
		return "created_at DESC, id DESC"
	default:
		return "created_at DESC, id DESC"
	}
}

// ListFilter describes normalized filters passed to Repo.List.
type ListFilter struct {
	OwnerID   *uuid.UUID
	Category  string
	Search    string
	Page      int
	PageSize  int
	SortBy    string
	SortOrder string
}

// Repo provides PostgreSQL persistence for stored file metadata.
type Repo struct {
	pool    *pgxpool.Pool
	queries *storagedb.Queries
}

// NewRepo constructs a storage metadata repository backed by pool.
func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{
		pool:    pool,
		queries: storagedb.New(pool),
	}
}

// Create inserts a new stored_files metadata row.
func (r *Repo) Create(ctx context.Context, arg *storagedb.CreateStoredFileParams) (storagedb.StoredFile, error) {
	row, err := r.queries.CreateStoredFile(ctx, *arg)
	if err != nil {
		return storagedb.StoredFile{}, database.MapError(err)
	}
	return row, nil
}

// GetByID fetches an active (non-soft-deleted) stored_files record by ID.
func (r *Repo) GetByID(ctx context.Context, id uuid.UUID) (storagedb.StoredFile, error) {
	row, err := r.queries.GetStoredFileByID(ctx, id)
	if err != nil {
		return storagedb.StoredFile{}, database.MapError(err)
	}
	return row, nil
}

// SoftDelete marks a stored_files row deleted so background GC can remove the physical object safely.
func (r *Repo) SoftDelete(ctx context.Context, id uuid.UUID) (int64, error) {
	n, err := r.queries.SoftDeleteStoredFile(ctx, id)
	if err != nil {
		return 0, database.MapError(err)
	}
	return n, nil
}

// BatchSoftDelete atomically soft-deletes non-avatar files owned by actorID (or any when canManage is true).
func (r *Repo) BatchSoftDelete(ctx context.Context, ids []uuid.UUID, actorID uuid.UUID, canManage bool) (int64, error) {
	n, err := r.queries.BatchSoftDeleteStoredFiles(ctx, storagedb.BatchSoftDeleteStoredFilesParams{
		Ids:       ids,
		CanManage: canManage,
		ActorID:   actorID,
	})
	if err != nil {
		return 0, database.MapError(err)
	}
	return n, nil
}

// ListForGC fetches soft-deleted or expired file candidates for the active storage driver.
func (r *Repo) ListForGC(ctx context.Context, driver string, deletedBefore, expiredBefore time.Time, limit int32) ([]storagedb.ListStoredFilesForGCRow, error) {
	rows, err := r.queries.ListStoredFilesForGC(ctx, storagedb.ListStoredFilesForGCParams{
		DeletedAt:     &deletedBefore,
		ExpiresAt:     &expiredBefore,
		StorageDriver: driver,
		Limit:         limit,
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return rows, nil
}

// HardDelete removes a stored_files row after its physical object has been deleted.
func (r *Repo) HardDelete(ctx context.Context, id uuid.UUID) (int64, error) {
	n, err := r.queries.HardDeleteStoredFile(ctx, id)
	if err != nil {
		return 0, database.MapError(err)
	}
	return n, nil
}

// List queries active stored_files records using parameterized filters and a static sort allowlist.
func (r *Repo) List(ctx context.Context, filter *ListFilter) ([]storagedb.StoredFile, int64, error) {
	wb := database.NewWhereBuilder()
	wb.And("deleted_at IS NULL", "", nil)
	if filter.OwnerID != nil {
		wb.And("uploaded_by = @owner_id", "owner_id", *filter.OwnerID)
	}
	if filter.Category != "" {
		wb.And("category = @category", "category", filter.Category)
	}
	if trimmed := strings.TrimSpace(filter.Search); trimmed != "" {
		escaped := "%" + database.EscapeLikePattern(trimmed) + "%"
		wb.And("original_name ILIKE @search ESCAPE '\\'", "search", escaped)
	}

	whereSQL := wb.SQL()
	args := wb.Args()

	var total int64
	countSQL := fmt.Sprintf("SELECT COUNT(*) FROM stored_files %s", whereSQL)
	if err := r.pool.QueryRow(ctx, countSQL, args).Scan(&total); err != nil {
		return nil, 0, database.MapError(err)
	}

	_, pageSize, offset := database.NormalizePagination(filter.Page, filter.PageSize)
	orderBy := resolveFileListOrder(filter.SortBy, filter.SortOrder)
	args["limit"] = pageSize
	args["offset"] = offset

	listSQL := fmt.Sprintf(`
		SELECT
			id,
			storage_driver,
			storage_key,
			category,
			original_name,
			ext,
			mime_type,
			size_bytes,
			sha256,
			visibility,
			biz_type,
			biz_id,
			uploaded_by,
			expires_at,
			deleted_at,
			created_at,
			updated_at
		FROM stored_files
		%s
		ORDER BY %s
		LIMIT @limit OFFSET @offset
	`, whereSQL, orderBy)

	rows, err := r.pool.Query(ctx, listSQL, args)
	if err != nil {
		return nil, 0, database.MapError(err)
	}
	defer rows.Close()

	items := make([]storagedb.StoredFile, 0)
	for rows.Next() {
		var item storagedb.StoredFile
		if err := rows.Scan(
			&item.ID,
			&item.StorageDriver,
			&item.StorageKey,
			&item.Category,
			&item.OriginalName,
			&item.Ext,
			&item.MimeType,
			&item.SizeBytes,
			&item.Sha256,
			&item.Visibility,
			&item.BizType,
			&item.BizID,
			&item.UploadedBy,
			&item.ExpiresAt,
			&item.DeletedAt,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, 0, database.MapError(err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, database.MapError(err)
	}

	return items, total, nil
}
