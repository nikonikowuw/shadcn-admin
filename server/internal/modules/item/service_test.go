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
	createdParams *itemdb.CreateItemParams
	updatedParams *itemdb.UpdateItemParams
	deletedID     uuid.UUID
	lastFilter    *ListFilter
	existing      itemdb.Item
	getErr        error
	listRows      []itemdb.Item
	listTotal     int64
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

	// Other standard user is forbidden from GET / PATCH / DELETE.
	otherUser := security.Principal{UserID: otherID, Role: security.RoleUser}
	if _, err := svc.Get(context.Background(), otherUser, itemID); err == nil {
		t.Fatal("expected forbidden on cross-user Get")
	} else if appErr, ok := apperr.As(err); !ok || appErr.HTTPStatus != http.StatusForbidden || appErr.Code != CodeForbidden {
		t.Fatalf("expected 403 ITEM_FORBIDDEN, got %v", err)
	}
	if err := svc.Delete(context.Background(), otherUser, itemID); err == nil {
		t.Fatal("expected forbidden on cross-user Delete")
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

func (s *stubItemStore) BatchDelete(_ context.Context, ids []uuid.UUID, _ uuid.UUID) (int64, error) {
	return int64(len(ids)), nil
}

func (s *stubItemStore) BatchUpdateStatus(_ context.Context, ids []uuid.UUID, _ uuid.UUID, _ string) (int64, error) {
	return int64(len(ids)), nil
}
