package notification

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/modules/notification/internal/notificationdb"
	"tianshu/server/internal/platform/database"
)

// Filter defines dynamic filter options for listing a user's notifications.
type Filter struct {
	UserID   uuid.UUID
	Category string
	Read     string // "all", "read", "unread"
	Page     int
	Limit    int
}

// AnnouncementFilter defines dynamic filter options for admin announcement listing.
type AnnouncementFilter struct {
	Status   string
	Severity string
	Search   string
	Page     int
	Limit    int
}

// Repo persists personal notifications, announcements, and lazy read receipts in PostgreSQL.
type Repo struct {
	pool    *pgxpool.Pool
	queries *notificationdb.Queries
}

// NewRepo constructs a notification repository backed by pool.
func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{
		pool:    pool,
		queries: notificationdb.New(pool),
	}
}

// Pool exposes the underlying pgx pool for transactional operations.
func (r *Repo) Pool() *pgxpool.Pool {
	return r.pool
}

// InsertNotification persists a new point-to-point user notification.
func (r *Repo) InsertNotification(ctx context.Context, arg *notificationdb.InsertNotificationParams) (notificationdb.Notification, error) {
	row, err := r.queries.InsertNotification(ctx, *arg)
	if err != nil {
		return notificationdb.Notification{}, database.MapError(err)
	}
	return row, nil
}

