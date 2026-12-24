package auth

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/auth/internal/authdb"
	"tianshu/server/internal/modules/auth/oauthp"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/config"
	"tianshu/server/internal/platform/periodic"
	"tianshu/server/internal/platform/security"
)

// Store defines the narrow persistence contract required by Service.
type Store interface {
	CreateUserWithRefreshToken(
		ctx context.Context,
		userParams *authdb.CreateUserParams,
		tokenParams *authdb.CreateRefreshTokenParams,
	) (authdb.User, error)
	CreateUserWithIdentityAndRefreshToken(
		ctx context.Context,
		userParams *authdb.CreateUserParams,
		identityParams *authdb.CreateUserIdentityParams,
		tokenParams *authdb.CreateRefreshTokenParams,
	) (authdb.User, error)
	GetUserByOAuthIdentity(ctx context.Context, provider, providerUserID string) (authdb.User, error)
	GetUserByEmailLower(ctx context.Context, email string) (authdb.User, error)
	GetUserByID(ctx context.Context, id uuid.UUID) (authdb.User, error)
	UpdateUserDisplayName(ctx context.Context, id uuid.UUID, displayName string) (authdb.User, error)
	UpdateUserAvatar(ctx context.Context, id uuid.UUID, avatarFileID *uuid.UUID) (authdb.User, *uuid.UUID, error)
	UpdateUserPasswordAndRevokeTokens(ctx context.Context, id uuid.UUID, passwordHash string) error
	userResponseStore
	CreateSuperAdmin(ctx context.Context, userParams *authdb.CreateUserParams) (authdb.User, error)
	CreateRefreshToken(ctx context.Context, params *authdb.CreateRefreshTokenParams) error
	RevokeRefreshTokenFamilyByHash(ctx context.Context, tokenHash string) error
	RevokeRefreshTokensByUser(ctx context.Context, userID uuid.UUID) error
	ListActiveRefreshTokensByUser(ctx context.Context, userID uuid.UUID) ([]authdb.ListActiveRefreshTokensByUserRow, error)
	GetActiveRefreshTokenFamilyByHash(ctx context.Context, userID uuid.UUID, tokenHash string) (uuid.UUID, error)
	RevokeRefreshTokenFamilyByUser(ctx context.Context, familyID, userID uuid.UUID) (int64, error)
	RevokeOtherRefreshTokensByUser(ctx context.Context, userID, keepFamilyID uuid.UUID) error
	RotateRefreshToken(
		ctx context.Context,
		oldHash string,
		newID uuid.UUID,
		newHash string,
		newExpiresAt time.Time,
		meta SessionMetadata,
		prepare func(*authdb.User, userResponseStore) error,
	) (RotateOutcome, error)
	DeleteExpiredRefreshTokens(ctx context.Context) (int64, error)
	IsSystemSetupComplete(ctx context.Context) (bool, error)
	GetAuthzCacheVersion(ctx context.Context) (int64, error)
	IsUserActive(ctx context.Context, userID uuid.UUID) (bool, error)
	IsLoginGuardLocked(ctx context.Context, keyHash string) (bool, error)
	RecordLoginGuardFailure(ctx context.Context, keyHash string, policy LoginGuardPolicy, staleTTL time.Duration) error
	ResetLoginGuardFailures(ctx context.Context, keyHash string) error
	DeleteStaleLoginGuardFailures(ctx context.Context, cutoff time.Time) (int64, error)
}

// PolicyReader supplies dynamic runtime security and feature settings to auth.
type PolicyReader interface {
	RegistrationEnabled(ctx context.Context) (bool, error)
	PasswordMinLength(ctx context.Context) (int, error)
	PasswordPolicy(ctx context.Context) (security.PasswordPolicy, error)
	AllowedEmailDomains(ctx context.Context) ([]string, error)
	LoginGuardPolicy(ctx context.Context) LoginGuardPolicy
	RefreshTokenTTL(ctx context.Context) time.Duration
	SessionTTLDisplay(ctx context.Context) string
}

// AvatarManager abstracts avatar file persistence without coupling auth to storage internals.
type AvatarManager interface {
	UploadAvatar(ctx context.Context, userID uuid.UUID, filename string, r io.Reader) (uuid.UUID, error)
	MaxAvatarBytes(ctx context.Context) int64
	SoftDeleteAvatar(ctx context.Context, fileID uuid.UUID)
}

// RefreshReuseNotifier receives best-effort callbacks when refresh token reuse triggers family revocation.
type RefreshReuseNotifier interface {
	NotifyRefreshTokenReuse(ctx context.Context, userID uuid.UUID, clientIP, userAgent string)
}

// Service orchestrates authentication workflows, token rotation, and user profile updates.
type Service struct {
	repo          Store
	jwt           *security.JWTManager
	cfg           config.AuthConfig
	log           *slog.Logger
	policy        PolicyReader
	avatar        AvatarManager
	reuseNotifier RefreshReuseNotifier
	permCache     *permissionCache
	loginGuard    *loginGuard
}

