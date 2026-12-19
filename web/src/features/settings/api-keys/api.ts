import { apiRequest } from '@/lib/api-client'

export interface APIKeyItem {
  id: string
  user_id: string
  name: string
  key_prefix: string
  key_suffix: string
  scopes: string[]
  expires_at?: string | null
  last_used_at?: string | null
  created_at: string
  updated_at: string
}

export interface CreateAPIKeyRequest {
  name: string
  scopes: string[]
  expires_in_days?: number
}

export interface CreateAPIKeyResponse extends APIKeyItem {
  raw_key: string
}

export const apiKeysApi = {
  list: () =>
    apiRequest<{ items: APIKeyItem[] }>('/api-keys').then((res) => res.items),
  create: (data: CreateAPIKeyRequest) =>
    apiRequest<CreateAPIKeyResponse>('/api-keys', {
      method: 'POST',
      body: JSON.stringify(data),
    }),
  revoke: (id: string) =>
    apiRequest<void>(`/api-keys/${id}`, {
      method: 'DELETE',
    }),
}
