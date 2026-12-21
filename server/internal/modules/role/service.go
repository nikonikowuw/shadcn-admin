package role

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/role/internal/roledb"
	"tianshu/server/internal/platform/apperr"
)

// Store defines the narrow persistence contract required by Service.
type Store interface {
	Create(ctx context.Context, arg *roledb.CreateRoleParams) (roledb.Role, error)
	GetByID(ctx context.Context, id uuid.UUID) (roledb.Role, error)
	List(ctx context.Context) ([]roledb.Role, error)
	Update(ctx context.Context, arg roledb.UpdateRoleParams) (roledb.Role, error)
	Delete(ctx context.Context, id uuid.UUID) (int64, error)
	ListPermissionIDs(ctx context.Context, roleID uuid.UUID) ([]uuid.UUID, error)
	ListActivePermissionIDs(ctx context.Context) ([]uuid.UUID, error)
	SetPermissions(ctx context.Context, roleID uuid.UUID, permissionIDs []uuid.UUID) error
}

// Service implements role business logic.
type Service struct {
	repo            Store
	mutationHook    []func(context.Context)
	listCallerPerms func(ctx context.Context, userID uuid.UUID) ([]string, error)
}

// NewService constructs a role service.
func NewService(repo Store) *Service {
	return &Service{repo: repo}
}

// WithPermissionCeiling restricts non-super_admin callers from granting permissions
// they do not already hold.
func (s *Service) WithPermissionCeiling(fn func(ctx context.Context, userID uuid.UUID) ([]string, error)) *Service {
	s.listCallerPerms = fn
	return s
}

// WithMutationHooks registers callbacks invoked after any role mutation so
// dependent caches (such as the auth permission cache) can be invalidated.
func (s *Service) WithMutationHooks(hooks ...func(context.Context)) *Service {
	for _, h := range hooks {
		if h != nil {
			s.mutationHook = append(s.mutationHook, h)
		}
	}
	return s
}

func (s *Service) notifyMutation(ctx context.Context) {
	for _, h := range s.mutationHook {
		h(ctx)
	}
}

// List returns all roles.
func (s *Service) List(ctx context.Context) ([]DTO, error) {
	rows, err := s.repo.List(ctx)
	if err != nil {
		return nil, err
	}
	res := make([]DTO, 0, len(rows))
	for i := range rows {
		res = append(res, toDTO(&rows[i]))
	}
	return res, nil
}

// Create creates a new role.
func (s *Service) Create(ctx context.Context, req CreateRequest) (DTO, error) {
	code := strings.TrimSpace(req.Code)
	if err := validateRoleCode(code); err != nil {
		return DTO{}, err
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		return DTO{}, apperr.ValidationFailed([]apperr.FieldDetail{{Field: "name", Tag: "required"}})
	}

	status := req.Status
	if status == "" {
		status = StatusActive
	}

	id, err := uuid.NewV7()
	if err != nil {
		return DTO{}, apperr.Internal(err)
	}

	row, err := s.repo.Create(ctx, &roledb.CreateRoleParams{
		ID:          id,
		Code:        code,
		Name:        name,
		Description: strings.TrimSpace(req.Description),
		IsSystem:    false,
		Status:      status,
	})
	if err != nil {
		if apperr.HasCode(err, apperr.CodeConflict) {
			return DTO{}, errAlreadyExists()
		}
		return DTO{}, err
	}
	s.notifyMutation(ctx)
	return toDTO(&row), nil
}