// WithRefreshReuseNotifier attaches an optional security alert hook for refresh token reuse events.
func (s *Service) WithRefreshReuseNotifier(notifier RefreshReuseNotifier) *Service {
	s.reuseNotifier = notifier
	return s
}

// WithAvatarManager attaches an optional avatar storage adapter to auth.Service.
func (s *Service) WithAvatarManager(mgr AvatarManager) *Service {
	s.avatar = mgr
	return s
}

// MaxAvatarBytes returns the maximum allowed avatar file size, or 0 if avatar uploads are disabled.
func (s *Service) MaxAvatarBytes(ctx context.Context) int64 {
	if s.avatar == nil {
		return 0
	}
	return s.avatar.MaxAvatarBytes(ctx)
}

// NewService constructs an auth Service.
func NewService(repo Store, jwtMgr *security.JWTManager, cfg config.AuthConfig, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{
		repo:       repo,
		jwt:        jwtMgr,
		cfg:        cfg,
		log:        log,
		permCache:  newPermissionCache(),
		loginGuard: newLoginGuard(repo),
	}
}

// WithPolicyReader attaches a runtime policy source backed by sysconfig.
func (s *Service) WithPolicyReader(policy PolicyReader) *Service {
	s.policy = policy
	return s
}

func (s *Service) passwordPolicy(ctx context.Context) (security.PasswordPolicy, error) {
	if s.policy == nil {
		return security.PasswordPolicy{MinLength: security.MinPasswordLength}, nil
	}
	pol, err := s.policy.PasswordPolicy(ctx)
	if err != nil {
		return security.PasswordPolicy{}, err
	}
	pol.MinLength = security.ClampPasswordMinLength(pol.MinLength)
	return pol, nil
}

func (s *Service) validatePasswordMinLength(ctx context.Context, field, password string) error {
	pol, err := s.passwordPolicy(ctx)
	if err != nil {
		return err
	}
	if appErr := security.PasswordPolicyError(field, password, pol); appErr != nil {
		return appErr
	}
	return nil
}

func (s *Service) validateAllowedEmailDomain(ctx context.Context, email string) error {
	if s.policy == nil {
		return nil
	}
	domains, err := s.policy.AllowedEmailDomains(ctx)
	if err != nil {
		return err
	}
	if !security.IsEmailDomainAllowed(email, domains) {
		return errEmailDomainNotAllowed()
	}
	return nil
}

func (s *Service) applyLoginGuardPolicy(ctx context.Context) {
	if s.policy == nil {
		return
	}
	s.loginGuard.ApplyPolicy(s.policy.LoginGuardPolicy(ctx))
}

func (s *Service) effectiveRefreshTokenTTL(ctx context.Context) time.Duration {
	if s.policy != nil {
		if ttl := s.policy.RefreshTokenTTL(ctx); ttl > 0 {
			return ttl
		}
	}
	return s.cfg.RefreshTokenTTL
}

