package notification

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tianshu/server/internal/modules/notification/internal/notificationdb"
	"tianshu/server/internal/platform/apperr"
)

// Service orchestrates personal notifications, system announcements, and real-time broadcasts.
type Service struct {
	repo   *Repo
	broker *Broker
	log    *slog.Logger
}

// NewService constructs a notification Service.
func NewService(repo *Repo, broker *Broker, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{
		repo:   repo,
		broker: broker,
		log:    log,
	}
}

// Create inserts a personal notification and publishes a compact real-time event.
func (s *Service) Create(ctx context.Context, p *CreateNotificationParams) (DTO, error) {
	if !isSafeActionURL(p.ActionURL) {
		return DTO{}, errInvalidActionURL()
	}

	id, err := uuid.NewV7()
	if err != nil {
		return DTO{}, fmt.Errorf("generate notification id: %w", err)
	}

	severity := p.Severity
	if severity == "" {
		severity = SeverityInfo
	}
	category := p.Category
	if category == "" {
		category = CategorySystem
	}

	paramsRaw := []byte("{}")
	if len(p.Params) > 0 {
		encoded, marshalErr := json.Marshal(p.Params)
		if marshalErr != nil {
			return DTO{}, fmt.Errorf("marshal notification params: %w", marshalErr)
		}
		paramsRaw = encoded
	}

	row, err := s.repo.InsertNotification(ctx, &notificationdb.InsertNotificationParams{
		ID:        id,
		UserID:    p.UserID,
		Category:  category,
		Severity:  severity,
		TitleKey:  p.TitleKey,
		BodyKey:   p.BodyKey,
		Params:    paramsRaw,
		ActionUrl: strings.TrimSpace(p.ActionURL),
	})
	if err != nil {
		return DTO{}, err
	}

	dto := toNotificationDTO(&row)
	s.emitEvent(ctx, &Event{
		Kind:           "notification",
		UserID:         p.UserID,
		NotificationID: dto.ID,
		Action:         "created",
		Notification:   &dto,
	})
	return dto, nil
}

// NotifyTaskTerminal records a best-effort notification when an async task succeeds or fails.
func (s *Service) NotifyTaskTerminal(
	ctx context.Context,
	userID uuid.UUID,
	taskID uuid.UUID,
	taskType string,
	title string,
	status string,
	hasArtifact bool,
	errorCode string,
) {
	if userID == uuid.Nil {
		return
	}

	var severity, titleKey, bodyKey string
	switch status {
	case "succeeded":
		severity = SeverityInfo
		titleKey = "notifications.templates.taskSucceeded.title"
		if hasArtifact {
			bodyKey = "notifications.templates.taskSucceeded.bodyWithArtifact"
		} else {
			bodyKey = "notifications.templates.taskSucceeded.body"
		}
	case "failed":
		severity = SeverityWarning
		titleKey = "notifications.templates.taskFailed.title"
		bodyKey = "notifications.templates.taskFailed.body"
	default:
		return
	}

	params := map[string]any{
		"task_id":   taskID.String(),
		"task_type": taskType,
		"title":     title,
	}
	if errorCode != "" {
		params["error_code"] = errorCode
	}

	notifyCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if _, err := s.Create(notifyCtx, &CreateNotificationParams{
		UserID:    userID,
		Category:  CategoryTask,
		Severity:  severity,
		TitleKey:  titleKey,
		BodyKey:   bodyKey,
		Params:    params,
		ActionURL: "/system/tasks",
	}); err != nil {
		s.log.WarnContext(notifyCtx, "create task terminal notification failed",
			slog.String("user_id", userID.String()),
			slog.String("task_id", taskID.String()),
			slog.String("status", status),
			slog.Any("error", err),
		)
	}
}

// NotifyRefreshTokenReuse records a critical security alert after refresh token family revocation.
func (s *Service) NotifyRefreshTokenReuse(ctx context.Context, userID uuid.UUID, clientIP, userAgent string) {
	if userID == uuid.Nil {
		return
	}
	params := map[string]any{
		"client_ip":  clientIP,
		"user_agent": userAgent,
	}
	notifyCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if _, err := s.Create(notifyCtx, &CreateNotificationParams{
		UserID:    userID,
		Category:  CategorySecurity,
		Severity:  SeverityCritical,
		TitleKey:  "notifications.templates.refreshReuse.title",
		BodyKey:   "notifications.templates.refreshReuse.body",
		Params:    params,
		ActionURL: "/settings/sessions",
	}); err != nil {
		s.log.WarnContext(notifyCtx, "create refresh token reuse alert failed",
			slog.String("user_id", userID.String()),
			slog.Any("error", err),
		)
	}
}

