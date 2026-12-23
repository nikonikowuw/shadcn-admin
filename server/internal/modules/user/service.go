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

// SessionRevokeHook is invoked when an administrator forcibly revokes all active
// login sessions for a user.
type SessionRevokeHook func(ctx context.Context, userID uuid.UUID) error

// AvatarDeleteHook is invoked best-effort after deleting a user who had an avatar file
// so the orphaned stored_files row is marked for garbage collection.
type AvatarDeleteHook func(ctx context.Context, fileID uuid.UUID)

// Store defines the persistence contract required by user.Service.
type Store interface {
	Create(ctx context.Context, arg *userdb.CreateUserParams) (userdb.CreateUserRow, error)
	GetByID(ctx context.Context, id uuid.UUID) (userdb.GetUserByIDRow, error)
	List(ctx context.Context, search, status, sort, order string, page, limit int) ([]DTO, int64, error)
	Update(ctx context.Context, arg userdb.UpdateUserParams) (userdb.UpdateUserRow, error)
	UpdatePassword(ctx context.Context, id uuid.UUID, passwordHash string) (int64, error)
	DeleteReturningAvatar(ctx context.Context, id uuid.UUID) (*uuid.UUID, bool, error)
	ListRoleIDs(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error)
	SetRoles(ctx context.Context, userID uuid.UUID, roleIDs []uuid.UUID) error
}

// Service implements user management business logic.
type Service struct {
	repo               Store
	sessionRevokeHooks []SessionRevokeHook
	avatarDeleteHook   AvatarDeleteHook
	passwordPolicyFn   func(ctx context.Context) (security.PasswordPolicy, error)
	isSuperAdminFn     func(ctx context.Context, userID uuid.UUID) (bool, error)
}

// NewService constructs a user service.
func NewService(repo Store) *Service {
	return &Service{repo: repo}
}

// WithPrivilegeGuard restricts mutations against super_admin accounts and assignment
// of the super_admin role to callers who themselves hold super_admin.
func (s *Service) WithPrivilegeGuard(isSuperAdmin func(ctx context.Context, userID uuid.UUID) (bool, error)) *Service {
	s.isSuperAdminFn = isSuperAdmin
	return s
}

func hasSuperAdminRoleCode(codes []string) bool {
	for _, code := range codes {
		if strings.EqualFold(code, "super_admin") {
			return true
		}
	}
	return false
}

func (s *Service) ensureCanManageTarget(ctx context.Context, actorID uuid.UUID, targetRoleCodes []string) error {
	if s.isSuperAdminFn == nil || actorID == uuid.Nil || !hasSuperAdminRoleCode(targetRoleCodes) {
		return nil
	}
	ok, err := s.isSuperAdminFn(ctx, actorID)
	if err != nil {
		return err
	}
	if !ok {
		return errSuperAdminRequired()
	}
	return nil
}

func (s *Service) ensureCanAssignRoles(ctx context.Context, actorID uuid.UUID, roleIDs []uuid.UUID) error {
	if s.isSuperAdminFn == nil || actorID == uuid.Nil || len(roleIDs) == 0 {
		return nil
	}
	checker, ok := s.repo.(interface {
		ContainsSuperAdminRole(context.Context, []uuid.UUID) (bool, error)
	})
	if !ok {
		return nil
	}
	includesSuperAdmin, err := checker.ContainsSuperAdminRole(ctx, roleIDs)
	if err != nil {
		return err
	}
	if !includesSuperAdmin {
		return nil
	}
	callerIsSuperAdmin, err := s.isSuperAdminFn(ctx, actorID)
	if err != nil {
		return err
	}
	if !callerIsSuperAdmin {
		return errSuperAdminRequired()
	}
	return nil
}

// WithPasswordPolicy attaches a full dynamic password policy reader (length + complexity).
func (s *Service) WithPasswordPolicy(fn func(ctx context.Context) (security.PasswordPolicy, error)) *Service {
	s.passwordPolicyFn = fn
	return s
}

func (s *Service) validatePasswordMinLength(ctx context.Context, field, password string) error {
	pol := security.PasswordPolicy{MinLength: security.MinPasswordLength}
	if s.passwordPolicyFn != nil {
		configured, err := s.passwordPolicyFn(ctx)
		if err != nil {
			return err
		}
		pol = configured
	}
	if appErr := security.PasswordPolicyError(field, password, pol); appErr != nil {
		return appErr
	}
	return nil
}

// WithSessionRevokeHooks registers hooks called when an administrator revokes a user's sessions.
func (s *Service) WithSessionRevokeHooks(hooks ...SessionRevokeHook) *Service {
	for _, h := range hooks {
		if h != nil {
			s.sessionRevokeHooks = append(s.sessionRevokeHooks, h)
		}
	}
	return s
}

// WithAvatarDeleteHook registers a best-effort cleanup hook for a deleted user's avatar file.
func (s *Service) WithAvatarDeleteHook(hook AvatarDeleteHook) *Service {
	s.avatarDeleteHook = hook
	return s
}