// Register creates a standard user account and opens an authenticated session.
func (s *Service) Register(ctx context.Context, req RegisterRequest, meta SessionMetadata) (SessionResult, error) {
	if s.policy != nil {
		enabled, err := s.policy.RegistrationEnabled(ctx)
		if err != nil {
			return SessionResult{}, err
		}
		if !enabled {
			return SessionResult{}, errRegistrationDisabled()
		}
	}
	if err := s.validatePasswordMinLength(ctx, "password", req.Password); err != nil {
		return SessionResult{}, err
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if err := s.validateAllowedEmailDomain(ctx, email); err != nil {
		return SessionResult{}, err
	}
	displayName := strings.TrimSpace(req.DisplayName)
	if displayName == "" {
		return SessionResult{}, errDisplayNameRequired()
	}

	passwordHash, err := security.HashPasswordContext(ctx, req.Password)
	if err != nil {
		return SessionResult{}, apperr.Internal(err)
	}

	userID, err := security.NewID()
	if err != nil {
		return SessionResult{}, apperr.Internal(err)
	}
	tokenID, err := security.NewID()
	if err != nil {
		return SessionResult{}, apperr.Internal(err)
	}
	familyID, err := security.NewID()
	if err != nil {
		return SessionResult{}, apperr.Internal(err)
	}
	rawRefresh, err := security.GenerateRefreshToken()
	if err != nil {
		return SessionResult{}, apperr.Internal(err)
	}

	now := time.Now().UTC()
	refreshTTL := s.effectiveRefreshTokenTTL(ctx)
	user, err := s.repo.CreateUserWithRefreshToken(
		ctx,
		&authdb.CreateUserParams{
			ID:           userID,
			Email:        email,
			PasswordHash: &passwordHash,
			DisplayName:  displayName,
		},
		&authdb.CreateRefreshTokenParams{
			ID:        tokenID,
			UserID:    userID,
			FamilyID:  familyID,
			TokenHash: security.HashToken(rawRefresh),
			ExpiresAt: now.Add(refreshTTL),
			UserAgent: meta.UserAgent,
			IpAddress: meta.IPAddress,
		},
	)
	if err != nil {
		return SessionResult{}, err
	}

	userResp, err := s.buildUserResponse(ctx, &user)
	if err != nil {
		return SessionResult{}, err
	}

	accessToken, err := s.jwt.IssueAccessToken(user.ID, userResp.Role, now)
	if err != nil {
		return SessionResult{}, apperr.Internal(err)
	}

	return SessionResult{
		Response: Response{
			AccessToken: accessToken,
			ExpiresIn:   int64(s.cfg.AccessTokenTTL.Seconds()),
			User:        userResp,
		},
		RefreshToken: rawRefresh,
		RefreshTTL:   refreshTTL,
	}, nil
}

func (s *Service) recordLoginFailure(ctx context.Context, email, clientIP string) error {
	if err := s.loginGuard.RecordFailureContext(ctx, email, clientIP); err != nil {
		return apperr.Internal(err)
	}
	return errInvalidCredentials()
}

// Login validates credentials and issues a new access token plus refresh token family.
func (s *Service) Login(ctx context.Context, req LoginRequest, meta SessionMetadata) (SessionResult, error) {
	s.applyLoginGuardPolicy(ctx)
	email := strings.ToLower(strings.TrimSpace(req.Email))
	allowed, guardErr := s.loginGuard.AllowContext(ctx, email, meta.IPAddress)
	if guardErr != nil {
		return SessionResult{}, apperr.Internal(guardErr)
	}
	if !allowed {
		return SessionResult{}, apperr.RateLimited()
	}

	user, err := s.repo.GetUserByEmailLower(ctx, email)
	if err != nil {
		var appErr *apperr.AppError
		if errors.As(err, &appErr) && appErr.Code == apperr.CodeNotFound {
			// Equalize timing with the existing-account path: unknown emails still
			// pay for one argon2id verification before returning invalid credentials.
			security.VerifyDummyPasswordContext(ctx, req.Password)
			return SessionResult{}, s.recordLoginFailure(ctx, email, meta.IPAddress)
		}
		return SessionResult{}, err
	}

	if user.PasswordHash == nil || *user.PasswordHash == "" {
		// OAuth-only accounts have no local password; pay for one dummy argon2id check
		// and record a failure so timing and brute-force lockout match normal accounts.
		security.VerifyDummyPasswordContext(ctx, req.Password)
		return SessionResult{}, s.recordLoginFailure(ctx, email, meta.IPAddress)
	}

	valid, err := security.VerifyPasswordContext(ctx, req.Password, *user.PasswordHash)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return SessionResult{}, apperr.Internal(err)
		}
		return SessionResult{}, s.recordLoginFailure(ctx, email, meta.IPAddress)
	}
	if !valid {
		return SessionResult{}, s.recordLoginFailure(ctx, email, meta.IPAddress)
	}
	if user.Status != "active" {
		return SessionResult{}, s.recordLoginFailure(ctx, email, meta.IPAddress)
	}
	if resetErr := s.loginGuard.ResetContext(ctx, email, meta.IPAddress); resetErr != nil {
		s.log.WarnContext(ctx, "login failure guard reset failed", slog.Any("error", resetErr))
	}

	tokenID, err := security.NewID()
	if err != nil {
		return SessionResult{}, apperr.Internal(err)
	}
	familyID, err := security.NewID()
	if err != nil {
		return SessionResult{}, apperr.Internal(err)
	}
	rawRefresh, err := security.GenerateRefreshToken()
	if err != nil {
		return SessionResult{}, apperr.Internal(err)
	}

	now := time.Now().UTC()
	refreshTTL := s.effectiveRefreshTokenTTL(ctx)
	if createErr := s.repo.CreateRefreshToken(ctx, &authdb.CreateRefreshTokenParams{
		ID:        tokenID,
		UserID:    user.ID,
		FamilyID:  familyID,
		TokenHash: security.HashToken(rawRefresh),
		ExpiresAt: now.Add(refreshTTL),
		UserAgent: meta.UserAgent,
		IpAddress: meta.IPAddress,
	}); createErr != nil {
		return SessionResult{}, createErr
	}

	userResp, err := s.buildUserResponse(ctx, &user)
	if err != nil {
		return SessionResult{}, err
	}

	accessToken, err := s.jwt.IssueAccessToken(user.ID, userResp.Role, now)
	if err != nil {
		return SessionResult{}, apperr.Internal(err)
	}

	return SessionResult{
		Response: Response{
			AccessToken: accessToken,
			ExpiresIn:   int64(s.cfg.AccessTokenTTL.Seconds()),
			User:        userResp,
		},
		RefreshToken: rawRefresh,
		RefreshTTL:   refreshTTL,
	}, nil
}

