import { apiRequest } from '@/lib/api-client'

export type ItemStatus = 'draft' | 'active' | 'archived'

export interface Item {
  id: string
  title: string
  description: string
  status: ItemStatus
  created_at: string
  updated_at: string
}

export interface ListItemsQuery {
  keyword?: string
  status?: ItemStatus | ''
  sort_by?: 'created_at' | 'updated_at' | 'title'
  sort_dir?: 'asc' | 'desc'
  page?: number
  page_size?: number
}

export interface PaginationMeta {
  total: number
  page: number
  page_size: number
}

export interface ListItemsResponse {
  items: Item[]
  pagination: PaginationMeta
}

export interface CreateItemInput {
  title: string
  description?: string
  status?: ItemStatus
}

export interface UpdateItemInput {
  title?: string
  description?: string
  status?: ItemStatus
}

export const itemsApi = {
  list: (query: ListItemsQuery = {}) => {
    const params = new URLSearchParams()
    if (query.keyword) params.set('keyword', query.keyword)
    if (query.status) params.set('status', query.status)
    if (query.sort_by) params.set('sort_by', query.sort_by)
    if (query.sort_dir) params.set('sort_dir', query.sort_dir)
    if (query.page) params.set('page', String(query.page))
    if (query.page_size) params.set('page_size', String(query.page_size))
    const qs = params.toString()
    return apiRequest<ListItemsResponse>(`/items${qs ? `?${qs}` : ''}`)
  },
  create: (input: CreateItemInput) =>
    apiRequest<Item>('/items', {
      method: 'POST',
      body: JSON.stringify(input),
    }),
  update: (id: string, input: UpdateItemInput) =>
    apiRequest<Item>(`/items/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(input),
    }),
  remove: (id: string) =>
    apiRequest<void>(`/items/${id}`, {
      method: 'DELETE',
    }),
  batchDelete: (ids: string[]) =>
    apiRequest<{ affected: number }>('/items/batch-delete', {
      method: 'POST',
      body: JSON.stringify({ ids }),
    }),
  batchUpdateStatus: (ids: string[], status: ItemStatus) =>
    apiRequest<{ affected: number }>('/items/batch-status', {
      method: 'POST',
      body: JSON.stringify({ ids, status }),
    }),
}
