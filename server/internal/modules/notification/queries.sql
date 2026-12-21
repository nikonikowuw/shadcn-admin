-- name: InsertNotification :one
INSERT INTO notifications (
  id, user_id, category, severity, title_key, body_key, params, action_url
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id, user_id, category, severity, title_key, body_key, params, action_url, read_at, created_at;

-- name: MarkNotificationRead :execrows
UPDATE notifications
SET read_at = NOW()
WHERE id = $1
  AND user_id = $2
  AND read_at IS NULL;

-- name: ExistsNotificationForUser :one
SELECT EXISTS (
  SELECT 1
  FROM notifications
  WHERE id = $1 AND user_id = $2
);

-- name: MarkAllNotificationsRead :exec
UPDATE notifications
SET read_at = NOW()
WHERE user_id = $1
  AND read_at IS NULL;

-- name: DeleteNotificationForUser :execrows
DELETE FROM notifications
WHERE id = $1 AND user_id = $2;

-- name: CountUnreadNotifications :one
SELECT COUNT(*)
FROM notifications
WHERE user_id = $1
  AND read_at IS NULL;

-- name: DeleteExpiredNotifications :execrows
DELETE FROM notifications
WHERE id IN (
  SELECT id
  FROM notifications
  WHERE created_at < sqlc.arg(cutoff)::timestamptz
  LIMIT sqlc.arg(batch_size)::int
);

-- name: InsertAnnouncement :one
INSERT INTO announcements (
  id, title, content, severity, status, pinned, starts_at, expires_at, created_by, updated_by
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING id, title, content, severity, status, pinned, starts_at, expires_at, created_by, updated_by, created_at, updated_at;

-- name: GetAnnouncementByID :one
SELECT id, title, content, severity, status, pinned, starts_at, expires_at, created_by, updated_by, created_at, updated_at
FROM announcements
WHERE id = $1;

-- name: UpdateAnnouncement :one
UPDATE announcements
SET title = $2,
    content = $3,
    severity = $4,
    status = $5,
    pinned = $6,
    starts_at = $7,
    expires_at = $8,
    updated_by = $9,
    updated_at = NOW()
WHERE id = $1
RETURNING id, title, content, severity, status, pinned, starts_at, expires_at, created_by, updated_by, created_at, updated_at;

-- name: DeleteAnnouncement :execrows
DELETE FROM announcements
WHERE id = $1;

-- name: BatchUpdateAnnouncementStatus :execrows
UPDATE announcements
SET status = $2,
    updated_by = $3,
    updated_at = NOW()
WHERE id = ANY($1::uuid[]);

-- name: BatchDeleteAnnouncements :execrows
DELETE FROM announcements
WHERE id = ANY($1::uuid[]);

-- name: ListActiveAnnouncementsForUser :many
SELECT
  a.id,
  a.title,
  a.content,
  a.severity,
  a.pinned,
  a.starts_at,
  a.expires_at,
  a.created_at,
  a.updated_at,
  ar.read_at
FROM announcements a
LEFT JOIN announcement_reads ar
  ON ar.announcement_id = a.id
  AND ar.user_id = $1
WHERE a.status = 'published'
  AND (a.starts_at IS NULL OR a.starts_at <= NOW())
  AND (a.expires_at IS NULL OR a.expires_at > NOW())
ORDER BY a.pinned DESC, a.created_at DESC
LIMIT 100;

-- name: CountUnreadActiveAnnouncementsForUser :one
SELECT COUNT(*)
FROM announcements a
LEFT JOIN announcement_reads ar
  ON ar.announcement_id = a.id
  AND ar.user_id = $1
WHERE a.status = 'published'
  AND (a.starts_at IS NULL OR a.starts_at <= NOW())
  AND (a.expires_at IS NULL OR a.expires_at > NOW())
  AND ar.announcement_id IS NULL;

-- name: ExistsActiveAnnouncement :one
SELECT EXISTS (
  SELECT 1
  FROM announcements
  WHERE id = $1
    AND status = 'published'
    AND (starts_at IS NULL OR starts_at <= NOW())
    AND (expires_at IS NULL OR expires_at > NOW())
);

-- name: MarkAnnouncementRead :exec
INSERT INTO announcement_reads (announcement_id, user_id, read_at)
VALUES ($1, $2, NOW())
ON CONFLICT (announcement_id, user_id) DO NOTHING;

-- name: MarkAllActiveAnnouncementsRead :exec
INSERT INTO announcement_reads (announcement_id, user_id, read_at)
SELECT a.id, $1, NOW()
FROM announcements a
WHERE a.status = 'published'
  AND (a.starts_at IS NULL OR a.starts_at <= NOW())
  AND (a.expires_at IS NULL OR a.expires_at > NOW())
ON CONFLICT (announcement_id, user_id) DO NOTHING;
