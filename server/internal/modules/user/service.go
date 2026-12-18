package user

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/user/internal/userdb"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/database"
	"tianshu/server/internal/platform/security"
)

// Service implements user management business logic.
type Service struct {
	repo *Repo
}

// NewService constructs a user service.
func NewService(repo *Repo) *Service {
	return &Service{repo: repo}
}

// List returns paginated users.
func (s *Service) List(ctx context.Context, query ListQuery) (ListResponse, error) {
	page, pageSize, _ := database.NormalizePagination(query.Page, query.PageSize)

	items, total, err := s.repo.List(ctx, strings.TrimSpace(query.Search), strings.TrimSpace(query.Status), page, pageSize)
	if err != nil {
		return ListResponse{}, err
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

// Create creates a new user.
func (s *Service) Create(ctx context.Context, req CreateRequest) (DTO, error) {
	status := req.Status
	if status == "" {
		status = StatusActive
	}

	hash, err := security.HashPassword(req.Password)
	if err != nil {
		return DTO{}, apperr.Internal(err)
	}

	id, err := uuid.NewV7()
	if err != nil {
		return DTO{}, apperr.Internal(err)
	}

	u, err := s.repo.Create(ctx, &userdb.CreateUserParams{
		ID:           id,
		Email:        strings.ToLower(strings.TrimSpace(req.Email)),
		PasswordHash: hash,
		DisplayName:  strings.TrimSpace(req.DisplayName),
		Role:         "user",
		Status:       status,
	})
	if err != nil {
		if isAppErrCode(err, apperr.CodeConflict) {
			return DTO{}, errAlreadyExists()
		}
		return DTO{}, err
	}
	return toCreateDTO(&u), nil
}

// Update updates an existing user.
func (s *Service) Update(ctx context.Context, id uuid.UUID, req UpdateRequest) (DTO, error) {
	if _, err := s.repo.GetByID(ctx, id); err != nil {
		if isAppErrCode(err, apperr.CodeNotFound) {
			return DTO{}, errNotFound()
		}
		return DTO{}, err
	}

	u, err := s.repo.Update(ctx, userdb.UpdateUserParams{
		ID:          id,
		DisplayName: strings.TrimSpace(req.DisplayName),
		Status:      req.Status,
	})
	if err != nil {
		return DTO{}, err
	}
	return toUpdateDTO(&u), nil
}

// Delete removes a user.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	n, err := s.repo.Delete(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return errNotFound()
	}
	return nil
}

// GetRoles returns role IDs assigned to a user.
func (s *Service) GetRoles(ctx context.Context, id uuid.UUID) ([]uuid.UUID, error) {
	if _, err := s.repo.GetByID(ctx, id); err != nil {
		if isAppErrCode(err, apperr.CodeNotFound) {
			return nil, errNotFound()
		}
		return nil, err
	}
	return s.repo.ListRoleIDs(ctx, id)
}

// SetRoles replaces role IDs assigned to a user.
func (s *Service) SetRoles(ctx context.Context, id uuid.UUID, roleIDs []uuid.UUID) error {
	if _, err := s.repo.GetByID(ctx, id); err != nil {
		if isAppErrCode(err, apperr.CodeNotFound) {
			return errNotFound()
		}
		return err
	}
	return s.repo.SetRoles(ctx, id, roleIDs)
}