// Update updates an existing role.
func (s *Service) Update(ctx context.Context, id uuid.UUID, req UpdateRequest) (DTO, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return DTO{}, apperr.ValidationFailed([]apperr.FieldDetail{{Field: "name", Tag: "required"}})
	}

	existing, err := s.repo.GetByID(ctx, id)
	if err != nil {
		if apperr.HasCode(err, apperr.CodeNotFound) {
			return DTO{}, errNotFound()
		}
		return DTO{}, err
	}

	// 系统内置角色（如 super_admin）禁止被禁用或删除，防止管理后台失去最高权限兜底。
	if existing.IsSystem && req.Status == StatusDisabled {
		return DTO{}, errSystemImmutable()
	}

	row, err := s.repo.Update(ctx, roledb.UpdateRoleParams{
		ID:          id,
		Name:        name,
		Description: strings.TrimSpace(req.Description),
		Status:      req.Status,
	})
	if err != nil {
		if apperr.HasCode(err, apperr.CodeNotFound) {
			return DTO{}, errNotFound()
		}
		return DTO{}, err
	}
	s.notifyMutation(ctx)
	return toDTO(&row), nil
}

// Delete removes a non-system role.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	existing, err := s.repo.GetByID(ctx, id)
	if err != nil {
		if apperr.HasCode(err, apperr.CodeNotFound) {
			return errNotFound()
		}
		return err
	}
	if existing.IsSystem {
		return errSystemImmutable()
	}

	n, err := s.repo.Delete(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return errNotFound()
	}
	s.notifyMutation(ctx)
	return nil
}

// GetPermissions returns permission IDs assigned to a role.
// super_admin bypasses role_permissions at runtime, so return all active permission IDs.
func (s *Service) GetPermissions(ctx context.Context, id uuid.UUID) ([]uuid.UUID, error) {
	existing, err := s.repo.GetByID(ctx, id)
	if err != nil {
		if apperr.HasCode(err, apperr.CodeNotFound) {
			return nil, errNotFound()
		}
		return nil, err
	}
	if strings.EqualFold(existing.Code, "super_admin") {
		return s.repo.ListActivePermissionIDs(ctx)
	}
	return s.repo.ListPermissionIDs(ctx, id)
}

// SetPermissions replaces permission IDs assigned to a non-system role.
func (s *Service) SetPermissions(ctx context.Context, id uuid.UUID, permissionIDs []uuid.UUID) error {
	return s.SetPermissionsForActor(ctx, uuid.Nil, id, permissionIDs)
}

// SetPermissionsForActor replaces permission IDs assigned to a non-system role,
// preventing non-super_admin callers from granting permissions they do not hold.
func (s *Service) SetPermissionsForActor(ctx context.Context, actorID, id uuid.UUID, permissionIDs []uuid.UUID) error {
	if s.listCallerPerms != nil && actorID != uuid.Nil && len(permissionIDs) > 0 {
		callerCodes, err := s.listCallerPerms(ctx, actorID)
		if err != nil {
			return err
		}
		if !slices.Contains(callerCodes, "*") {
			lookup, ok := s.repo.(interface {
				ListPermissionCodesByIDs(context.Context, []uuid.UUID) ([]string, error)
			})
			if ok {
				targetCodes, lookupErr := lookup.ListPermissionCodesByIDs(ctx, permissionIDs)
				if lookupErr != nil {
					return lookupErr
				}
				allowed := make(map[string]struct{}, len(callerCodes))
				for _, code := range callerCodes {
					allowed[code] = struct{}{}
				}
				for _, code := range targetCodes {
					if _, exists := allowed[code]; !exists {
						return errPrivilegeEscalation()
					}
				}
			}
		}
	}
	if err := s.repo.SetPermissions(ctx, id, permissionIDs); err != nil {
		return err
	}
	s.notifyMutation(ctx)
	return nil
}

func validateRoleCode(code string) error {
	if code == "" {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "code", Tag: "required"}})
	}
	if len(code) < 2 {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "code", Tag: "min", Param: "2"}})
	}
	for i := 0; i < len(code); i++ {
		c := code[i]
		isValid := (c >= 'a' && c <= 'z') ||
			(c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') ||
			c == '_' || c == '-' || c == ':'
		if !isValid {
			return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "code", Tag: "role_code"}})
		}
	}
	return nil
}
