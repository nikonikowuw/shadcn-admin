import { apiRequest } from '@/lib/api-client'

export type AnnouncementSeverity = 'info' | 'warning' | 'critical'
export type AnnouncementStatus = 'draft' | 'published' | 'archived'

export interface AnnouncementItem {
  id: string
  title: string
  content: string
  severity: AnnouncementSeverity
  status: AnnouncementStatus
  pinned: boolean
  starts_at?: string | null
  expires_at?: string | null
  created_by?: string | null
  updated_by?: string | null
  created_at: string
  updated_at: string
}

export interface AnnouncementListResponse {
  items: AnnouncementItem[]
  pagination: {
    total: number
    page: number
    page_size: number
  }
}

export interface AnnouncementPayload {
  title: string
  content: string
  severity: AnnouncementSeverity
  status: AnnouncementStatus
  pinned: boolean
  starts_at: string | null
  expires_at: string | null
}

export interface BatchResultResponse {
  affected: number
}

export const announcementAdminKeys = {
  all: ['system', 'announcements'] as const,
  list: (params: {
    page: number
    limit: number
    status?: string
    severity?: string
    search?: string
  }) => ['system', 'announcements', 'list', params] as const,
}

export const announcementsAdminApi = {
  list: (params: {
    page?: number
    limit?: number
    status?: string
    severity?: string
    search?: string
  }) => {
    const query = new URLSearchParams()
    if (params.page) query.set('page', String(params.page))
    if (params.limit) query.set('limit', String(params.limit))
    if (params.status) query.set('status', params.status)
    if (params.severity) query.set('severity', params.severity)
    if (params.search?.trim()) query.set('search', params.search.trim())
    const qs = query.toString()
    return apiRequest<AnnouncementListResponse>(
      `/announcements${qs ? `?${qs}` : ''}`
    )
  },

  create: (payload: AnnouncementPayload) =>
    apiRequest<AnnouncementItem>('/announcements', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  update: (id: string, payload: AnnouncementPayload) =>
    apiRequest<AnnouncementItem>(`/announcements/${encodeURIComponent(id)}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),

  remove: (id: string) =>
    apiRequest<void>(`/announcements/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),

  batchStatus: (ids: string[], status: AnnouncementStatus) =>
    apiRequest<BatchResultResponse>('/announcements/batch-status', {
      method: 'POST',
      body: JSON.stringify({ ids, status }),
    }),

  batchDelete: (ids: string[]) =>
    apiRequest<BatchResultResponse>('/announcements/batch-delete', {
      method: 'POST',
      body: JSON.stringify({ ids }),
    }),
}
