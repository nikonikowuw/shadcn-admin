package item

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/item/internal/itemdb"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/database"
	"tianshu/server/internal/platform/security"
)

type stubItemStore struct {
	createdParams        *itemdb.CreateItemParams
	updatedParams        *itemdb.UpdateItemParams
	deletedID            uuid.UUID
	lastFilter           *ListFilter
	existing             itemdb.Item
	getErr               error
	listRows             []itemdb.Item
	listTotal            int64
	batchDeleteOwner     *uuid.UUID
	batchDeleteAllIDs    []uuid.UUID
	batchUpdateOwner     *uuid.UUID
	batchUpdateAllIDs    []uuid.UUID
	batchUpdateAllStatus string
}

func (s *stubItemStore) Create(_ context.Context, params *itemdb.CreateItemParams) (itemdb.Item, error) {
	s.createdParams = params
	now := time.Now().UTC()
	return itemdb.Item{
		ID:          params.ID,
		OwnerID:     params.OwnerID,
		Title:       params.Title,
		Description: params.Description,
		Status:      params.Status,
		CreatedAt:   now,
		UpdatedAt:   now,
	}, nil
}

func (s *stubItemStore) GetByID(_ context.Context, _ uuid.UUID) (itemdb.Item, error) {
	return s.existing, s.getErr
}

func (s *stubItemStore) Update(_ context.Context, params *itemdb.UpdateItemParams) (itemdb.Item, error) {
	s.updatedParams = params
	row := s.existing
	row.Title = params.Title
	row.Description = params.Description
	row.Status = params.Status
	row.UpdatedAt = time.Now().UTC()
	return row, nil
}

func (s *stubItemStore) Delete(_ context.Context, id uuid.UUID) error {
	s.deletedID = id
	return nil
}

func (s *stubItemStore) List(_ context.Context, filter *ListFilter) ([]itemdb.Item, int64, error) {
	cp := *filter
	s.lastFilter = &cp
	return s.listRows, s.listTotal, nil
}

