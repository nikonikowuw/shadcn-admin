import { apiRequest } from '@/lib/api-client'

export interface ActiveSessionItem {
  id: string
  user_agent: string
  ip_address: string
  is_current: boolean
  created_at: string
  expires_at: string
}

export const sessionsApi = {
  list: () =>
    apiRequest<{ items: ActiveSessionItem[] }>('/auth/sessions').then(
      (res) => res.items
    ),
  revoke: (id: string) =>
    apiRequest<void>(`/auth/sessions/${id}`, {
      method: 'DELETE',
    }),
  revokeOthers: () =>
    apiRequest<void>('/auth/sessions?scope=others', {
      method: 'DELETE',
    }),
  revokeAll: () =>
    apiRequest<void>('/auth/sessions', {
      method: 'DELETE',
    }),
}
