package permission

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/permission/internal/permissiondb"
	"tianshu/server/internal/platform/apperr"
)

// Service implements permission tree business logic.
type Service struct {
	repo *Repo
}

// NewService constructs a permission service.
func NewService(repo *Repo) *Service {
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
	if req.ParentID != nil {
		if _, err := s.repo.GetByID(ctx, *req.ParentID); err != nil {
			if isAppErrCode(err, apperr.CodeNotFound) {
				return DTO{}, errParentNotFound()
			}
			return DTO{}, err
		}
	}

	status := req.Status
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
		Code:      strings.TrimSpace(req.Code),
		Name:      strings.TrimSpace(req.Name),
		Type:      req.Type,
		Path:      strings.TrimSpace(req.Path),
		Icon:      strings.TrimSpace(req.Icon),
		SortOrder: req.SortOrder,
		Status:    status,
	})
	if err != nil {
		if isAppErrCode(err, apperr.CodeConflict) {
			return DTO{}, errAlreadyExists()
		}
		return DTO{}, err
	}

	return toDTO(&p), nil
}

// Update updates an existing permission node.
func (s *Service) Update(ctx context.Context, id uuid.UUID, req *UpdateRequest) (DTO, error) {
	if _, err := s.repo.GetByID(ctx, id); err != nil {
		if isAppErrCode(err, apperr.CodeNotFound) {
			return DTO{}, errNotFound()
		}
		return DTO{}, err
	}

	if req.ParentID != nil {
		if *req.ParentID == id {
			return DTO{}, errCyclicHierarchy()
		}
		if err := s.ensureNoCycle(ctx, id, *req.ParentID); err != nil {
			return DTO{}, err
		}
	}

	p, err := s.repo.Update(ctx, &permissiondb.UpdatePermissionParams{
		ID:        id,
		ParentID:  req.ParentID,
		Name:      strings.TrimSpace(req.Name),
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
	// 显式拦截存在子节点的删除请求，返回语义化业务错误而非直接暴露数据库外键约束异常。
	count, err := s.repo.CountChildren(ctx, id)
	if err != nil {
		return err
	}
	if count > 0 {
		return errHasChildren()
	}

	n, err := s.repo.Delete(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return errNotFound()
	}
	return nil
}

// ensureNoCycle walks up from targetParentID to root to ensure id is not an ancestor.
// 防止将当前节点挂载到自身或任意子孙节点下，避免权限树出现环路导致前端渲染死循环。
func (s *Service) ensureNoCycle(ctx context.Context, id, targetParentID uuid.UUID) error {
	rows, err := s.repo.ListAll(ctx)
	if err != nil {
		return err
	}

	parentMap := make(map[uuid.UUID]*uuid.UUID, len(rows))
	exists := false
	for i := range rows {
		r := &rows[i]
		parentMap[r.ID] = r.ParentID
		if r.ID == targetParentID {
			exists = true
		}
	}
	if !exists {
		return errParentNotFound()
	}

	curr := &targetParentID
	for curr != nil {
		if *curr == id {
			return errCyclicHierarchy()
		}
		curr = parentMap[*curr]
	}
	return nil
}
