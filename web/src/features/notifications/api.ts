import { apiRequest } from '@/lib/api-client'
import { streamSSE } from '@/lib/sse'

export type NotificationCategory = 'task' | 'security' | 'system'
export type NotificationSeverity = 'info' | 'warning' | 'critical'

export interface NotificationItem {
  id: string
  category: NotificationCategory
  severity: NotificationSeverity
  title_key: string
  body_key: string
  params: Record<string, unknown>
  action_url: string
  read_at?: string | null
  created_at: string
}

export interface NotificationListResponse {
  items: NotificationItem[]
  pagination: {
    total: number
    page: number
    page_size: number
  }
}

export interface UnreadCountResponse {
  total: number
  notifications: number
  announcements: number
}

export interface ActiveAnnouncementItem {
  id: string
  title: string
  content: string
  severity: NotificationSeverity
  pinned: boolean
  starts_at?: string | null
  expires_at?: string | null
  is_read: boolean
  read_at?: string | null
  created_at: string
  updated_at: string
}

export interface NotificationSSEEvent {
  kind: 'notification' | 'announcement'
  user_id?: string
  notification_id?: string
  announcement_id?: string
  action?: string
  notification?: NotificationItem
}

export const notificationKeys = {
  all: ['notifications'] as const,
  unread: ['notifications', 'unread-count'] as const,
  list: (params: {
    page: number
    limit: number
    category?: string
    read?: string
  }) => ['notifications', 'list', params] as const,
  activeAnnouncements: ['announcements', 'active'] as const,
}

export const notificationsApi = {
  list: (params: {
    page?: number
    limit?: number
    category?: string
    read?: 'all' | 'read' | 'unread'
  }) => {
    const query = new URLSearchParams()
    if (params.page) query.set('page', String(params.page))
    if (params.limit) query.set('limit', String(params.limit))
    if (params.category) query.set('category', params.category)
    if (params.read && params.read !== 'all') query.set('read', params.read)
    const qs = query.toString()
    return apiRequest<NotificationListResponse>(
      `/notifications${qs ? `?${qs}` : ''}`
    )
  },

  unreadCount: () =>
    apiRequest<UnreadCountResponse>('/notifications/unread-count'),

  markRead: (id: string) =>
    apiRequest<void>(`/notifications/${encodeURIComponent(id)}/read`, {
      method: 'PATCH',
      body: JSON.stringify({}),
    }),

  markAllRead: () =>
    apiRequest<void>('/notifications/read-all', {
      method: 'POST',
      body: JSON.stringify({}),
    }),

  remove: (id: string) =>
    apiRequest<void>(`/notifications/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),

  listActiveAnnouncements: () =>
    apiRequest<{ items: ActiveAnnouncementItem[] }>(
      '/announcements/active'
    ).then((res) => res.items),

  markAnnouncementRead: (id: string) =>
    apiRequest<void>(`/announcements/${encodeURIComponent(id)}/read`, {
      method: 'PATCH',
      body: JSON.stringify({}),
    }),
}

export interface NotificationStreamOptions {
  signal: AbortSignal
  onOpen?: () => void
  onEvent: (event: NotificationSSEEvent) => void
  onResync?: () => void
}

const NOTIFICATION_SSE_EVENTS = ['notification', 'announcement'] as const

/**
 * Connects to GET /api/v1/notifications/events using fetch streaming so the in-memory
 * Access JWT is sent via Authorization header rather than query parameters.
 */
export function streamNotificationEvents({
  signal,
  onOpen,
  onEvent,
  onResync,
}: NotificationStreamOptions): Promise<void> {
  return streamSSE<NotificationSSEEvent>({
    path: '/notifications/events',
    events: NOTIFICATION_SSE_EVENTS,
    signal,
    onOpen,
    onEvent,
    onResync,
  })
}

export function isSafeInternalPath(raw: string): boolean {
  const s = raw.trim()
  if (!s) return false
  return s.startsWith('/') && !s.startsWith('//') && !/[\r\n\t\\]/.test(s)
}