// ListNotifications returns paginated personal notifications for userID.
func (s *Service) ListNotifications(ctx context.Context, userID uuid.UUID, q *ListQuery) (ListResponse, error) {
	page, limit := normalizeListPagination(q.Page, q.Limit)

	rows, total, err := s.repo.ListNotifications(ctx, Filter{
		UserID:   userID,
		Category: q.Category,
		Read:     q.Read,
		Page:     page,
		Limit:    limit,
	})
	if err != nil {
		return ListResponse{}, err
	}

	items := make([]DTO, 0, len(rows))
	for i := range rows {
		items = append(items, toNotificationDTO(&rows[i]))
	}
	return ListResponse{
		Items: items,
		Pagination: PaginationMeta{
			Total:    total,
			Page:     page,
			PageSize: limit,
		},
	}, nil
}

// UnreadCount returns unread personal notifications and unread active announcements for userID.
func (s *Service) UnreadCount(ctx context.Context, userID uuid.UUID) (UnreadCountResponse, error) {
	return s.repo.UnreadCounts(ctx, userID)
}

// MarkNotificationRead marks a single user notification read.
func (s *Service) MarkNotificationRead(ctx context.Context, userID, notificationID uuid.UUID) error {
	found, err := s.repo.MarkNotificationRead(ctx, notificationID, userID)
	if err != nil {
		return err
	}
	if !found {
		return errNotificationNotFound()
	}
	return nil
}

// MarkAllRead marks all unread personal notifications and currently active announcements read for userID.
func (s *Service) MarkAllRead(ctx context.Context, userID uuid.UUID) error {
	return s.repo.MarkAllRead(ctx, userID)
}

// DeleteNotification removes a personal notification belonging to userID.
func (s *Service) DeleteNotification(ctx context.Context, userID, notificationID uuid.UUID) error {
	deleted, err := s.repo.DeleteNotificationForUser(ctx, notificationID, userID)
	if err != nil {
		return err
	}
	if !deleted {
		return errNotificationNotFound()
	}
	return nil
}

// ListActiveAnnouncements returns active published announcements with read status for userID.
func (s *Service) ListActiveAnnouncements(ctx context.Context, userID uuid.UUID) ([]ActiveAnnouncementDTO, error) {
	rows, err := s.repo.ListActiveAnnouncementsForUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	items := make([]ActiveAnnouncementDTO, 0, len(rows))
	for i := range rows {
		r := &rows[i]
		items = append(items, ActiveAnnouncementDTO{
			ID:        r.ID,
			Title:     r.Title,
			Content:   r.Content,
			Severity:  r.Severity,
			Pinned:    r.Pinned,
			StartsAt:  r.StartsAt,
			ExpiresAt: r.ExpiresAt,
			IsRead:    r.ReadAt != nil,
			ReadAt:    r.ReadAt,
			CreatedAt: r.CreatedAt,
			UpdatedAt: r.UpdatedAt,
		})
	}
	return items, nil
}

// MarkAnnouncementRead marks an active announcement read/dismissed for userID.
func (s *Service) MarkAnnouncementRead(ctx context.Context, userID, announcementID uuid.UUID) error {
	found, err := s.repo.MarkAnnouncementRead(ctx, announcementID, userID)
	if err != nil {
		return err
	}
	if !found {
		return errAnnouncementNotFound()
	}
	return nil
}

// ListAnnouncements returns paginated announcements for admin management.
func (s *Service) ListAnnouncements(ctx context.Context, q *AnnouncementListQuery) (AnnouncementListResponse, error) {
	page, limit := normalizeListPagination(q.Page, q.Limit)

	rows, total, err := s.repo.ListAnnouncements(ctx, AnnouncementFilter{
		Status:   q.Status,
		Severity: q.Severity,
		Search:   strings.TrimSpace(q.Search),
		Page:     page,
		Limit:    limit,
	})
	if err != nil {
		return AnnouncementListResponse{}, err
	}

	items := make([]AnnouncementDTO, 0, len(rows))
	for i := range rows {
		items = append(items, toAnnouncementDTO(&rows[i]))
	}
	return AnnouncementListResponse{
		Items: items,
		Pagination: PaginationMeta{
			Total:    total,
			Page:     page,
			PageSize: limit,
		},
	}, nil
}