func TestServiceCreateDefaultsAndTrims(t *testing.T) {
	store := &stubItemStore{}
	svc := NewService(store)

	ownerID, _ := security.NewID()
	resp, err := svc.Create(context.Background(), security.Principal{UserID: ownerID, Role: security.RoleUser}, CreateRequest{
		Title:       "  Spec Draft  ",
		Description: "  details  ",
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if resp.ID.Version() != 7 {
		t.Fatalf("expected UUIDv7 id, got v%d", resp.ID.Version())
	}
	if resp.Status != StatusDraft || resp.Title != "Spec Draft" || resp.Description != "details" {
		t.Fatalf("unexpected created item: %+v", resp)
	}
}

func TestServiceOwnershipAndAdminAccess(t *testing.T) {
	ownerID, _ := security.NewID()
	otherID, _ := security.NewID()
	itemID, _ := security.NewID()

	store := &stubItemStore{
		existing: itemdb.Item{
			ID:          itemID,
			OwnerID:     ownerID,
			Title:       "Original",
			Description: "Keep Me",
			Status:      StatusDraft,
			CreatedAt:   time.Now().UTC(),
			UpdatedAt:   time.Now().UTC(),
		},
	}
	svc := NewService(store)

	// Other standard user gets 404 on GET / PATCH / DELETE to avoid leaking item existence.
	otherUser := security.Principal{UserID: otherID, Role: security.RoleUser}
	stolenTitle := "Stolen"
	crossUserCalls := []struct {
		name string
		call func() error
	}{
		{name: "Get", call: func() error {
			_, err := svc.Get(context.Background(), otherUser, itemID)
			return err
		}},
		{name: "Update", call: func() error {
			_, err := svc.Update(context.Background(), otherUser, itemID, UpdateRequest{Title: &stolenTitle})
			return err
		}},
		{name: "Delete", call: func() error {
			return svc.Delete(context.Background(), otherUser, itemID)
		}},
	}
	for _, tc := range crossUserCalls {
		err := tc.call()
		if err == nil {
			t.Fatalf("expected not found on cross-user %s", tc.name)
		}
		appErr, ok := apperr.As(err)
		if !ok || appErr.HTTPStatus != http.StatusNotFound || appErr.Code != CodeNotFound {
			t.Fatalf("expected 404 %s on cross-user %s, got %v", CodeNotFound, tc.name, err)
		}
	}

	// Admin can read and partially update another user's item without overwriting omitted fields.
	admin := security.Principal{UserID: otherID, Role: security.RoleAdmin}
	newStatus := StatusActive
	updated, err := svc.Update(context.Background(), admin, itemID, UpdateRequest{Status: &newStatus})
	if err != nil {
		t.Fatalf("admin Update failed: %v", err)
	}
	if updated.Title != "Original" || updated.Description != "Keep Me" || updated.Status != StatusActive {
		t.Fatalf("partial update corrupted untouched fields: %+v", updated)
	}

	// Owner can delete.
	if err := svc.Delete(context.Background(), security.Principal{UserID: ownerID, Role: security.RoleUser}, itemID); err != nil {
		t.Fatalf("owner Delete failed: %v", err)
	}
	if store.deletedID != itemID {
		t.Fatalf("expected deletedID=%s, got %s", itemID, store.deletedID)
	}
}

func TestServiceListScopingAndPagination(t *testing.T) {
	store := &stubItemStore{}
	svc := NewService(store)

	userID, _ := security.NewID()
	resp, err := svc.List(context.Background(), security.Principal{UserID: userID, Role: security.RoleUser}, &ListQuery{
		Page:     0,
		PageSize: 500,
	})
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if store.lastFilter.OwnerID == nil || *store.lastFilter.OwnerID != userID {
		t.Fatalf("expected user list scoped to owner_id=%s, got %v", userID, store.lastFilter.OwnerID)
	}
	if resp.Pagination.Page != 1 || resp.Pagination.PageSize != database.MaxPageSize {
		t.Fatalf("expected normalized pagination (1, %d), got %+v", database.MaxPageSize, resp.Pagination)
	}

	// Admin list has nil OwnerID filter (can view all items).
	if _, err := svc.List(context.Background(), security.Principal{UserID: userID, Role: security.RoleAdmin}, &ListQuery{}); err != nil {
		t.Fatalf("admin List failed: %v", err)
	}
	if store.lastFilter.OwnerID != nil {
		t.Fatalf("expected nil OwnerID filter for admin, got %v", store.lastFilter.OwnerID)
	}
}

func (s *stubItemStore) BatchDelete(_ context.Context, ids []uuid.UUID, ownerID uuid.UUID) (int64, error) {
	s.batchDeleteOwner = &ownerID
	return int64(len(ids)), nil
}

func (s *stubItemStore) BatchUpdateStatus(_ context.Context, ids []uuid.UUID, ownerID uuid.UUID, _ string) (int64, error) {
	s.batchUpdateOwner = &ownerID
	return int64(len(ids)), nil
}

func (s *stubItemStore) BatchDeleteByIDs(_ context.Context, ids []uuid.UUID) (int64, error) {
	s.batchDeleteAllIDs = ids
	return int64(len(ids)), nil
}

func (s *stubItemStore) BatchUpdateStatusByIDs(_ context.Context, ids []uuid.UUID, status string) (int64, error) {
	s.batchUpdateAllIDs = ids
	s.batchUpdateAllStatus = status
	return int64(len(ids)), nil
}

func TestServiceRejectsBlankTitle(t *testing.T) {
	ownerID, _ := security.NewID()
	itemID, _ := security.NewID()
	now := time.Now().UTC()
	store := &stubItemStore{
		existing: itemdb.Item{
			ID:          itemID,
			OwnerID:     ownerID,
			Title:       "Original",
			Description: "Keep Me",
			Status:      StatusDraft,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
	}
	svc := NewService(store)
	caller := security.Principal{UserID: ownerID, Role: security.RoleUser}

	for _, title := range []string{"   ", "\t\n "} {
		_, err := svc.Create(context.Background(), caller, CreateRequest{Title: title})
		assertTitleValidationError(t, err)
	}
	if store.createdParams != nil {
		t.Fatalf("blank title must not reach repository, got %+v", store.createdParams)
	}

	blank := "  \t  "
	_, err := svc.Update(context.Background(), caller, itemID, UpdateRequest{Title: &blank})
	assertTitleValidationError(t, err)
	if store.updatedParams != nil {
		t.Fatalf("blank title update must not reach repository, got %+v", store.updatedParams)
	}
}

func assertTitleValidationError(t *testing.T, err error) {
	t.Helper()
	appErr, ok := apperr.As(err)
	if !ok || appErr.HTTPStatus != http.StatusUnprocessableEntity || appErr.Code != apperr.CodeValidationFailed {
		t.Fatalf("expected 422 %s, got %v", apperr.CodeValidationFailed, err)
	}
	if len(appErr.Details) != 1 || appErr.Details[0].Field != "title" || appErr.Details[0].Tag != "required" {
		t.Fatalf("unexpected title validation details: %+v", appErr.Details)
	}
}

func TestServiceBatchOperationsByRole(t *testing.T) {
	ctx := context.Background()
	userID, _ := security.NewID()
	ownerID, _ := security.NewID()
	ids := []uuid.UUID{ownerID}

	t.Run("regular user stays owner scoped", func(t *testing.T) {
		store := &stubItemStore{}
		svc := NewService(store)
		caller := security.Principal{UserID: userID, Role: security.RoleUser}

		if _, err := svc.BatchDelete(ctx, caller, &BatchDeleteRequest{IDs: ids}); err != nil {
			t.Fatalf("BatchDelete failed: %v", err)
		}
		if store.batchDeleteOwner == nil || *store.batchDeleteOwner != userID || store.batchDeleteAllIDs != nil {
			t.Fatalf("expected owner-scoped batch delete for user, got owner=%v all=%v", store.batchDeleteOwner, store.batchDeleteAllIDs)
		}

		if _, err := svc.BatchUpdateStatus(ctx, caller, &BatchUpdateStatusRequest{IDs: ids, Status: StatusArchived}); err != nil {
			t.Fatalf("BatchUpdateStatus failed: %v", err)
		}
		if store.batchUpdateOwner == nil || *store.batchUpdateOwner != userID || store.batchUpdateAllIDs != nil {
			t.Fatalf("expected owner-scoped batch status update for user, got owner=%v all=%v", store.batchUpdateOwner, store.batchUpdateAllIDs)
		}
	})

	t.Run("admin bypasses owner scope", func(t *testing.T) {
		store := &stubItemStore{}
		svc := NewService(store)
		caller := security.Principal{UserID: userID, Role: security.RoleAdmin}

		if _, err := svc.BatchDelete(ctx, caller, &BatchDeleteRequest{IDs: ids}); err != nil {
			t.Fatalf("admin BatchDelete failed: %v", err)
		}
		if store.batchDeleteOwner != nil || len(store.batchDeleteAllIDs) != 1 || store.batchDeleteAllIDs[0] != ownerID {
			t.Fatalf("expected unscoped batch delete for admin, got owner=%v all=%v", store.batchDeleteOwner, store.batchDeleteAllIDs)
		}

		if _, err := svc.BatchUpdateStatus(ctx, caller, &BatchUpdateStatusRequest{IDs: ids, Status: StatusArchived}); err != nil {
			t.Fatalf("admin BatchUpdateStatus failed: %v", err)
		}
		if store.batchUpdateOwner != nil || store.batchUpdateAllStatus != StatusArchived ||
			len(store.batchUpdateAllIDs) != 1 || store.batchUpdateAllIDs[0] != ownerID {
			t.Fatalf("expected unscoped batch status update for admin, got owner=%v all=%v status=%q",
				store.batchUpdateOwner, store.batchUpdateAllIDs, store.batchUpdateAllStatus)
		}
	})
}
