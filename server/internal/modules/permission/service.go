package permission

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/permission/internal/permissiondb"
	"tianshu/server/internal/platform/apperr"
)

// Store defines the narrow persistence contract required by Service.
type Store interface {
	Create(ctx context.Context, arg *permissiondb.CreatePermissionParams) (permissiondb.Permission, error)
	ListAll(ctx context.Context) ([]permissiondb.Permission, error)
	Update(ctx context.Context, arg *permissiondb.UpdatePermissionParams) (permissiondb.Permission, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

// Service implements permission tree business logic.
type Service struct {
	repo Store
}

// NewService constructs a permission service.
func NewService(repo Store) *Service {
	return &Service{repo: repo}
}

// ListTree returns all permissions as a nested tree.
func (s *Service) ListTree(ctx context.Context) ([]*Node, error) {
	rows, err := s.repo.ListAll(ctx)
	if err != nil {
		return nil, err
	}

	// 先构建 ID -> Node 索引，再单次遍历挂载父子关系，避免递归查询数据库。
	nodes := make(map[uuid.UUID]*Node, len(rows))
	for i := range rows {
		r := &rows[i]
		nodes[r.ID] = &Node{
			DTO:      toDTO(r),
			Children: []*Node{},
		}
	}

	roots := make([]*Node, 0)
	for i := range rows {
		r := &rows[i]
		node := nodes[r.ID]
		if r.ParentID != nil {
			if parent, ok := nodes[*r.ParentID]; ok {
				parent.Children = append(parent.Children, node)
				continue
			}
		}
		roots = append(roots, node)
	}

	return roots, nil
}

// Create creates a new permission node.
func (s *Service) Create(ctx context.Context, req *CreateRequest) (DTO, error) {
	if req == nil {
		return DTO{}, apperr.BadRequest(apperr.CodeBadRequest, "request payload is required")
	}
	code := strings.TrimSpace(req.Code)
	if err := validatePermissionCode(code); err != nil {
		return DTO{}, err
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		return DTO{}, apperr.ValidationFailed([]apperr.FieldDetail{{Field: "name", Tag: "required"}})
	}

	if req.ParentID != nil && *req.ParentID == uuid.Nil {
		return DTO{}, apperr.ValidationFailed([]apperr.FieldDetail{{Field: "parent_id", Tag: "uuid"}})
	}

	status := strings.TrimSpace(req.Status)
	if status == "" {
		status = StatusActive
	}

	id, err := uuid.NewV7()
	if err != nil {
		return DTO{}, apperr.Internal(err)
	}

	p, err := s.repo.Create(ctx, &permissiondb.CreatePermissionParams{
		ID:        id,
		ParentID:  req.ParentID,
		Code:      code,
		Name:      name,
		Type:      req.Type,
		Path:      strings.TrimSpace(req.Path),
		Icon:      strings.TrimSpace(req.Icon),
		SortOrder: req.SortOrder,
		Status:    status,
	})
	if err != nil {
		return DTO{}, err
	}

	return toDTO(&p), nil
}

// Update updates an existing permission node.
func (s *Service) Update(ctx context.Context, id uuid.UUID, req *UpdateRequest) (DTO, error) {
	if req == nil {
		return DTO{}, apperr.BadRequest(apperr.CodeBadRequest, "request payload is required")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return DTO{}, apperr.ValidationFailed([]apperr.FieldDetail{{Field: "name", Tag: "required"}})
	}

	if req.ParentID != nil && *req.ParentID == uuid.Nil {
		return DTO{}, apperr.ValidationFailed([]apperr.FieldDetail{{Field: "parent_id", Tag: "uuid"}})
	}

	if req.ParentID != nil && *req.ParentID == id {
		return DTO{}, errCyclicHierarchy()
	}

	p, err := s.repo.Update(ctx, &permissiondb.UpdatePermissionParams{
		ID:        id,
		ParentID:  req.ParentID,
		Name:      name,
		Type:      req.Type,
		Path:      strings.TrimSpace(req.Path),
		Icon:      strings.TrimSpace(req.Icon),
		SortOrder: req.SortOrder,
		Status:    req.Status,
	})
	if err != nil {
		return DTO{}, err
	}

	return toDTO(&p), nil
}

// Delete removes a leaf permission node.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	return s.repo.Delete(ctx, id)
}

// validateHierarchy walks up from targetParentID to root to ensure id is not an ancestor
// and guards against pre-existing cycles via a visited set.
func validateHierarchy(id uuid.UUID, targetParentID *uuid.UUID, parentMap map[uuid.UUID]*uuid.UUID) error {
	if targetParentID == nil {
		return nil
	}
	if *targetParentID == id {
		return errCyclicHierarchy()
	}
	if _, ok := parentMap[*targetParentID]; !ok {
		return errParentNotFound()
	}

	visited := make(map[uuid.UUID]struct{}, len(parentMap))
	curr := targetParentID
	for curr != nil {
		if *curr == id {
			return errCyclicHierarchy()
		}
		if _, seen := visited[*curr]; seen {
			return errCyclicHierarchy()
		}
		visited[*curr] = struct{}{}
		curr = parentMap[*curr]
	}
	return nil
}

func validatePermissionCode(code string) error {
	if code == "" {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "code", Tag: "required"}})
	}
	if len(code) < 2 {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "code", Tag: "min", Param: "2"}})
	}
	if len(code) > 100 {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "code", Tag: "max", Param: "100"}})
	}
	for i := 0; i < len(code); i++ {
		c := code[i]
		isValid := (c >= 'a' && c <= 'z') ||
			(c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') ||
			c == '_' || c == '-' || c == ':' || c == '.'
		if !isValid {
			return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "code", Tag: "permission_code"}})
		}
	}
	return nil
}
