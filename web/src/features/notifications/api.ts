import { apiFetchResponse, apiRequest, isApiError } from '@/lib/api-client'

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

function parseSSEBlock(
  rawBlock: string
): { event: string; data: string } | null {
  const lines = rawBlock.split(/\r?\n/)
  let eventName = 'message'
  const dataLines: string[] = []
  for (const line of lines) {
    if (!line || line.startsWith(':')) continue
    if (line.startsWith('event:')) {
      eventName = line.slice(6).trim()
    } else if (line.startsWith('data:')) {
      dataLines.push(line.slice(5).trimStart())
    }
  }
  if (dataLines.length === 0) return null
  return { event: eventName, data: dataLines.join('\n') }
}

export interface NotificationStreamOptions {
  signal: AbortSignal
  onOpen?: () => void
  onEvent: (event: NotificationSSEEvent) => void
  onResync?: () => void
}

/**
 * Connects to GET /api/v1/notifications/events using fetch streaming so the in-memory
 * Access JWT is sent via Authorization header rather than query parameters.
 */
export async function streamNotificationEvents({
  signal,
  onOpen,
  onEvent,
  onResync,
}: NotificationStreamOptions): Promise<void> {
  let attempt = 0
  while (!signal.aborted) {
    try {
      const res = await apiFetchResponse('/notifications/events', {
        method: 'GET',
        headers: { Accept: 'text/event-stream' },
        signal,
      })
      if (!res.body) {
        throw new Error('SSE response body missing')
      }
      attempt = 0
      onOpen?.()

      const reader = res.body.getReader()
      const decoder = new TextDecoder()
      let buffer = ''

      while (!signal.aborted) {
        const { done, value } = await reader.read()
        if (done) break
        buffer += decoder.decode(value, { stream: true })
        const parts = buffer.split(/\r?\n\r?\n/)
        buffer = parts.pop() ?? ''

        for (const rawBlock of parts) {
          const parsed = parseSSEBlock(rawBlock)
          if (!parsed) continue
          if (parsed.event === 'resync') {
            onResync?.()
            continue
          }
          if (
            parsed.event === 'notification' ||
            parsed.event === 'announcement'
          ) {
            try {
              onEvent(JSON.parse(parsed.data) as NotificationSSEEvent)
            } catch {
              // Ignore malformed frames; reconnect resync reconciles state.
            }
          }
        }
      }
    } catch (err) {
      if (signal.aborted) return
      if (isApiError(err) && (err.status === 401 || err.status === 403)) {
        return
      }
    }

    const delayMs = Math.min(10_000, 500 * 2 ** attempt)
    attempt += 1
    await new Promise<void>((resolve) => {
      const timer = setTimeout(resolve, delayMs)
      signal.addEventListener(
        'abort',
        () => {
          clearTimeout(timer)
          resolve()
        },
        { once: true }
      )
    })
  }
}

export function isSafeInternalPath(raw: string): boolean {
  const s = raw.trim()
  if (!s) return false
  return s.startsWith('/') && !s.startsWith('//') && !/[\r\n\t\\]/.test(s)
}
