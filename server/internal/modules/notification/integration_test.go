//go:build integration

package notification

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/platform/database"
	"tianshu/server/migrations"
)

func openTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping real PostgreSQL integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect test db: %v", err)
	}
	t.Cleanup(pool.Close)

	if err := database.MigrateUp(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate test db: %v", err)
	}
	return pool
}

func insertTestUser(t *testing.T, ctx context.Context, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	id, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("uuid v7: %v", err)
	}
	email := "notif-" + id.String() + "@example.com"
	_, err = pool.Exec(ctx, `
		INSERT INTO users (id, email, display_name, password_hash, status)
		VALUES ($1, $2, 'Test User', 'hash', 'active')
	`, id, email)
	if err != nil {
		t.Fatalf("insert test user: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, id)
	})
	return id
}

func TestNotificationCleanupRunsAtStartup(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	pool := openTestDB(t)
	userID := insertTestUser(t, ctx, pool)
	svc := NewService(NewRepo(pool), nil, nil)
	n, err := svc.Create(ctx, &CreateNotificationParams{UserID: userID, TitleKey: "old.title", BodyKey: "old.body"})
	if err != nil {
		t.Fatalf("create notification: %v", err)
	}
	if _, err := pool.Exec(ctx, "UPDATE notifications SET created_at = $1 WHERE id = $2", time.Now().Add(-8*24*time.Hour), n.ID); err != nil {
		t.Fatalf("age notification: %v", err)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		svc.CleanupWorker(24*time.Hour, 7*24*time.Hour)(ctx)
	}()
	defer func() { cancel(); <-done }()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		var exists bool
		if err := pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM notifications WHERE id = $1)", n.ID).Scan(&exists); err != nil {
			t.Fatalf("check notification: %v", err)
		}
		if !exists {
			return
		}
		select {
		case <-tick.C:
		case <-ctx.Done():
			t.Fatal("startup cleanup did not remove the expired notification")
		}
	}
}