// CreateAnnouncement creates a new system announcement and broadcasts if published.
func (s *Service) CreateAnnouncement(ctx context.Context, actorID uuid.UUID, req *CreateAnnouncementRequest) (AnnouncementDTO, error) {
	if req.StartsAt != nil && req.ExpiresAt != nil && !req.ExpiresAt.After(*req.StartsAt) {
		return AnnouncementDTO{}, errInvalidTimeWindow()
	}

	id, err := uuid.NewV7()
	if err != nil {
		return AnnouncementDTO{}, fmt.Errorf("generate announcement id: %w", err)
	}

	severity := req.Severity
	if severity == "" {
		severity = SeverityInfo
	}
	status := req.Status
	if status == "" {
		status = AnnouncementDraft
	}

	row, err := s.repo.InsertAnnouncement(ctx, &notificationdb.InsertAnnouncementParams{
		ID:        id,
		Title:     strings.TrimSpace(req.Title),
		Content:   strings.TrimSpace(req.Content),
		Severity:  severity,
		Status:    status,
		Pinned:    req.Pinned,
		StartsAt:  req.StartsAt,
		ExpiresAt: req.ExpiresAt,
		CreatedBy: &actorID,
		UpdatedBy: &actorID,
	})
	if err != nil {
		return AnnouncementDTO{}, err
	}

	dto := toAnnouncementDTO(&row)
	if dto.Status == AnnouncementPublished {
		s.emitEvent(ctx, &Event{
			Kind:           "announcement",
			AnnouncementID: dto.ID,
			Action:         "created",
		})
	}
	return dto, nil
}

// UpdateAnnouncement updates an existing announcement and broadcasts state changes to connected users.
func (s *Service) UpdateAnnouncement(ctx context.Context, actorID, id uuid.UUID, req *UpdateAnnouncementRequest) (AnnouncementDTO, error) {
	if req.StartsAt != nil && req.ExpiresAt != nil && !req.ExpiresAt.After(*req.StartsAt) {
		return AnnouncementDTO{}, errInvalidTimeWindow()
	}

	existing, err := s.repo.GetAnnouncementByID(ctx, id)
	if err != nil {
		if isNotFound(err) {
			return AnnouncementDTO{}, errAnnouncementNotFound()
		}
		return AnnouncementDTO{}, err
	}

	row, err := s.repo.UpdateAnnouncement(ctx, &notificationdb.UpdateAnnouncementParams{
		ID:        id,
		Title:     strings.TrimSpace(req.Title),
		Content:   strings.TrimSpace(req.Content),
		Severity:  req.Severity,
		Status:    req.Status,
		Pinned:    req.Pinned,
		StartsAt:  req.StartsAt,
		ExpiresAt: req.ExpiresAt,
		UpdatedBy: &actorID,
	})
	if err != nil {
		if isNotFound(err) {
			return AnnouncementDTO{}, errAnnouncementNotFound()
		}
		return AnnouncementDTO{}, err
	}

	dto := toAnnouncementDTO(&row)
	if existing.Status == AnnouncementPublished || dto.Status == AnnouncementPublished {
		s.emitEvent(ctx, &Event{
			Kind:           "announcement",
			AnnouncementID: dto.ID,
			Action:         "updated",
		})
	}
	return dto, nil
}

// DeleteAnnouncement removes an announcement and notifies clients if it was published.
func (s *Service) DeleteAnnouncement(ctx context.Context, id uuid.UUID) error {
	existing, err := s.repo.GetAnnouncementByID(ctx, id)
	if err != nil {
		if isNotFound(err) {
			return errAnnouncementNotFound()
		}
		return err
	}

	deleted, err := s.repo.DeleteAnnouncement(ctx, id)
	if err != nil {
		return err
	}
	if !deleted {
		return errAnnouncementNotFound()
	}
	if existing.Status == AnnouncementPublished {
		s.emitEvent(ctx, &Event{
			Kind:           "announcement",
			AnnouncementID: id,
			Action:         "deleted",
		})
	}
	return nil
}

// BatchUpdateAnnouncementStatus updates status for multiple announcements atomically and broadcasts once.
func (s *Service) BatchUpdateAnnouncementStatus(ctx context.Context, actorID uuid.UUID, req *BatchAnnouncementStatusRequest) (BatchResultResponse, error) {
	affected, err := s.repo.BatchUpdateAnnouncementStatus(ctx, req.IDs, req.Status, actorID)
	if err != nil {
		return BatchResultResponse{}, err
	}
	if affected > 0 {
		s.emitEvent(ctx, &Event{
			Kind:   "announcement",
			Action: "updated",
		})
	}
	return BatchResultResponse{Affected: affected}, nil
}

