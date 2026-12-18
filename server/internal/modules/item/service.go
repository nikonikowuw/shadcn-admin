package item

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/item/internal/itemdb"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/database"
	"tianshu/server/internal/platform/security"
)

// Store defines the narrow persistence contract required by Service.
type Store interface {
	Create(ctx context.Context, params *itemdb.CreateItemParams) (itemdb.Item, error)
	GetByID(ctx context.Context, id uuid.UUID) (itemdb.Item, error)
	Update(ctx context.Context, params *itemdb.UpdateItemParams) (itemdb.Item, error)
	Delete(ctx context.Context, id uuid.UUID) error
	BatchDelete(ctx context.Context, ids []uuid.UUID, ownerID uuid.UUID) (int64, error)
	BatchUpdateStatus(ctx context.Context, ids []uuid.UUID, ownerID uuid.UUID, status string) (int64, error)
	BatchDeleteByIDs(ctx context.Context, ids []uuid.UUID) (int64, error)
	BatchUpdateStatusByIDs(ctx context.Context, ids []uuid.UUID, status string) (int64, error)
	List(ctx context.Context, filter *ListFilter) ([]itemdb.Item, int64, error)
}

// Service implements item business workflows and ownership authorization.
type Service struct {
	repo Store
}

// NewService constructs an item Service.
func NewService(repo Store) *Service {
	return &Service{repo: repo}
}

// Create creates a new item owned by caller.
func (s *Service) Create(ctx context.Context, caller security.Principal, req CreateRequest) (Response, error) {
	title := strings.TrimSpace(req.Title)
	if title == "" {
		return Response{}, errTitleRequired()
	}

	id, err := security.NewID()
	if err != nil {
		return Response{}, apperr.Internal(err)
	}

	status := req.Status
	if status == "" {
		status = StatusDraft
	}

	row, err := s.repo.Create(ctx, &itemdb.CreateItemParams{
		ID:          id,
		OwnerID:     caller.UserID,
		Title:       title,
		Description: strings.TrimSpace(req.Description),
		Status:      status,
	})
	if err != nil {
		return Response{}, err
	}

	return toResponse(&row), nil
}

// Get retrieves an item by ID if owned by caller or if caller is an admin.
func (s *Service) Get(ctx context.Context, caller security.Principal, id uuid.UUID) (Response, error) {
	row, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return Response{}, err
	}
	if !canAccess(caller, row.OwnerID) {
		// Hide existence of other users' items to prevent ID enumeration (404 instead of 403).
		return Response{}, errNotFound()
	}
	return toResponse(&row), nil
}

// List returns paginated items scoped to caller (or all items for admin).
func (s *Service) List(ctx context.Context, caller security.Principal, query *ListQuery) (ListResponse, error) {
	page, pageSize, _ := database.NormalizePagination(query.Page, query.PageSize)

	filter := ListFilter{
		Status:   query.Status,
		Keyword:  query.Keyword,
		SortBy:   query.SortBy,
		SortDir:  query.SortDir,
		Page:     page,
		PageSize: pageSize,
	}
	if caller.Role != security.RoleAdmin {
		ownerID := caller.UserID
		filter.OwnerID = &ownerID
	}

	rows, total, err := s.repo.List(ctx, &filter)
	if err != nil {
		return ListResponse{}, err
	}

	items := make([]Response, 0, len(rows))
	for i := range rows {
		items = append(items, toResponse(&rows[i]))
	}

	return ListResponse{
		Items: items,
		Pagination: PaginationMeta{
			Total:    total,
			Page:     page,
			PageSize: pageSize,
		},
	}, nil
}

// Update applies partial updates to an item after verifying ownership.
func (s *Service) Update(ctx context.Context, caller security.Principal, id uuid.UUID, req UpdateRequest) (Response, error) {
	existing, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return Response{}, err
	}
	if !canAccess(caller, existing.OwnerID) {
		return Response{}, errNotFound()
	}

	title := existing.Title
	if req.Title != nil {
		title = strings.TrimSpace(*req.Title)
		if title == "" {
			return Response{}, errTitleRequired()
		}
	}
	description := existing.Description
	if req.Description != nil {
		description = strings.TrimSpace(*req.Description)
	}
	status := existing.Status
	if req.Status != nil {
		status = *req.Status
	}

	updated, err := s.repo.Update(ctx, &itemdb.UpdateItemParams{
		ID:          existing.ID,
		Title:       title,
		Description: description,
		Status:      status,
	})
	if err != nil {
		return Response{}, err
	}

	return toResponse(&updated), nil
}

// Delete deletes an item after verifying ownership.
func (s *Service) Delete(ctx context.Context, caller security.Principal, id uuid.UUID) error {
	existing, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if !canAccess(caller, existing.OwnerID) {
		return errNotFound()
	}
	return s.repo.Delete(ctx, existing.ID)
}

// BatchDelete deletes multiple items; admins may delete across owners while users stay owner-scoped.
func (s *Service) BatchDelete(ctx context.Context, caller security.Principal, req *BatchDeleteRequest) (int64, error) {
	if caller.Role == security.RoleAdmin {
		return s.repo.BatchDeleteByIDs(ctx, req.IDs)
	}
	return s.repo.BatchDelete(ctx, req.IDs, caller.UserID)
}

// BatchUpdateStatus updates status for multiple items; admins may update across owners.
func (s *Service) BatchUpdateStatus(ctx context.Context, caller security.Principal, req *BatchUpdateStatusRequest) (int64, error) {
	if caller.Role == security.RoleAdmin {
		return s.repo.BatchUpdateStatusByIDs(ctx, req.IDs, req.Status)
	}
	return s.repo.BatchUpdateStatus(ctx, req.IDs, caller.UserID, req.Status)
}

func canAccess(caller security.Principal, ownerID uuid.UUID) bool {
	return caller.Role == security.RoleAdmin || caller.UserID == ownerID
}
