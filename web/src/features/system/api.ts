import { apiRequest } from '@/lib/api-client'

export interface BatchResultResponse {
  affected: number
}

export interface UserItem {
  id: string
  email: string
  display_name: string
  role: string
  role_codes: string[]
  status: 'active' | 'disabled'
  created_at: string
  updated_at: string
}

interface UserListResponse {
  items: UserItem[]
  pagination: {
    total: number
    page: number
    page_size: number
  }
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
  is_system: boolean
  created_at: string
  updated_at: string
  children: PermissionNode[]
}

export interface OperationLogItem {
  id: string
  request_id: string
  user_id: string | null
  user_role: string
  actor_email: string
  module: string
  action: string
  method: string
  path: string
  query: string
  status_code: number
  latency_ms: number
  client_ip: string
  user_agent: string
  request_body: string
  error_message: string
  created_at: string
}

interface PaginationMeta {
  total: number
  page: number
  page_size: number
}

export type SortOrder = 'asc' | 'desc'
export type OperationLogSortBy = 'created_at' | 'latency_ms'
export type LoginLogSortBy = 'created_at'

interface OperationLogListResponse {
  items: OperationLogItem[]
  pagination: PaginationMeta
}

export interface LoginLogItem {
  id: string
  request_id: string
  user_id: string | null
  email: string
  event: 'login' | 'logout' | 'register' | 'setup' | 'refresh_failed'
  status: 'success' | 'failed'
  client_ip: string
  user_agent: string
  fail_reason: string
  created_at: string
}

interface LoginLogListResponse {
  items: LoginLogItem[]
  pagination: PaginationMeta
}

export type UserSortBy = 'created_at' | 'email'

export const systemApi = {
  // Users
  listUsers: (params?: {
    search?: string
    status?: string
    sort?: UserSortBy
    order?: 'asc' | 'desc'
    page?: number
    page_size?: number
  }) => {
    const sp = new URLSearchParams()
    if (params?.search) sp.set('search', params.search)
    if (params?.status) sp.set('status', params.status)
    if (params?.sort) sp.set('sort', params.sort)
    if (params?.order) sp.set('order', params.order)
    if (params?.page) sp.set('page', String(params.page))
    if (params?.page_size) sp.set('page_size', String(params.page_size))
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
  updateUser: (id: string, body: { display_name?: string; status: string }) =>
    apiRequest<UserItem>(`/users/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),
  resetUserPassword: (id: string, body: { new_password: string }) =>
    apiRequest<void>(`/users/${id}/password`, {
      method: 'PUT',
      body: JSON.stringify(body),
    }),
  revokeUserSessions: (id: string) =>
    apiRequest<void>(`/users/${id}/sessions`, { method: 'DELETE' }),
  deleteUser: (id: string) =>
    apiRequest<void>(`/users/${id}`, { method: 'DELETE' }),
  getUserRoles: (id: string) =>
    apiRequest<{ role_ids: string[] }>(`/users/${id}/roles`),
  setUserRoles: (id: string, role_ids: string[]) =>
    apiRequest<void>(`/users/${id}/roles`, {
      method: 'PUT',
      body: JSON.stringify({ role_ids }),
    }),

  // Roles
  listRoles: () =>
    apiRequest<{ items: RoleItem[] }>('/roles').then((res) => res.items),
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
    apiRequest<{ permission_ids: string[] }>(`/roles/${id}/permissions`).then(
      (res) => res.permission_ids
    ),
  setRolePermissions: (id: string, permission_ids: string[]) =>
    apiRequest<void>(`/roles/${id}/permissions`, {
      method: 'PUT',
      body: JSON.stringify({ permission_ids }),
    }),

  // Permissions
  listPermissionTree: () =>
    apiRequest<{ items: PermissionNode[] }>('/permissions/tree').then(
      (res) => res.items
    ),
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

  // Audit Logs
  listOperationLogs: (params?: {
    search?: string
    module?: string
    method?: string
    status?: string
    start_at?: string
    end_at?: string
    sort_by?: OperationLogSortBy
    sort_order?: SortOrder
    page?: number
    limit?: number
  }) => {
    const sp = new URLSearchParams()
    if (params?.search) sp.set('search', params.search)
    if (params?.module) sp.set('module', params.module)
    if (params?.method) sp.set('method', params.method)
    if (params?.status) sp.set('status', params.status)
    if (params?.start_at) sp.set('start_at', params.start_at)
    if (params?.end_at) sp.set('end_at', params.end_at)
    if (params?.sort_by) sp.set('sort_by', params.sort_by)
    if (params?.sort_order) sp.set('sort_order', params.sort_order)
    if (params?.page) sp.set('page', String(params.page))
    if (params?.limit) sp.set('limit', String(params.limit))
    const qs = sp.toString()
    return apiRequest<OperationLogListResponse>(
      `/audit-logs/operations${qs ? `?${qs}` : ''}`
    )
  },
  listLoginLogs: (params?: {
    search?: string
    event?: string
    status?: string
    start_at?: string
    end_at?: string
    sort_by?: LoginLogSortBy
    sort_order?: SortOrder
    page?: number
    limit?: number
  }) => {
    const sp = new URLSearchParams()
    if (params?.search) sp.set('search', params.search)
    if (params?.event) sp.set('event', params.event)
    if (params?.status) sp.set('status', params.status)
    if (params?.start_at) sp.set('start_at', params.start_at)
    if (params?.end_at) sp.set('end_at', params.end_at)
    if (params?.sort_by) sp.set('sort_by', params.sort_by)
    if (params?.sort_order) sp.set('sort_order', params.sort_order)
    if (params?.page) sp.set('page', String(params.page))
    if (params?.limit) sp.set('limit', String(params.limit))
    const qs = sp.toString()
    return apiRequest<LoginLogListResponse>(
      `/audit-logs/logins${qs ? `?${qs}` : ''}`
    )
  },
}