// BatchDeleteAnnouncements deletes multiple announcements atomically and broadcasts once.
func (s *Service) BatchDeleteAnnouncements(ctx context.Context, req *BatchAnnouncementDeleteRequest) (BatchResultResponse, error) {
	affected, err := s.repo.BatchDeleteAnnouncements(ctx, req.IDs)
	if err != nil {
		return BatchResultResponse{}, err
	}
	if affected > 0 {
		s.emitEvent(ctx, &Event{
			Kind:   "announcement",
			Action: "deleted",
		})
	}
	return BatchResultResponse{Affected: affected}, nil
}

// CleanupWorker periodically removes personal notifications older than retention.
func (s *Service) CleanupWorker(interval, retention time.Duration) func(ctx context.Context) {
	if retention <= 0 {
		retention = DefaultRetentionDays * 24 * time.Hour
	}
	return s.CleanupWorkerDynamic(interval, func(context.Context) time.Duration {
		return retention
	})
}

// effectiveNotificationRetention falls back to DefaultRetentionDays for non-positive
// values and clamps shorter values up to 7 days to prevent accidental mass deletion.
func effectiveNotificationRetention(retention time.Duration) time.Duration {
	const minNotificationRetention = 7 * 24 * time.Hour
	if retention <= 0 {
		return DefaultRetentionDays * 24 * time.Hour
	}
	if retention < minNotificationRetention {
		return minNotificationRetention
	}
	return retention
}

// CleanupWorkerDynamic removes personal notifications at startup and on each tick
// using the current retention policy. Durations shorter than 7 days are clamped.
func (s *Service) CleanupWorkerDynamic(interval time.Duration, retentionFn func(ctx context.Context) time.Duration) func(ctx context.Context) {
	if interval <= 0 {
		interval = 24 * time.Hour
	}
	return func(ctx context.Context) {
		if retentionFn == nil {
			return
		}
		// The first pass must not depend on a replica staying up for a full interval.
		timer := time.NewTimer(0)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				if ctx.Err() != nil {
					return
				}
				timer.Reset(interval)
				cleanupCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
				retention := effectiveNotificationRetention(retentionFn(cleanupCtx))
				cutoff := time.Now().UTC().Add(-retention)
				deleted, err := s.repo.DeleteExpiredNotifications(cleanupCtx, cutoff)
				cancel()
				if err != nil {
					s.log.WarnContext(ctx, "cleanup expired notifications failed", slog.Any("error", err))
					continue
				}
				if deleted > 0 {
					s.log.InfoContext(ctx, "cleaned up expired notifications", slog.Int64("deleted", deleted))
				}
			}
		}
	}
}

func (s *Service) emitEvent(ctx context.Context, ev *Event) {
	notifyCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if err := s.repo.Notify(notifyCtx, ev); err != nil {
		s.log.WarnContext(notifyCtx, "emit notification pg_notify failed", slog.Any("error", err))
		// Fall back to in-process fan-out so single-instance clients still update immediately.
		if s.broker != nil {
			s.broker.Publish(ev)
		}
	}
}

func toNotificationDTO(row *notificationdb.Notification) DTO {
	params := json.RawMessage(row.Params)
	if len(params) == 0 {
		params = json.RawMessage("{}")
	}
	return DTO{
		ID:        row.ID,
		Category:  row.Category,
		Severity:  row.Severity,
		TitleKey:  row.TitleKey,
		BodyKey:   row.BodyKey,
		Params:    params,
		ActionURL: row.ActionUrl,
		ReadAt:    row.ReadAt,
		CreatedAt: row.CreatedAt,
	}
}

func toAnnouncementDTO(row *notificationdb.Announcement) AnnouncementDTO {
	return AnnouncementDTO{
		ID:        row.ID,
		Title:     row.Title,
		Content:   row.Content,
		Severity:  row.Severity,
		Status:    row.Status,
		Pinned:    row.Pinned,
		StartsAt:  row.StartsAt,
		ExpiresAt: row.ExpiresAt,
		CreatedBy: row.CreatedBy,
		UpdatedBy: row.UpdatedBy,
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
}

func isNotFound(err error) bool {
	if errors.Is(err, pgx.ErrNoRows) {
		return true
	}
	var appErr *apperr.AppError
	return errors.As(err, &appErr) && appErr.Code == apperr.CodeNotFound
}
