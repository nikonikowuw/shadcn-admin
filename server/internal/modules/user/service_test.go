package user

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/user/internal/userdb"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/security"
)

type stubUserStore struct {
	userByID       userdb.GetUserByIDRow
	getErr         error
	updatedUser    userdb.UpdateUserParams
	updatedHash    string
	updatedUserID  uuid.UUID
	updateRows     int64
	deleted        bool
	deleteAvatarID *uuid.UUID
	listSort       string
	listOrder      string
}

func (s *stubUserStore) Create(_ context.Context, _ *userdb.CreateUserParams) (userdb.CreateUserRow, error) {
	return userdb.CreateUserRow{}, nil
}

func (s *stubUserStore) GetByID(_ context.Context, _ uuid.UUID) (userdb.GetUserByIDRow, error) {
	return s.userByID, s.getErr
}

func (s *stubUserStore) List(_ context.Context, _, _, sort, order string, _, _ int) ([]DTO, int64, error) {
	s.listSort = sort
	s.listOrder = order
	return nil, 0, nil
}

func (s *stubUserStore) Update(_ context.Context, arg userdb.UpdateUserParams) (userdb.UpdateUserRow, error) {
	s.updatedUser = arg
	return userdb.UpdateUserRow{
		ID:          arg.ID,
		DisplayName: arg.DisplayName,
		Status:      arg.Status,
	}, nil
}

func (s *stubUserStore) UpdatePassword(_ context.Context, id uuid.UUID, passwordHash string) (int64, error) {
	s.updatedUserID = id
	s.updatedHash = passwordHash
	return s.updateRows, nil
}

func (s *stubUserStore) DeleteReturningAvatar(_ context.Context, _ uuid.UUID) (*uuid.UUID, bool, error) {
	return s.deleteAvatarID, s.deleted, nil
}

func (s *stubUserStore) ListRoleIDs(_ context.Context, _ uuid.UUID) ([]uuid.UUID, error) {
	return nil, nil
}

func (s *stubUserStore) SetRoles(_ context.Context, _ uuid.UUID, _ []uuid.UUID) error {
	return nil
}

func (s *stubUserStore) ContainsSuperAdminRole(_ context.Context, _ []uuid.UUID) (bool, error) {
	return false, nil
}

func TestServiceResetPassword(t *testing.T) {
	uid := uuid.New()

	// Missing user maps to 404 USER_NOT_FOUND without hashing or invoking hooks.
	missingStore := &stubUserStore{getErr: apperr.NotFound(apperr.CodeNotFound, "not found")}
	svc := NewService(missingStore)
	var hookCalled bool
	svc.WithPasswordResetHooks(func(_ context.Context, _ uuid.UUID) error {
		hookCalled = true
		return nil
	})
	err := svc.ResetPassword(context.Background(), uuid.New(), uid, ResetPasswordRequest{NewPassword: "StrongPass!1"})
	appErr, ok := apperr.As(err)
	if !ok || appErr.HTTPStatus != http.StatusNotFound || appErr.Code != CodeNotFound {
		t.Fatalf("expected 404 %s, got %v", CodeNotFound, err)
	}
	if missingStore.updatedHash != "" || hookCalled {
		t.Fatal("missing user must not update password or trigger reset hooks")
	}

	// Valid user updates argon2id password hash and invokes passwordResetHooks.
	store := &stubUserStore{
		userByID:   userdb.GetUserByIDRow{ID: uid, Email: "target@example.com", Status: StatusActive},
		updateRows: 1,
	}
	svc = NewService(store)
	var hookedUserID uuid.UUID
	svc.WithPasswordResetHooks(func(_ context.Context, id uuid.UUID) error {
		hookedUserID = id
		return nil
	})
	if resetErr := svc.ResetPassword(context.Background(), uuid.New(), uid, ResetPasswordRequest{NewPassword: "ResetPass!99"}); resetErr != nil {
		t.Fatalf("ResetPassword failed: %v", resetErr)
	}
	if store.updatedUserID != uid || hookedUserID != uid {
		t.Fatalf("expected update and hook for %s, got update=%s hook=%s", uid, store.updatedUserID, hookedUserID)
	}
	valid, err := security.VerifyPasswordContext(t.Context(), "ResetPass!99", store.updatedHash)
	if err != nil || !valid {
		t.Fatalf("stored hash does not verify reset password: valid=%v err=%v", valid, err)
	}
}

