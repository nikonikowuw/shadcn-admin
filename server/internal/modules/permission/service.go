package permission

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/permission/internal/permissiondb"
	"tianshu/server/internal/platform/apperr"
)

// Store defines the narrow persistence contract required by Service.
type Store interface {
	Create(ctx context.Context, arg *permissiondb.CreatePermissionParams) (permissiondb.Permission, error)
	GetByID(ctx context.Context, id uuid.UUID) (permissiondb.Permission, error)
	ListAll(ctx context.Context) ([]permissiondb.Permission, error)
	Update(ctx context.Context, id uuid.UUID, patch *UpdatePatch) (permissiondb.Permission, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

// UpdatePatch carries validated partial changes; nil optional fields leave columns untouched.
// ParentID.Set distinguishes an omitted field from an explicit null promotion to root.
type UpdatePatch struct {
	ParentID  OptionalUUID
	Name      *string
	Type      *string
	Path      *string
	Icon      *string
	SortOrder *int32
	Status    *string
}

// Service implements permission tree business logic.
type Service struct {
	repo         Store
	mutationHook []func(context.Context)
}

// NewService constructs a permission service.
func NewService(repo Store) *Service {
	return &Service{repo: repo}
}

// WithMutationHooks registers callbacks invoked after any permission mutation so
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
		if r.ParentID == nil {
			roots = append(roots, node)
			continue
		}
		parent, ok := nodes[*r.ParentID]
		if !ok {
			// 外键正常保证父节点存在；出现孤儿数据说明数据已损坏，显式失败而不是静默提升为根。
			return nil, apperr.Internal(fmt.Errorf("permission %s references missing parent %s", r.ID, *r.ParentID))
		}
		parent.Children = append(parent.Children, node)
	}

	// 环状数据没有根节点，若不校验会从响应中静默消失。
	visited := make(map[uuid.UUID]struct{}, len(rows))
	stack := make([]*Node, 0, len(roots))
	stack = append(stack, roots...)
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if _, seen := visited[n.ID]; seen {
			return nil, apperr.Internal(fmt.Errorf("permission hierarchy contains a cycle at %s", n.ID))
		}
		visited[n.ID] = struct{}{}
		stack = append(stack, n.Children...)
	}
	if len(visited) != len(rows) {
		return nil, apperr.Internal(fmt.Errorf("permission hierarchy contains unreachable nodes"))
	}

	return roots, nil
}

// Create creates a new permission node.
func (s *Service) Create(ctx context.Context, req *CreateRequest) (DTO, error) {
	if req == nil {
		return DTO{}, apperr.BadRequest(apperr.CodeBadRequest, "request payload is required")
	}
	// 统一小写归一化：与唯一索引 lower(code)、路由 permMW 及前端 PermissionGuard 的精确匹配保持一致。
	code := strings.ToLower(strings.TrimSpace(req.Code))
	if err := validatePermissionCode(code); err != nil {
		return DTO{}, err
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		return DTO{}, apperr.ValidationFailed([]apperr.FieldDetail{{Field: "name", Tag: "required"}})
	}

	permType := strings.TrimSpace(req.Type)
	if err := validatePermissionType(permType); err != nil {
		return DTO{}, err
	}

	if req.ParentID != nil && *req.ParentID == uuid.Nil {
		return DTO{}, apperr.ValidationFailed([]apperr.FieldDetail{{Field: "parent_id", Tag: "uuid"}})
	}

	status := strings.TrimSpace(req.Status)
	if status == "" {
		status = StatusActive
	}
	if err := validatePermissionStatus(status); err != nil {
		return DTO{}, err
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
		Type:      permType,
		Path:      strings.TrimSpace(req.Path),
		Icon:      strings.TrimSpace(req.Icon),
		SortOrder: req.SortOrder,
		Status:    status,
	})
	if err != nil {
		return DTO{}, err
	}
	s.notifyMutation(ctx)
	return toDTO(&p), nil
}

// Update partially updates an existing non-system permission node.
func (s *Service) Update(ctx context.Context, id uuid.UUID, req *UpdateRequest) (DTO, error) {
	if req == nil {
		return DTO{}, apperr.BadRequest(apperr.CodeBadRequest, "request payload is required")
	}

	patch := &UpdatePatch{}
	if req.ParentID.Set {
		if req.ParentID.Value != nil && *req.ParentID.Value == uuid.Nil {
			return DTO{}, apperr.ValidationFailed([]apperr.FieldDetail{{Field: "parent_id", Tag: "uuid"}})
		}
		if req.ParentID.Value != nil && *req.ParentID.Value == id {
			return DTO{}, errCyclicHierarchy()
		}
		patch.ParentID = req.ParentID
	}

	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			return DTO{}, apperr.ValidationFailed([]apperr.FieldDetail{{Field: "name", Tag: "required"}})
		}
		patch.Name = &name
	}
	if req.Type != nil {
		permType := strings.TrimSpace(*req.Type)
		if err := validatePermissionType(permType); err != nil {
			return DTO{}, err
		}
		patch.Type = &permType
	}
	if req.Path != nil {
		path := strings.TrimSpace(*req.Path)
		patch.Path = &path
	}
	if req.Icon != nil {
		icon := strings.TrimSpace(*req.Icon)
		patch.Icon = &icon
	}
	if req.SortOrder != nil {
		order := *req.SortOrder
		patch.SortOrder = &order
	}
	if req.Status != nil {
		status := strings.TrimSpace(*req.Status)
		if err := validatePermissionStatus(status); err != nil {
			return DTO{}, err
		}
		patch.Status = &status
	}

	p, err := s.repo.Update(ctx, id, patch)
	if err != nil {
		return DTO{}, err
	}
	s.notifyMutation(ctx)
	return toDTO(&p), nil
}

// Delete removes a leaf permission node, refusing system-owned permissions.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	existing, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if existing.IsSystem {
		return errSystemImmutable()
	}
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}
	s.notifyMutation(ctx)
	return nil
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
			(c >= '0' && c <= '9') ||
			c == '_' || c == '-' || c == ':' || c == '.'
		if !isValid {
			return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "code", Tag: "permission_code"}})
		}
	}
	return nil
}

func validatePermissionType(permType string) error {
	switch permType {
	case TypeMenu, TypeButton, TypeAPI:
		return nil
	default:
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "type", Tag: "oneof", Param: "menu button api"}})
	}
}

func validatePermissionStatus(status string) error {
	switch status {
	case StatusActive, StatusDisabled:
		return nil
	default:
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "status", Tag: "oneof", Param: "active disabled"}})
	}
}