// Refresh rotates an active refresh token and rejects reused or expired tokens.
func (s *Service) Refresh(ctx context.Context, rawRefresh string, meta SessionMetadata) (SessionResult, error) {
	if strings.TrimSpace(rawRefresh) == "" {
		return SessionResult{}, errRefreshInvalid()
	}

	newTokenID, err := security.NewID()
	if err != nil {
		return SessionResult{}, apperr.Internal(err)
	}
	newRawRefresh, err := security.GenerateRefreshToken()
	if err != nil {
		return SessionResult{}, apperr.Internal(err)
	}

	now := time.Now().UTC()
	refreshTTL := s.effectiveRefreshTokenTTL(ctx)
	ttlDisplay := s.sessionTTLDisplay(ctx)
	var response Response
	outcome, err := s.repo.RotateRefreshToken(
		ctx,
		security.HashToken(rawRefresh),
		newTokenID,
		security.HashToken(newRawRefresh),
		now.Add(refreshTTL),
		meta,
		func(user *authdb.User, store userResponseStore) error {
			userResp, buildErr := buildUserResponse(ctx, store, user, ttlDisplay)
			if buildErr != nil {
				return buildErr
			}
			accessToken, issueErr := s.jwt.IssueAccessToken(user.ID, userResp.Role, now)
			if issueErr != nil {
				return apperr.Internal(issueErr)
			}
			response = Response{
				AccessToken: accessToken,
				ExpiresIn:   int64(s.cfg.AccessTokenTTL.Seconds()),
				User:        userResp,
			}
			return nil
		},
	)
	if err != nil {
		return SessionResult{}, err
	}
	if outcome.Stale {
		// A concurrent request already rotated this token within the grace window;
		// the family stays intact and the client should retry with the newer cookie.
		s.log.DebugContext(ctx, "refresh token replay within grace window treated as stale")
		return SessionResult{}, errRefreshStale()
	}
	if outcome.ReuseDetected {
		s.log.WarnContext(ctx, "refresh token reuse detected; token family revoked")
		if s.reuseNotifier != nil && outcome.UserID != uuid.Nil {
			s.reuseNotifier.NotifyRefreshTokenReuse(ctx, outcome.UserID, meta.IPAddress, meta.UserAgent)
		}
		return SessionResult{}, errRefreshReused()
	}
	if outcome.Expired {
		return SessionResult{}, errRefreshInvalid()
	}

	return SessionResult{
		Response:     response,
		RefreshToken: newRawRefresh,
		RefreshTTL:   refreshTTL,
	}, nil
}

// Logout revokes the session family identified by the supplied refresh token.
func (s *Service) Logout(ctx context.Context, rawRefresh string) error {
	if strings.TrimSpace(rawRefresh) == "" {
		return nil
	}
	return s.repo.RevokeRefreshTokenFamilyByHash(ctx, security.HashToken(rawRefresh))
}

// RevokeUserSessions revokes every active refresh token belonging to userID.
func (s *Service) RevokeUserSessions(ctx context.Context, userID uuid.UUID) error {
	return s.repo.RevokeRefreshTokensByUser(ctx, userID)
}

// ListSessions returns active login sessions for userID, marking the session matching
// rawRefresh (if any) with IsCurrent=true.
func (s *Service) ListSessions(ctx context.Context, userID uuid.UUID, rawRefresh string) ([]ActiveSessionResponse, error) {
	currentFamilyID := uuid.Nil
	if strings.TrimSpace(rawRefresh) != "" {
		fid, err := s.repo.GetActiveRefreshTokenFamilyByHash(ctx, userID, security.HashToken(rawRefresh))
		if err != nil {
			return nil, err
		}
		currentFamilyID = fid
	}

	rows, err := s.repo.ListActiveRefreshTokensByUser(ctx, userID)
	if err != nil {
		return nil, err
	}

	sessions := make([]ActiveSessionResponse, 0, len(rows))
	seenFamilies := make(map[uuid.UUID]struct{}, len(rows))
	for i := range rows {
		row := &rows[i]
		if _, exists := seenFamilies[row.FamilyID]; exists {
			continue
		}
		seenFamilies[row.FamilyID] = struct{}{}
		sessions = append(sessions, ActiveSessionResponse{
			ID:        row.FamilyID,
			UserAgent: row.UserAgent,
			IPAddress: row.IpAddress,
			IsCurrent: currentFamilyID != uuid.Nil && row.FamilyID == currentFamilyID,
			CreatedAt: row.CreatedAt.UTC(),
			ExpiresAt: row.ExpiresAt.UTC(),
		})
	}
	return sessions, nil
}

// RevokeSession revokes a single active session (by familyID) belonging to userID.
// Returns true when the revoked session matches the caller's rawRefresh cookie.
func (s *Service) RevokeSession(ctx context.Context, userID, familyID uuid.UUID, rawRefresh string) (bool, error) {
	revokedCurrent := false
	if strings.TrimSpace(rawRefresh) != "" {
		currentFamilyID, err := s.repo.GetActiveRefreshTokenFamilyByHash(ctx, userID, security.HashToken(rawRefresh))
		if err != nil {
			return false, err
		}
		revokedCurrent = currentFamilyID != uuid.Nil && currentFamilyID == familyID
	}

	n, err := s.repo.RevokeRefreshTokenFamilyByUser(ctx, familyID, userID)
	if err != nil {
		return false, err
	}
	if n == 0 {
		return false, errSessionNotFound()
	}
	return revokedCurrent, nil
}