func TestServiceRevokeSessions(t *testing.T) {
	uid := uuid.New()

	missingStore := &stubUserStore{getErr: apperr.NotFound(apperr.CodeNotFound, "not found")}
	svc := NewService(missingStore)
	var called bool
	svc.WithSessionRevokeHooks(func(_ context.Context, _ uuid.UUID) error {
		called = true
		return nil
	})
	err := svc.RevokeSessions(context.Background(), uuid.New(), uid)
	appErr, ok := apperr.As(err)
	if !ok || appErr.HTTPStatus != http.StatusNotFound || appErr.Code != CodeNotFound {
		t.Fatalf("expected 404 %s, got %v", CodeNotFound, err)
	}
	if called {
		t.Fatal("missing user must not trigger session revoke hooks")
	}

	store := &stubUserStore{
		userByID: userdb.GetUserByIDRow{ID: uid, Email: "target@example.com", Status: StatusActive},
	}
	svc = NewService(store)
	var hookedUserID uuid.UUID
	svc.WithSessionRevokeHooks(func(_ context.Context, id uuid.UUID) error {
		hookedUserID = id
		return nil
	})
	if err := svc.RevokeSessions(context.Background(), uuid.New(), uid); err != nil {
		t.Fatalf("RevokeSessions failed: %v", err)
	}
	if hookedUserID != uid {
		t.Fatalf("expected hook for %s, got %s", uid, hookedUserID)
	}
}

func TestServiceDeleteHooks(t *testing.T) {
	uid := uuid.New()
	avatarID := uuid.New()

	missingSvc := NewService(&stubUserStore{deleted: false, deleteAvatarID: &avatarID})
	var called bool
	var cleanedAvatar uuid.UUID
	missingSvc.WithDeleteHooks(func(_ context.Context, _ uuid.UUID) error {
		called = true
		return nil
	})
	missingSvc.WithAvatarDeleteHook(func(_ context.Context, id uuid.UUID) {
		cleanedAvatar = id
	})
	err := missingSvc.Delete(context.Background(), uuid.New(), uid)
	appErr, ok := apperr.As(err)
	if !ok || appErr.HTTPStatus != http.StatusNotFound || appErr.Code != CodeNotFound {
		t.Fatalf("expected 404 %s, got %v", CodeNotFound, err)
	}
	if called || cleanedAvatar != uuid.Nil {
		t.Fatal("missing user must not trigger delete or avatar cleanup hooks")
	}

	svc := NewService(&stubUserStore{deleted: true, deleteAvatarID: &avatarID})
	var hookedUserID uuid.UUID
	svc.WithDeleteHooks(func(_ context.Context, id uuid.UUID) error {
		hookedUserID = id
		return nil
	})
	svc.WithAvatarDeleteHook(func(_ context.Context, id uuid.UUID) {
		cleanedAvatar = id
	})
	if err := svc.Delete(context.Background(), uuid.New(), uid); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if hookedUserID != uid {
		t.Fatalf("expected delete hook for %s, got %s", uid, hookedUserID)
	}
	if cleanedAvatar != avatarID {
		t.Fatalf("expected avatar cleanup hook for %s, got %s", avatarID, cleanedAvatar)
	}
}