// List returns paginated users.
//
//nolint:gocritic // ListQuery mirrors the validated HTTP/MCP request contract; keep it by value for adapter compatibility.
func (s *Service) List(ctx context.Context, query ListQuery) (ListResponse, error) {
	page, pageSize, _ := database.NormalizePagination(query.Page, query.PageSize)

	sort := strings.ToLower(strings.TrimSpace(query.Sort))
	order := strings.ToLower(strings.TrimSpace(query.Order))
	items, total, err := s.repo.List(ctx, strings.TrimSpace(query.Search), strings.TrimSpace(query.Status), sort, order, page, pageSize)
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
	if err := s.validatePasswordMinLength(ctx, "password", req.Password); err != nil {
		return DTO{}, err
	}
	status := req.Status
	if status == "" {
		status = StatusActive
	}

	hash, err := security.HashPasswordContext(ctx, req.Password)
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
		PasswordHash: &hash,
		DisplayName:  strings.TrimSpace(req.DisplayName),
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

// Update updates an existing user. Disabling the caller's own account is rejected
// so an administrator cannot lock themselves out.
func (s *Service) Update(ctx context.Context, actorID, id uuid.UUID, req UpdateRequest) (DTO, error) {
	if actorID != uuid.Nil && actorID == id && req.Status == StatusDisabled {
		return DTO{}, errSelfOperation()
	}
	existing, err := s.repo.GetByID(ctx, id)
	if err != nil {
		if isAppErrCode(err, apperr.CodeNotFound) {
			return DTO{}, errNotFound()
		}
		return DTO{}, err
	}
	if guardErr := s.ensureCanManageTarget(ctx, actorID, existing.RoleCodes); guardErr != nil {
		return DTO{}, guardErr
	}

	displayName := existing.DisplayName
	if req.DisplayName != nil {
		trimmed := strings.TrimSpace(*req.DisplayName)
		if trimmed == "" {
			return DTO{}, apperr.ValidationFailed([]apperr.FieldDetail{{Field: "display_name", Tag: "required"}})
		}
		displayName = trimmed
	}

	u, err := s.repo.Update(ctx, userdb.UpdateUserParams{
		ID:          id,
		DisplayName: displayName,
		Status:      req.Status,
	})
	if err != nil {
		return DTO{}, err
	}
	return toUpdateDTO(&u), nil
}

// ResetPassword replaces a user's password hash and revokes active refresh sessions.
func (s *Service) ResetPassword(ctx context.Context, actorID, id uuid.UUID, req ResetPasswordRequest) error {
	if actorID != uuid.Nil && actorID == id {
		return errSelfOperation()
	}
	if err := s.validatePasswordMinLength(ctx, "new_password", req.NewPassword); err != nil {
		return err
	}
	existing, err := s.repo.GetByID(ctx, id)
	if err != nil {
		if isAppErrCode(err, apperr.CodeNotFound) {
			return errNotFound()
		}
		return err
	}
	if guardErr := s.ensureCanManageTarget(ctx, actorID, existing.RoleCodes); guardErr != nil {
		return guardErr
	}

	hash, err := security.HashPasswordContext(ctx, req.NewPassword)
	if err != nil {
		return apperr.Internal(err)
	}

	n, err := s.repo.UpdatePassword(ctx, id, hash)
	if err != nil {
		return err
	}
	if n == 0 {
		return errNotFound()
	}

	return nil
}

// RevokeSessions revokes all active login sessions for user id via registered hooks.
func (s *Service) RevokeSessions(ctx context.Context, actorID, id uuid.UUID) error {
	if actorID != uuid.Nil && actorID == id {
		return errSelfOperation()
	}
	existing, err := s.repo.GetByID(ctx, id)
	if err != nil {
		if isAppErrCode(err, apperr.CodeNotFound) {
			return errNotFound()
		}
		return err
	}
	if guardErr := s.ensureCanManageTarget(ctx, actorID, existing.RoleCodes); guardErr != nil {
		return guardErr
	}
	for _, hook := range s.sessionRevokeHooks {
		if hookErr := hook(ctx, id); hookErr != nil {
			return hookErr
		}
	}
	return nil
}

// Delete removes a user and soft-deletes their avatar file if present.
func (s *Service) Delete(ctx context.Context, actorID, id uuid.UUID) error {
	if actorID != uuid.Nil && actorID == id {
		return errSelfOperation()
	}
	if s.isSuperAdminFn != nil && actorID != uuid.Nil {
		existing, getErr := s.repo.GetByID(ctx, id)
		if getErr != nil {
			if isAppErrCode(getErr, apperr.CodeNotFound) {
				return errNotFound()
			}
			return getErr
		}
		if err := s.ensureCanManageTarget(ctx, actorID, existing.RoleCodes); err != nil {
			return err
		}
	}
	avatarID, deleted, err := s.repo.DeleteReturningAvatar(ctx, id)
	if err != nil {
		return err
	}
	if !deleted {
		return errNotFound()
	}
	if s.avatarDeleteHook != nil && avatarID != nil && *avatarID != uuid.Nil {
		s.avatarDeleteHook(context.WithoutCancel(ctx), *avatarID)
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
func (s *Service) SetRoles(ctx context.Context, actorID, id uuid.UUID, roleIDs []uuid.UUID) error {
	if actorID != uuid.Nil && actorID == id {
		return errSelfOperation()
	}
	existing, err := s.repo.GetByID(ctx, id)
	if err != nil {
		if isAppErrCode(err, apperr.CodeNotFound) {
			return errNotFound()
		}
		return err
	}
	if guardErr := s.ensureCanManageTarget(ctx, actorID, existing.RoleCodes); guardErr != nil {
		return guardErr
	}
	if err := s.ensureCanAssignRoles(ctx, actorID, roleIDs); err != nil {
		return err
	}
	return s.repo.SetRoles(ctx, id, roleIDs)
}
