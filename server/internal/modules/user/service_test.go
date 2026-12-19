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
	updatedHash    string
	updatedUserID  uuid.UUID
	updateRows     int64
	deleted        bool
	deleteAvatarID *uuid.UUID
}

func (s *stubUserStore) Create(_ context.Context, _ *userdb.CreateUserParams) (userdb.CreateUserRow, error) {
	return userdb.CreateUserRow{}, nil
}

func (s *stubUserStore) GetByID(_ context.Context, _ uuid.UUID) (userdb.GetUserByIDRow, error) {
	return s.userByID, s.getErr
}

func (s *stubUserStore) List(_ context.Context, _, _ string, _, _ int) ([]DTO, int64, error) {
	return nil, 0, nil
}

func (s *stubUserStore) Update(_ context.Context, _ userdb.UpdateUserParams) (userdb.UpdateUserRow, error) {
	return userdb.UpdateUserRow{}, nil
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
	err := svc.ResetPassword(context.Background(), uid, ResetPasswordRequest{NewPassword: "StrongPass!1"})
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
	if resetErr := svc.ResetPassword(context.Background(), uid, ResetPasswordRequest{NewPassword: "ResetPass!99"}); resetErr != nil {
		t.Fatalf("ResetPassword failed: %v", resetErr)
	}
	if store.updatedUserID != uid || hookedUserID != uid {
		t.Fatalf("expected update and hook for %s, got update=%s hook=%s", uid, store.updatedUserID, hookedUserID)
	}
	valid, err := security.VerifyPassword("ResetPass!99", store.updatedHash)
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
	err := svc.RevokeSessions(context.Background(), uid)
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
	if err := svc.RevokeSessions(context.Background(), uid); err != nil {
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
	err := missingSvc.Delete(context.Background(), uid)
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
	if err := svc.Delete(context.Background(), uid); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if hookedUserID != uid {
		t.Fatalf("expected delete hook for %s, got %s", uid, hookedUserID)
	}
	if cleanedAvatar != avatarID {
		t.Fatalf("expected avatar cleanup hook for %s, got %s", avatarID, cleanedAvatar)
	}
}