func TestServiceSelfOperationGuards(t *testing.T) {
	selfID := uuid.New()
	store := &stubUserStore{}
	svc := NewService(store)

	assertForbidden := func(label string, err error) {
		t.Helper()
		appErr, ok := apperr.As(err)
		if !ok || appErr.HTTPStatus != http.StatusForbidden || appErr.Code != CodeSelfOperationForbidden {
			t.Fatalf("%s: expected 403 %s, got %v", label, CodeSelfOperationForbidden, err)
		}
	}

	selfName := "Self"
	if _, err := svc.Update(context.Background(), selfID, selfID, UpdateRequest{DisplayName: &selfName, Status: StatusDisabled}); err == nil {
		t.Fatal("expected self disable to be rejected")
	} else {
		assertForbidden("Update disable self", err)
	}
	if err := svc.ResetPassword(context.Background(), selfID, selfID, ResetPasswordRequest{NewPassword: "ResetPass!99"}); err == nil {
		t.Fatal("expected self password reset to be rejected")
	} else {
		assertForbidden("ResetPassword self", err)
	}
	if err := svc.RevokeSessions(context.Background(), selfID, selfID); err == nil {
		t.Fatal("expected self session revoke to be rejected")
	} else {
		assertForbidden("RevokeSessions self", err)
	}
	if err := svc.Delete(context.Background(), selfID, selfID); err == nil {
		t.Fatal("expected self delete to be rejected")
	} else {
		assertForbidden("Delete self", err)
	}
	if err := svc.SetRoles(context.Background(), selfID, selfID, []uuid.UUID{uuid.New()}); err == nil {
		t.Fatal("expected self role change to be rejected")
	} else {
		assertForbidden("SetRoles self", err)
	}
	if store.updatedHash != "" || store.deleted {
		t.Fatal("self-operation guards must short-circuit before persistence")
	}
}

func TestServiceListNormalizesSortOrder(t *testing.T) {
	store := &stubUserStore{}
	svc := NewService(store)

	if _, err := svc.List(context.Background(), ListQuery{Sort: " EMAIL ", Order: "ASC"}); err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if store.listSort != "email" || store.listOrder != "asc" {
		t.Fatalf("expected normalized sort/order, got sort=%q order=%q", store.listSort, store.listOrder)
	}
}

func TestServiceWithPasswordPolicy(t *testing.T) {
	store := &stubUserStore{
		userByID: userdb.GetUserByIDRow{
			ID:     uuid.New(),
			Email:  "alice@example.com",
			Status: "active",
		},
		updateRows: 1,
	}
	svc := NewService(store).WithPasswordPolicy(func(_ context.Context) (security.PasswordPolicy, error) {
		return security.PasswordPolicy{
			MinLength:        10,
			RequireUppercase: true,
			RequireDigit:     true,
			RequireSymbol:    true,
		}, nil
	})

	_, err := svc.Create(context.Background(), CreateRequest{
		Email:       "new@example.com",
		Password:    "alllowercase",
		DisplayName: "New User",
	})
	if appErr, ok := apperr.As(err); !ok || appErr.Code != apperr.CodeValidationFailed {
		t.Fatalf("expected VALIDATION_FAILED on weak password in Create, got %v", err)
	}

	if err = svc.ResetPassword(context.Background(), uuid.New(), store.userByID.ID, ResetPasswordRequest{
		NewPassword: "alllowercase",
	}); err == nil {
		t.Fatal("expected ResetPassword to reject password violating complexity policy")
	}

	if err = svc.ResetPassword(context.Background(), uuid.New(), store.userByID.ID, ResetPasswordRequest{
		NewPassword: "Strong!1234",
	}); err != nil {
		t.Fatalf("expected compliant password to succeed in ResetPassword, got %v", err)
	}
}

func TestServiceUpdateOptionalDisplayName(t *testing.T) {
	uid := uuid.New()
	store := &stubUserStore{
		userByID: userdb.GetUserByIDRow{
			ID:          uid,
			Email:       "bob@example.com",
			DisplayName: "Robert",
			Status:      StatusActive,
		},
	}
	svc := NewService(store)

	// Omitting DisplayName preserves the latest stored value.
	updated, err := svc.Update(context.Background(), uuid.New(), uid, UpdateRequest{
		Status: StatusDisabled,
	})
	if err != nil {
		t.Fatalf("status-only Update failed: %v", err)
	}
	if updated.DisplayName != "Robert" || store.updatedUser.DisplayName != "Robert" || updated.Status != StatusDisabled {
		t.Fatalf("expected preserved display name Robert and status disabled, got dto=%+v params=%+v", updated, store.updatedUser)
	}

	// Explicitly providing a blank DisplayName is rejected.
	blank := "   "
	if _, updateErr := svc.Update(context.Background(), uuid.New(), uid, UpdateRequest{
		DisplayName: &blank,
		Status:      StatusActive,
	}); !apperr.HasCode(updateErr, apperr.CodeValidationFailed) {
		t.Fatalf("expected %s for blank display_name, got %v", apperr.CodeValidationFailed, updateErr)
	}

	// Explicitly providing a non-empty DisplayName trims and persists it.
	renamed := "  Rob  "
	updated, err = svc.Update(context.Background(), uuid.New(), uid, UpdateRequest{
		DisplayName: &renamed,
		Status:      StatusActive,
	})
	if err != nil {
		t.Fatalf("Update with DisplayName failed: %v", err)
	}
	if updated.DisplayName != "Rob" || store.updatedUser.DisplayName != "Rob" {
		t.Fatalf("expected trimmed display name Rob, got dto=%+v params=%+v", updated, store.updatedUser)
	}
}

