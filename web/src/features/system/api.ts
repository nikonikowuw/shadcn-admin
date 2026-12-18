import { apiRequest } from '@/lib/api-client'

export interface UserItem {
  id: string
  email: string
  display_name: string
  role: string
  status: 'active' | 'disabled'
  created_at: string
  updated_at: string
}

export interface UserListResponse {
  items: UserItem[]
  total: number
  page: number
  limit: number
}

export interface RoleItem {
  id: string
  code: string
  name: string
  description: string
  is_system: boolean
  status: 'active' | 'disabled'
  created_at: string
  updated_at: string
}

export interface PermissionNode {
  id: string
  parent_id: string | null
  code: string
  name: string
  type: 'menu' | 'button' | 'api'
  path: string
  icon: string
  sort_order: number
  status: 'active' | 'disabled'
  created_at: string
  updated_at: string
  children: PermissionNode[]
}

export const systemApi = {
  // Users
  listUsers: (params?: {
    search?: string
    status?: string
    page?: number
    limit?: number
  }) => {
    const sp = new URLSearchParams()
    if (params?.search) sp.set('search', params.search)
    if (params?.status) sp.set('status', params.status)
    if (params?.page) sp.set('page', String(params.page))
    if (params?.limit) sp.set('limit', String(params.limit))
    const qs = sp.toString()
    return apiRequest<UserListResponse>(`/users${qs ? `?${qs}` : ''}`)
  },
  createUser: (body: {
    email: string
    password: string
    display_name: string
    status?: string
  }) =>
    apiRequest<UserItem>('/users', {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  updateUser: (id: string, body: { display_name: string; status: string }) =>
    apiRequest<UserItem>(`/users/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),
  deleteUser: (id: string) =>
    apiRequest<void>(`/users/${id}`, { method: 'DELETE' }),
  getUserRoles: (id: string) => apiRequest<string[]>(`/users/${id}/roles`),
  setUserRoles: (id: string, role_ids: string[]) =>
    apiRequest<void>(`/users/${id}/roles`, {
      method: 'PUT',
      body: JSON.stringify({ role_ids }),
    }),

  // Roles
  listRoles: () => apiRequest<RoleItem[]>('/roles'),
  createRole: (body: {
    code: string
    name: string
    description?: string
    status?: string
  }) =>
    apiRequest<RoleItem>('/roles', {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  updateRole: (
    id: string,
    body: { name: string; description?: string; status: string }
  ) =>
    apiRequest<RoleItem>(`/roles/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),
  deleteRole: (id: string) =>
    apiRequest<void>(`/roles/${id}`, { method: 'DELETE' }),
  getRolePermissions: (id: string) =>
    apiRequest<string[]>(`/roles/${id}/permissions`),
  setRolePermissions: (id: string, permission_ids: string[]) =>
    apiRequest<void>(`/roles/${id}/permissions`, {
      method: 'PUT',
      body: JSON.stringify({ permission_ids }),
    }),

  // Permissions
  listPermissionTree: () => apiRequest<PermissionNode[]>('/permissions/tree'),
  createPermission: (body: {
    parent_id?: string | null
    code: string
    name: string
    type: 'menu' | 'button' | 'api'
    path?: string
    icon?: string
    sort_order?: number
    status?: string
  }) =>
    apiRequest<PermissionNode>('/permissions', {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  updatePermission: (
    id: string,
    body: {
      parent_id?: string | null
      name: string
      type: 'menu' | 'button' | 'api'
      path?: string
      icon?: string
      sort_order?: number
      status: string
    }
  ) =>
    apiRequest<PermissionNode>(`/permissions/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),
  deletePermission: (id: string) =>
    apiRequest<void>(`/permissions/${id}`, { method: 'DELETE' }),
}