// RevokeOtherSessions revokes every active session for userID except the one matching rawRefresh.
func (s *Service) RevokeOtherSessions(ctx context.Context, userID uuid.UUID, rawRefresh string) error {
	if strings.TrimSpace(rawRefresh) == "" {
		return errRefreshInvalid()
	}
	currentFamilyID, err := s.repo.GetActiveRefreshTokenFamilyByHash(ctx, userID, security.HashToken(rawRefresh))
	if err != nil {
		return err
	}
	if currentFamilyID == uuid.Nil {
		return errRefreshInvalid()
	}
	return s.repo.RevokeOtherRefreshTokensByUser(ctx, userID, currentFamilyID)
}

// GetMe returns the authenticated user's profile, roles, permissions, and menu tree.
func (s *Service) GetMe(ctx context.Context, userID uuid.UUID) (UserResponse, error) {
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return UserResponse{}, err
	}
	if user.Status != "active" {
		return UserResponse{}, errTokenInvalid()
	}
	return s.buildUserResponse(ctx, &user)
}

type userResponseStore interface {
	ListUserRoleCodes(ctx context.Context, userID uuid.UUID) ([]string, error)
	ListUserPermissions(ctx context.Context, userID uuid.UUID) ([]authdb.ListUserPermissionsRow, error)
	ListAllActivePermissions(ctx context.Context) ([]authdb.ListAllActivePermissionsRow, error)
}

func (s *Service) sessionTTLDisplay(ctx context.Context) string {
	if s.policy == nil {
		return ""
	}
	return s.policy.SessionTTLDisplay(ctx)
}

func (s *Service) buildUserResponse(ctx context.Context, user *authdb.User) (UserResponse, error) {
	return buildUserResponse(ctx, s.repo, user, s.sessionTTLDisplay(ctx))
}

func buildUserResponse(ctx context.Context, store userResponseStore, user *authdb.User, ttlDisplay string) (UserResponse, error) {
	resp := toUserResponse(user)

	roles, err := store.ListUserRoleCodes(ctx, user.ID)
	if err != nil {
		return UserResponse{}, err
	}
	resp.Roles = roles
	resp.Role = derivePrimaryRole(roles)

	isSuperAdmin := false
	for _, rc := range roles {
		if rc == "super_admin" {
			isSuperAdmin = true
			break
		}
	}

	var perms []authdb.ListUserPermissionsRow
	if isSuperAdmin {
		all, listErr := store.ListAllActivePermissions(ctx)
		if listErr != nil {
			return UserResponse{}, listErr
		}
		perms = make([]authdb.ListUserPermissionsRow, len(all))
		for i := range all {
			perms[i] = authdb.ListUserPermissionsRow(all[i])
		}
	} else {
		perms, err = store.ListUserPermissions(ctx, user.ID)
		if err != nil {
			return UserResponse{}, err
		}
	}

	permCodes := make([]string, 0, len(perms))
	menuNodes := make(map[uuid.UUID]*MenuNode)
	var menuOrder []uuid.UUID
	for i := range perms {
		p := &perms[i]
		permCodes = append(permCodes, p.Code)
		if p.Type == "menu" {
			menuNodes[p.ID] = &MenuNode{
				ID:        p.ID,
				ParentID:  p.ParentID,
				Code:      p.Code,
				Name:      p.Name,
				Path:      p.Path,
				Icon:      p.Icon,
				SortOrder: p.SortOrder,
				Children:  []*MenuNode{},
			}
			menuOrder = append(menuOrder, p.ID)
		}
	}

	menus := make([]*MenuNode, 0)
	for _, id := range menuOrder {
		node := menuNodes[id]
		if node.ParentID != nil {
			if parent, ok := menuNodes[*node.ParentID]; ok {
				parent.Children = append(parent.Children, node)
				continue
			}
		}
		menus = append(menus, node)
	}

	resp.Permissions = permCodes
	resp.Menus = menus
	resp.SessionTTLDisplay = ttlDisplay
	return resp, nil
}

// IsSuperAdmin reports whether userID is active and holds the super_admin role.
func (s *Service) IsSuperAdmin(ctx context.Context, userID uuid.UUID) (bool, error) {
	set, err := s.permissionSet(ctx, userID)
	if err != nil {
		return false, err
	}
	return set.active && set.isSuperAdmin, nil
}

// IsUserActive reports whether userID is active using the cached authorization snapshot.
func (s *Service) IsUserActive(ctx context.Context, userID uuid.UUID) (bool, error) {
	set, err := s.permissionSet(ctx, userID)
	if err != nil {
		return false, err
	}
	return set.active, nil
}