type roleCheckUserStore struct {
	*stubUserStore
	hasSuperAdmin bool
}

func (s *roleCheckUserStore) ContainsSuperAdminRole(_ context.Context, _ []uuid.UUID) (bool, error) {
	return s.hasSuperAdmin, nil
}

func TestServicePrivilegeGuard(t *testing.T) {
	ctx := context.Background()
	actorID := uuid.New()
	superTargetID := uuid.New()
	regularTargetID := uuid.New()
	superRoleID := uuid.New()

	superStore := &roleCheckUserStore{
		stubUserStore: &stubUserStore{
			userByID:   userdb.GetUserByIDRow{ID: superTargetID, Status: StatusActive, RoleCodes: []string{"super_admin"}},
			updateRows: 1,
			deleted:    true,
		},
	}
	svc := NewService(superStore).WithPrivilegeGuard(func(_ context.Context, _ uuid.UUID) (bool, error) {
		return false, nil
	})

	if _, err := svc.Update(ctx, actorID, superTargetID, UpdateRequest{Status: StatusDisabled}); !apperr.HasCode(err, CodeSuperAdminRequired) {
		t.Fatalf("expected %s for Update on super_admin, got %v", CodeSuperAdminRequired, err)
	}
	if err := svc.ResetPassword(ctx, actorID, superTargetID, ResetPasswordRequest{NewPassword: "StrongPass!1"}); !apperr.HasCode(err, CodeSuperAdminRequired) {
		t.Fatalf("expected %s for ResetPassword on super_admin, got %v", CodeSuperAdminRequired, err)
	}
	if err := svc.RevokeSessions(ctx, actorID, superTargetID); !apperr.HasCode(err, CodeSuperAdminRequired) {
		t.Fatalf("expected %s for RevokeSessions on super_admin, got %v", CodeSuperAdminRequired, err)
	}
	if err := svc.Delete(ctx, actorID, superTargetID); !apperr.HasCode(err, CodeSuperAdminRequired) {
		t.Fatalf("expected %s for Delete on super_admin, got %v", CodeSuperAdminRequired, err)
	}
	if err := svc.SetRoles(ctx, actorID, superTargetID, []uuid.UUID{uuid.New()}); !apperr.HasCode(err, CodeSuperAdminRequired) {
		t.Fatalf("expected %s for SetRoles on super_admin, got %v", CodeSuperAdminRequired, err)
	}

	assignStore := &roleCheckUserStore{
		stubUserStore: &stubUserStore{
			userByID: userdb.GetUserByIDRow{ID: regularTargetID, Status: StatusActive, RoleCodes: []string{"user"}},
		},
		hasSuperAdmin: true,
	}
	assignSvc := NewService(assignStore).WithPrivilegeGuard(func(_ context.Context, _ uuid.UUID) (bool, error) {
		return false, nil
	})
	if err := assignSvc.SetRoles(ctx, actorID, regularTargetID, []uuid.UUID{superRoleID}); !apperr.HasCode(err, CodeSuperAdminRequired) {
		t.Fatalf("expected %s assigning super_admin role, got %v", CodeSuperAdminRequired, err)
	}

	// super_admin caller is allowed.
	allowSvc := NewService(assignStore).WithPrivilegeGuard(func(_ context.Context, _ uuid.UUID) (bool, error) {
		return true, nil
	})
	if err := allowSvc.SetRoles(ctx, actorID, regularTargetID, []uuid.UUID{superRoleID}); err != nil {
		t.Fatalf("expected super_admin caller to succeed, got %v", err)
	}
}