func TestNotificationIsolationAndAnnouncementWindow(t *testing.T) {
	ctx := context.Background()
	pool := openTestDB(t)
	userA := insertTestUser(t, ctx, pool)
	userB := insertTestUser(t, ctx, pool)

	broker := NewBroker("", nil)
	defer broker.Close()
	repo := NewRepo(pool)
	svc := NewService(repo, broker, nil)

	// Create personal notification for userA only.
	nA, err := svc.Create(ctx, &CreateNotificationParams{
		UserID:    userA,
		Category:  CategoryTask,
		Severity:  SeverityInfo,
		TitleKey:  "notifications.templates.taskSucceeded.title",
		BodyKey:   "notifications.templates.taskSucceeded.body",
		Params:    map[string]any{"title": "Export A"},
		ActionURL: "/system/tasks",
	})
	if err != nil {
		t.Fatalf("create notification: %v", err)
	}

	// userB cannot mark read or delete userA's notification.
	if err := svc.MarkNotificationRead(ctx, userB, nA.ID); err == nil {
		t.Fatal("expected userB MarkNotificationRead to fail")
	}
	if err := svc.DeleteNotification(ctx, userB, nA.ID); err == nil {
		t.Fatal("expected userB DeleteNotification to fail")
	}

	// Active announcement visible to both; draft/expired hidden.
	now := time.Now().UTC()
	future := now.Add(time.Hour)
	pastStart := now.Add(-2 * time.Hour)
	pastEnd := now.Add(-time.Hour)

	activeAnn, err := svc.CreateAnnouncement(ctx, userA, &CreateAnnouncementRequest{
		Title:     "Maintenance Window",
		Content:   "System maintenance tonight.",
		Severity:  SeverityCritical,
		Status:    AnnouncementPublished,
		Pinned:    true,
		StartsAt:  &pastStart,
		ExpiresAt: &future,
	})
	if err != nil {
		t.Fatalf("create active announcement: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM announcements WHERE id = $1`, activeAnn.ID)
	})

	expiredAnn, err := svc.CreateAnnouncement(ctx, userA, &CreateAnnouncementRequest{
		Title:     "Old Notice",
		Content:   "Expired.",
		Severity:  SeverityInfo,
		Status:    AnnouncementPublished,
		StartsAt:  &pastStart,
		ExpiresAt: &pastEnd,
	})
	if err != nil {
		t.Fatalf("create expired announcement: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM announcements WHERE id = $1`, expiredAnn.ID)
	})

	draftAnn, err := svc.CreateAnnouncement(ctx, userA, &CreateAnnouncementRequest{
		Title:   "Draft Notice",
		Content: "Unpublished.",
		Status:  AnnouncementDraft,
	})
	if err != nil {
		t.Fatalf("create draft announcement: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM announcements WHERE id = $1`, draftAnn.ID)
	})

	extraAnnouncementIDs := make([]uuid.UUID, 0, 100)
	extraAnnouncementTitles := make([]string, 0, 100)
	for range 100 {
		id, idErr := uuid.NewV7()
		if idErr != nil {
			t.Fatalf("uuid v7 for active announcement cap: %v", idErr)
		}
		extraAnnouncementIDs = append(extraAnnouncementIDs, id)
		extraAnnouncementTitles = append(extraAnnouncementTitles, "Bulk announcement "+id.String())
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM announcements WHERE id = ANY($1::uuid[])`, extraAnnouncementIDs)
	})
	_, err = pool.Exec(ctx, `
		INSERT INTO announcements (id, title, content, severity, status, created_by)
		SELECT id, title, 'Bulk announcement content', 'info', 'published', $3
		FROM unnest($1::uuid[], $2::text[]) AS bulk(id, title)
	`, extraAnnouncementIDs, extraAnnouncementTitles, userA)
	if err != nil {
		t.Fatalf("insert active announcements for cap test: %v", err)
	}

	countsA, err := svc.UnreadCount(ctx, userA)
	if err != nil {
		t.Fatalf("unread count A: %v", err)
	}
	if countsA.Notifications != 1 || countsA.Announcements < 1 || countsA.Total != countsA.Notifications+countsA.Announcements {
		t.Fatalf("unexpected unread counts A: %+v", countsA)
	}

	activeListA, err := svc.ListActiveAnnouncements(ctx, userA)
	if err != nil {
		t.Fatalf("list active announcements: %v", err)
	}
	if len(activeListA) != 100 {
		t.Fatalf("expected active announcement list capped at 100 items, got %d", len(activeListA))
	}
	foundActive := false
	for _, item := range activeListA {
		if item.ID == activeAnn.ID {
			foundActive = true
		}
		if item.ID == expiredAnn.ID || item.ID == draftAnn.ID {
			t.Fatalf("unexpected non-active announcement returned: %+v", item)
		}
	}
	if !foundActive {
		t.Fatal("expected active announcement to appear")
	}

	// Mark announcement read twice (idempotent).
	if err := svc.MarkAnnouncementRead(ctx, userA, activeAnn.ID); err != nil {
		t.Fatalf("mark announcement read: %v", err)
	}
	if err := svc.MarkAnnouncementRead(ctx, userA, activeAnn.ID); err != nil {
		t.Fatalf("mark announcement read idempotent: %v", err)
	}

	// MarkAllRead clears remaining notification & announcements for userA without affecting userB.
	if err := svc.MarkAllRead(ctx, userA); err != nil {
		t.Fatalf("mark all read: %v", err)
	}
	afterA, err := svc.UnreadCount(ctx, userA)
	if err != nil {
		t.Fatalf("unread count A after read-all: %v", err)
	}
	if afterA.Total != 0 {
		t.Fatalf("expected userA unread total 0, got %+v", afterA)
	}

	countsB, err := svc.UnreadCount(ctx, userB)
	if err != nil {
		t.Fatalf("unread count B: %v", err)
	}
	if countsB.Notifications != 0 || countsB.Announcements < 1 {
		t.Fatalf("expected userB announcement still unread, got %+v", countsB)
	}

	// Literal LIKE wildcard must not match unrelated announcements.
	noneAnn, err := svc.ListAnnouncements(ctx, &AnnouncementListQuery{Search: "%", Page: 1, Limit: 20})
	if err != nil {
		t.Fatalf("list announcements wildcard search: %v", err)
	}
	if noneAnn.Pagination.Total != 0 {
		t.Fatalf("expected literal %% search to match nothing, got %d", noneAnn.Pagination.Total)
	}

	// Delete notification works for owner.
	if err := svc.DeleteNotification(ctx, userA, nA.ID); err != nil {
		t.Fatalf("delete own notification: %v", err)
	}

	// Batch status update and batch delete for announcements.
	batchRes, err := svc.BatchUpdateAnnouncementStatus(ctx, userA, &BatchAnnouncementStatusRequest{
		IDs:    []uuid.UUID{draftAnn.ID, expiredAnn.ID},
		Status: AnnouncementArchived,
	})
	if err != nil {
		t.Fatalf("batch update announcement status: %v", err)
	}
	if batchRes.Affected != 2 {
		t.Fatalf("expected 2 announcements updated, got %d", batchRes.Affected)
	}
	delRes, err := svc.BatchDeleteAnnouncements(ctx, &BatchAnnouncementDeleteRequest{
		IDs: []uuid.UUID{draftAnn.ID, expiredAnn.ID},
	})
	if err != nil {
		t.Fatalf("batch delete announcements: %v", err)
	}
	if delRes.Affected != 2 {
		t.Fatalf("expected 2 announcements deleted, got %d", delRes.Affected)
	}
}