// ListNotifications returns paginated personal notifications strictly scoped to f.UserID.
func (r *Repo) ListNotifications(ctx context.Context, f Filter) ([]notificationdb.Notification, int64, error) {
	f.Page, f.Limit = normalizeListPagination(f.Page, f.Limit)
	wb := database.NewWhereBuilder()
	wb.And("user_id = @user_id", "user_id", f.UserID)
	if f.Category != "" {
		wb.And("category = @category", "category", f.Category)
	}
	switch f.Read {
	case "unread":
		wb.And("read_at IS NULL", "", nil)
	case "read":
		wb.And("read_at IS NOT NULL", "", nil)
	}

	whereSQL := wb.SQL()
	args := wb.Args()

	var total int64
	countSQL := fmt.Sprintf("SELECT COUNT(*) FROM notifications %s", whereSQL)
	if err := r.pool.QueryRow(ctx, countSQL, args).Scan(&total); err != nil {
		return nil, 0, database.MapError(err)
	}
	if total == 0 {
		return []notificationdb.Notification{}, 0, nil
	}

	offset := (f.Page - 1) * f.Limit
	args["limit"] = f.Limit
	args["offset"] = offset
	querySQL := fmt.Sprintf(`
		SELECT id, user_id, category, severity, title_key, body_key, params, action_url, read_at, created_at
		FROM notifications
		%s
		ORDER BY created_at DESC, id DESC
		LIMIT @limit OFFSET @offset
	`, whereSQL)

	rows, err := r.pool.Query(ctx, querySQL, args)
	if err != nil {
		return nil, 0, database.MapError(err)
	}
	defer rows.Close()

	items := make([]notificationdb.Notification, 0, f.Limit)
	for rows.Next() {
		var item notificationdb.Notification
		if err := rows.Scan(
			&item.ID,
			&item.UserID,
			&item.Category,
			&item.Severity,
			&item.TitleKey,
			&item.BodyKey,
			&item.Params,
			&item.ActionUrl,
			&item.ReadAt,
			&item.CreatedAt,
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

// MarkNotificationRead marks a single user notification read and reports whether the row exists for userID.
func (r *Repo) MarkNotificationRead(ctx context.Context, id, userID uuid.UUID) (bool, error) {
	affected, err := r.queries.MarkNotificationRead(ctx, notificationdb.MarkNotificationReadParams{
		ID:     id,
		UserID: userID,
	})
	if err != nil {
		return false, database.MapError(err)
	}
	if affected > 0 {
		return true, nil
	}
	exists, err := r.queries.ExistsNotificationForUser(ctx, notificationdb.ExistsNotificationForUserParams{
		ID:     id,
		UserID: userID,
	})
	if err != nil {
		return false, database.MapError(err)
	}
	return exists, nil
}

// MarkAllRead atomically marks all unread personal notifications and active announcements read for userID.
func (r *Repo) MarkAllRead(ctx context.Context, userID uuid.UUID) error {
	return database.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.queries.WithTx(tx)
		if err := q.MarkAllNotificationsRead(ctx, userID); err != nil {
			return database.MapError(err)
		}
		if err := q.MarkAllActiveAnnouncementsRead(ctx, userID); err != nil {
			return database.MapError(err)
		}
		return nil
	})
}

// DeleteNotificationForUser deletes a personal notification owned by userID.
func (r *Repo) DeleteNotificationForUser(ctx context.Context, id, userID uuid.UUID) (bool, error) {
	affected, err := r.queries.DeleteNotificationForUser(ctx, notificationdb.DeleteNotificationForUserParams{
		ID:     id,
		UserID: userID,
	})
	if err != nil {
		return false, database.MapError(err)
	}
	return affected > 0, nil
}

// UnreadCounts returns unread personal notifications and unread active announcements for userID.
func (r *Repo) UnreadCounts(ctx context.Context, userID uuid.UUID) (UnreadCountResponse, error) {
	notifCount, err := r.queries.CountUnreadNotifications(ctx, userID)
	if err != nil {
		return UnreadCountResponse{}, database.MapError(err)
	}
	annCount, err := r.queries.CountUnreadActiveAnnouncementsForUser(ctx, userID)
	if err != nil {
		return UnreadCountResponse{}, database.MapError(err)
	}
	return UnreadCountResponse{
		Total:         notifCount + annCount,
		Notifications: notifCount,
		Announcements: annCount,
	}, nil
}

// DeleteExpiredNotifications deletes personal notifications created before cutoff
// in bounded batches so retention never runs as one long transaction.
func (r *Repo) DeleteExpiredNotifications(ctx context.Context, cutoff time.Time) (int64, error) {
	affected, err := database.DeleteInBatches(ctx, database.DefaultDeleteBatchSize, func(ctx context.Context, size int32) (int64, error) {
		return r.queries.DeleteExpiredNotifications(ctx, notificationdb.DeleteExpiredNotificationsParams{Cutoff: cutoff, BatchSize: size})
	})
	if err != nil {
		return affected, database.MapError(err)
	}
	return affected, nil
}

// InsertAnnouncement persists a new announcement.
func (r *Repo) InsertAnnouncement(ctx context.Context, arg *notificationdb.InsertAnnouncementParams) (notificationdb.Announcement, error) {
	row, err := r.queries.InsertAnnouncement(ctx, *arg)
	if err != nil {
		return notificationdb.Announcement{}, database.MapError(err)
	}
	return row, nil
}

// GetAnnouncementByID retrieves an announcement by ID.
func (r *Repo) GetAnnouncementByID(ctx context.Context, id uuid.UUID) (notificationdb.Announcement, error) {
	row, err := r.queries.GetAnnouncementByID(ctx, id)
	if err != nil {
		return notificationdb.Announcement{}, database.MapError(err)
	}
	return row, nil
}

// UpdateAnnouncement updates an announcement by ID.
func (r *Repo) UpdateAnnouncement(ctx context.Context, arg *notificationdb.UpdateAnnouncementParams) (notificationdb.Announcement, error) {
	row, err := r.queries.UpdateAnnouncement(ctx, *arg)
	if err != nil {
		return notificationdb.Announcement{}, database.MapError(err)
	}
	return row, nil
}

// DeleteAnnouncement deletes an announcement by ID.
func (r *Repo) DeleteAnnouncement(ctx context.Context, id uuid.UUID) (bool, error) {
	affected, err := r.queries.DeleteAnnouncement(ctx, id)
	if err != nil {
		return false, database.MapError(err)
	}
	return affected > 0, nil
}

// BatchUpdateAnnouncementStatus updates status for multiple announcements in a single query.
func (r *Repo) BatchUpdateAnnouncementStatus(ctx context.Context, ids []uuid.UUID, status string, actorID uuid.UUID) (int64, error) {
	affected, err := r.queries.BatchUpdateAnnouncementStatus(ctx, notificationdb.BatchUpdateAnnouncementStatusParams{
		Column1:   ids,
		Status:    status,
		UpdatedBy: &actorID,
	})
	if err != nil {
		return 0, database.MapError(err)
	}
	return affected, nil
}

// BatchDeleteAnnouncements removes multiple announcements in a single query.
func (r *Repo) BatchDeleteAnnouncements(ctx context.Context, ids []uuid.UUID) (int64, error) {
	affected, err := r.queries.BatchDeleteAnnouncements(ctx, ids)
	if err != nil {
		return 0, database.MapError(err)
	}
	return affected, nil
}

// ListActiveAnnouncementsForUser returns currently active announcements with read status for userID.
func (r *Repo) ListActiveAnnouncementsForUser(ctx context.Context, userID uuid.UUID) ([]notificationdb.ListActiveAnnouncementsForUserRow, error) {
	rows, err := r.queries.ListActiveAnnouncementsForUser(ctx, userID)
	if err != nil {
		return nil, database.MapError(err)
	}
	return rows, nil
}

// MarkAnnouncementRead records userID as having read/dismissed an active announcement.
func (r *Repo) MarkAnnouncementRead(ctx context.Context, announcementID, userID uuid.UUID) (bool, error) {
	exists, err := r.queries.ExistsActiveAnnouncement(ctx, announcementID)
	if err != nil {
		return false, database.MapError(err)
	}
	if !exists {
		return false, nil
	}
	if err := r.queries.MarkAnnouncementRead(ctx, notificationdb.MarkAnnouncementReadParams{
		AnnouncementID: announcementID,
		UserID:         userID,
	}); err != nil {
		return false, database.MapError(err)
	}
	return true, nil
}

// ListAnnouncements returns paginated announcements for admin management.
func (r *Repo) ListAnnouncements(ctx context.Context, f AnnouncementFilter) ([]notificationdb.Announcement, int64, error) {
	f.Page, f.Limit = normalizeListPagination(f.Page, f.Limit)
	wb := database.NewWhereBuilder()
	if f.Status != "" {
		wb.And("status = @status", "status", f.Status)
	}
	if f.Severity != "" {
		wb.And("severity = @severity", "severity", f.Severity)
	}
	if f.Search != "" {
		wb.And(`(title ILIKE @search ESCAPE '\' OR content ILIKE @search ESCAPE '\')`, "search", "%"+database.EscapeLikePattern(f.Search)+"%")
	}

	whereSQL := wb.SQL()
	args := wb.Args()

	var total int64
	countSQL := fmt.Sprintf("SELECT COUNT(*) FROM announcements %s", whereSQL)
	if err := r.pool.QueryRow(ctx, countSQL, args).Scan(&total); err != nil {
		return nil, 0, database.MapError(err)
	}
	if total == 0 {
		return []notificationdb.Announcement{}, 0, nil
	}

	offset := (f.Page - 1) * f.Limit
	args["limit"] = f.Limit
	args["offset"] = offset
	querySQL := fmt.Sprintf(`
		SELECT id, title, content, severity, status, pinned, starts_at, expires_at, created_by, updated_by, created_at, updated_at
		FROM announcements
		%s
		ORDER BY pinned DESC, created_at DESC, id DESC
		LIMIT @limit OFFSET @offset
	`, whereSQL)

	rows, err := r.pool.Query(ctx, querySQL, args)
	if err != nil {
		return nil, 0, database.MapError(err)
	}
	defer rows.Close()

	items := make([]notificationdb.Announcement, 0, f.Limit)
	for rows.Next() {
		var item notificationdb.Announcement
		if err := rows.Scan(
			&item.ID,
			&item.Title,
			&item.Content,
			&item.Severity,
			&item.Status,
			&item.Pinned,
			&item.StartsAt,
			&item.ExpiresAt,
			&item.CreatedBy,
			&item.UpdatedBy,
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

// Notify broadcasts an event over PostgreSQL LISTEN/NOTIFY, keeping the payload under PG's 8000-byte limit.
func (r *Repo) Notify(ctx context.Context, ev *Event) error {
	payload, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	// Strip embedded notification DTO if the payload approaches PG NOTIFY's 8KB cap.
	if len(payload) > 7000 && ev.Notification != nil {
		compact := *ev
		compact.Notification = nil
		payload, err = json.Marshal(&compact)
		if err != nil {
			return err
		}
	}
	_, err = r.pool.Exec(ctx, "SELECT pg_notify($1, $2)", NotifyChannel, string(payload))
	return err
}