// HasAnyPermission checks whether an active user holds at least one permission code
// using a single authorization snapshot lookup.
func (s *Service) HasAnyPermission(ctx context.Context, userID uuid.UUID, codes ...string) (bool, error) {
	set, err := s.permissionSet(ctx, userID)
	if err != nil {
		return false, err
	}
	if !set.active {
		return false, nil
	}
	if set.isSuperAdmin {
		return true, nil
	}
	for _, code := range codes {
		if _, ok := set.codes[code]; ok {
			return true, nil
		}
	}
	return false, nil
}

// HasPermission checks whether an active user holds the given permission code (super_admin bypasses).
func (s *Service) HasPermission(ctx context.Context, userID uuid.UUID, code string) (bool, error) {
	set, err := s.permissionSet(ctx, userID)
	if err != nil {
		return false, err
	}
	if !set.active {
		return false, nil
	}
	if set.isSuperAdmin {
		return true, nil
	}
	_, ok := set.codes[code]
	return ok, nil
}

// ListUserPermissionCodes returns all permission codes held by userID (or ["*"] for super_admin).
func (s *Service) ListUserPermissionCodes(ctx context.Context, userID uuid.UUID) ([]string, error) {
	set, err := s.permissionSet(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !set.active {
		return []string{}, nil
	}
	if set.isSuperAdmin {
		return []string{"*"}, nil
	}
	codes := make([]string, 0, len(set.codes))
	for code := range set.codes {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	return codes, nil
}

// GetSetupStatus reports whether the initial super_admin setup has completed.
func (s *Service) GetSetupStatus(ctx context.Context) (SetupStatusResponse, error) {
	completed, err := s.repo.IsSystemSetupComplete(ctx)
	if err != nil {
		return SetupStatusResponse{}, err
	}
	return SetupStatusResponse{Initialized: completed}, nil
}

// Setup creates the initial super_admin account once per database lifetime.
func (s *Service) Setup(ctx context.Context, req SetupRequest) (UserResponse, error) {
	completed, err := s.repo.IsSystemSetupComplete(ctx)
	if err != nil {
		return UserResponse{}, err
	}
	if completed {
		return UserResponse{}, apperr.Conflict(apperr.CodeConflict, "system is already initialized")
	}

	hash, err := security.HashPasswordContext(ctx, req.Password)
	if err != nil {
		return UserResponse{}, apperr.Internal(err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return UserResponse{}, apperr.Internal(err)
	}

	u, err := s.repo.CreateSuperAdmin(ctx, &authdb.CreateUserParams{
		ID:           id,
		Email:        strings.ToLower(strings.TrimSpace(req.Email)),
		PasswordHash: &hash,
		DisplayName:  strings.TrimSpace(req.DisplayName),
	})
	if err != nil {
		if errors.Is(err, errSystemAlreadyInitialized) {
			return UserResponse{}, apperr.Conflict(apperr.CodeConflict, "system is already initialized")
		}
		var appErr *apperr.AppError
		if errors.As(err, &appErr) && appErr.Code == apperr.CodeConflict {
			return UserResponse{}, errEmailAlreadyExists()
		}
		return UserResponse{}, err
	}
	resp := toUserResponse(&u)
	resp.Role = "super_admin"
	return resp, nil
}

// derivePrimaryRole computes the single legacy role label from RBAC role codes
// so JWT claims and audit logs stay synchronized with user_roles.
func derivePrimaryRole(roles []string) string {
	if len(roles) == 0 {
		return RoleUser
	}
	for _, rc := range roles {
		if strings.EqualFold(rc, "super_admin") {
			return rc
		}
	}
	for _, rc := range roles {
		if strings.EqualFold(rc, RoleAdmin) {
			return rc
		}
	}
	sorted := make([]string, len(roles))
	copy(sorted, roles)
	sort.Strings(sorted)
	return sorted[0]
}

func (s *Service) requireActiveUser(ctx context.Context, userID uuid.UUID) error {
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if user.Status != "active" {
		return errTokenInvalid()
	}
	return nil
}

// UpdateMe updates the authenticated user's display name.
func (s *Service) UpdateMe(ctx context.Context, userID uuid.UUID, req UpdateMeRequest) (UserResponse, error) {
	displayName := strings.TrimSpace(req.DisplayName)
	if displayName == "" {
		return UserResponse{}, errDisplayNameRequired()
	}
	if err := s.requireActiveUser(ctx, userID); err != nil {
		return UserResponse{}, err
	}

	user, err := s.repo.UpdateUserDisplayName(ctx, userID, displayName)
	if err != nil {
		return UserResponse{}, err
	}
	return s.buildUserResponse(ctx, &user)
}

// UpdateAvatar uploads a validated avatar image, atomically replaces the user's
// avatar_file_id, and soft-deletes the genuinely superseded avatar file.
func (s *Service) UpdateAvatar(ctx context.Context, userID uuid.UUID, filename string, r io.Reader) (UserResponse, error) {
	if err := s.requireActiveUser(ctx, userID); err != nil {
		return UserResponse{}, err
	}
	if s.avatar == nil {
		return UserResponse{}, apperr.New(503, apperr.CodeServiceUnavailable, "avatar storage is not configured")
	}

	fileID, err := s.avatar.UploadAvatar(ctx, userID, filename, r)
	if err != nil {
		return UserResponse{}, err
	}

	updated, prevAvatarID, err := s.repo.UpdateUserAvatar(ctx, userID, &fileID)
	if err != nil {
		s.avatar.SoftDeleteAvatar(context.WithoutCancel(ctx), fileID)
		return UserResponse{}, err
	}
	if prevAvatarID != nil && *prevAvatarID != uuid.Nil && *prevAvatarID != fileID {
		s.avatar.SoftDeleteAvatar(context.WithoutCancel(ctx), *prevAvatarID)
	}
	return s.buildUserResponse(ctx, &updated)
}

// DeleteAvatar atomically clears the authenticated user's avatar and soft-deletes the old file.
func (s *Service) DeleteAvatar(ctx context.Context, userID uuid.UUID) (UserResponse, error) {
	if err := s.requireActiveUser(ctx, userID); err != nil {
		return UserResponse{}, err
	}
	updated, prevAvatarID, err := s.repo.UpdateUserAvatar(ctx, userID, nil)
	if err != nil {
		return UserResponse{}, err
	}
	if s.avatar != nil && prevAvatarID != nil && *prevAvatarID != uuid.Nil {
		s.avatar.SoftDeleteAvatar(context.WithoutCancel(ctx), *prevAvatarID)
	}
	return s.buildUserResponse(ctx, &updated)
}

// ChangePassword verifies current credentials, updates the user's password hash,
// and revokes all active refresh tokens so every session must re-authenticate.
func (s *Service) ChangePassword(ctx context.Context, userID uuid.UUID, req ChangePasswordRequest) error {
	if minErr := s.validatePasswordMinLength(ctx, "new_password", req.NewPassword); minErr != nil {
		return minErr
	}
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if user.Status != "active" {
		return errTokenInvalid()
	}

	if user.PasswordHash == nil || *user.PasswordHash == "" {
		return errInvalidCurrentPassword()
	}
	valid, err := security.VerifyPasswordContext(ctx, req.CurrentPassword, *user.PasswordHash)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return apperr.Internal(err)
		}
		return errInvalidCurrentPassword()
	}
	if !valid {
		return errInvalidCurrentPassword()
	}
	if req.NewPassword == req.CurrentPassword {
		return errPasswordUnchanged()
	}

	hash, err := security.HashPasswordContext(ctx, req.NewPassword)
	if err != nil {
		return apperr.Internal(err)
	}
	return s.repo.UpdateUserPasswordAndRevokeTokens(ctx, userID, hash)
}

// CompleteOAuthLogin signs in an existing user linked to identity, or creates a new
// passwordless standard user when registration is enabled and email is verified.
// Unlinked emails matching an existing local account are rejected to prevent account takeover.
func (s *Service) CompleteOAuthLogin(ctx context.Context, identity oauthp.Identity, meta SessionMetadata) (SessionResult, error) {
	provider := strings.ToLower(strings.TrimSpace(identity.Provider))
	subject := strings.TrimSpace(identity.Subject)
	if provider == "" || subject == "" {
		return SessionResult{}, errOAuthFailed(errors.New("oauth identity missing provider or subject"))
	}

	user, err := s.repo.GetUserByOAuthIdentity(ctx, provider, subject)
	if err == nil {
		if user.Status != "active" {
			return SessionResult{}, errInvalidCredentials()
		}
		return s.issueSession(ctx, &user, meta)
	}
	if appErr, ok := apperr.As(err); !ok || appErr.Code != apperr.CodeNotFound {
		return SessionResult{}, err
	}

	// Reject first-time OAuth account creation before initial super_admin setup completes.
	completed, err := s.repo.IsSystemSetupComplete(ctx)
	if err != nil {
		return SessionResult{}, err
	}
	if !completed {
		return SessionResult{}, errOAuthNotInitialized()
	}

	if s.policy != nil {
		enabled, policyErr := s.policy.RegistrationEnabled(ctx)
		if policyErr != nil {
			return SessionResult{}, policyErr
		}
		if !enabled {
			return SessionResult{}, errRegistrationDisabled()
		}
	}

	email := oauthp.SanitizeEmail(identity.Email)
	if email == "" {
		return SessionResult{}, errOAuthEmailRequired()
	}
	if !identity.EmailVerified {
		return SessionResult{}, errOAuthEmailUnverified()
	}

	if _, lookupErr := s.repo.GetUserByEmailLower(ctx, email); lookupErr == nil {
		return SessionResult{}, errOAuthAccountExists()
	} else if appErr, ok := apperr.As(lookupErr); !ok || appErr.Code != apperr.CodeNotFound {
		return SessionResult{}, lookupErr
	}
	if domainErr := s.validateAllowedEmailDomain(ctx, email); domainErr != nil {
		return SessionResult{}, domainErr
	}

	displayName := strings.TrimSpace(identity.DisplayName)
	if displayName == "" {
		displayName = email
	}
	userID, err := security.NewID()
	if err != nil {
		return SessionResult{}, apperr.Internal(err)
	}
	identityID, err := security.NewID()
	if err != nil {
		return SessionResult{}, apperr.Internal(err)
	}
	tokenID, err := security.NewID()
	if err != nil {
		return SessionResult{}, apperr.Internal(err)
	}
	familyID, err := security.NewID()
	if err != nil {
		return SessionResult{}, apperr.Internal(err)
	}
	rawRefresh, err := security.GenerateRefreshToken()
	if err != nil {
		return SessionResult{}, apperr.Internal(err)
	}

	now := time.Now().UTC()
	refreshTTL := s.effectiveRefreshTokenTTL(ctx)
	created, err := s.repo.CreateUserWithIdentityAndRefreshToken(
		ctx,
		&authdb.CreateUserParams{
			ID:           userID,
			Email:        email,
			PasswordHash: nil,
			DisplayName:  displayName,
		},
		&authdb.CreateUserIdentityParams{
			ID:             identityID,
			UserID:         userID,
			Provider:       provider,
			ProviderUserID: subject,
			Email:          email,
		},
		&authdb.CreateRefreshTokenParams{
			ID:        tokenID,
			UserID:    userID,
			FamilyID:  familyID,
			TokenHash: security.HashToken(rawRefresh),
			ExpiresAt: now.Add(refreshTTL),
			UserAgent: meta.UserAgent,
			IpAddress: meta.IPAddress,
		},
	)
	if err != nil {
		return SessionResult{}, err
	}

	return s.buildSessionResult(ctx, &created, rawRefresh, now, refreshTTL)
}

func (s *Service) issueSession(ctx context.Context, user *authdb.User, meta SessionMetadata) (SessionResult, error) {
	tokenID, err := security.NewID()
	if err != nil {
		return SessionResult{}, apperr.Internal(err)
	}
	familyID, err := security.NewID()
	if err != nil {
		return SessionResult{}, apperr.Internal(err)
	}
	rawRefresh, err := security.GenerateRefreshToken()
	if err != nil {
		return SessionResult{}, apperr.Internal(err)
	}

	now := time.Now().UTC()
	refreshTTL := s.effectiveRefreshTokenTTL(ctx)
	if createErr := s.repo.CreateRefreshToken(ctx, &authdb.CreateRefreshTokenParams{
		ID:        tokenID,
		UserID:    user.ID,
		FamilyID:  familyID,
		TokenHash: security.HashToken(rawRefresh),
		ExpiresAt: now.Add(refreshTTL),
		UserAgent: meta.UserAgent,
		IpAddress: meta.IPAddress,
	}); createErr != nil {
		return SessionResult{}, createErr
	}

	return s.buildSessionResult(ctx, user, rawRefresh, now, refreshTTL)
}

func (s *Service) buildSessionResult(ctx context.Context, user *authdb.User, rawRefresh string, now time.Time, refreshTTL time.Duration) (SessionResult, error) {
	userResp, err := s.buildUserResponse(ctx, user)
	if err != nil {
		return SessionResult{}, err
	}
	accessToken, err := s.jwt.IssueAccessToken(user.ID, userResp.Role, now)
	if err != nil {
		return SessionResult{}, apperr.Internal(err)
	}
	return SessionResult{
		Response: Response{
			AccessToken: accessToken,
			ExpiresIn:   int64(s.cfg.AccessTokenTTL.Seconds()),
			User:        userResp,
		},
		RefreshToken: rawRefresh,
		RefreshTTL:   refreshTTL,
	}, nil
}

// CleanupWorker returns a background worker that prunes expired refresh tokens and stale login failures.
func (s *Service) CleanupWorker(interval time.Duration) func(ctx context.Context) {
	return func(ctx context.Context) {
		periodic.RunEvery(ctx, interval, func(ctx context.Context) {
			cleanupCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			deleted, refreshErr := s.repo.DeleteExpiredRefreshTokens(cleanupCtx)
			guardDeleted, guardErr := s.loginGuard.CleanupContext(cleanupCtx)
			cancel()
			if refreshErr != nil {
				s.log.WarnContext(ctx, "refresh token cleanup failed", slog.Any("error", refreshErr))
			} else if deleted > 0 {
				s.log.InfoContext(ctx, "pruned expired refresh tokens", slog.Int64("count", deleted))
			}
			if guardErr != nil {
				s.log.WarnContext(ctx, "login failure guard cleanup failed", slog.Any("error", guardErr))
			} else if guardDeleted > 0 {
				s.log.InfoContext(ctx, "pruned stale login failure entries", slog.Int64("count", guardDeleted))
			}
		})
	}
}
