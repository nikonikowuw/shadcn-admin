import { apiRequest } from '@/lib/api-client'

export type OAuthProviderType = 'github' | 'oidc'

export interface OAuthProviderAdminItem {
  id: string
  type: OAuthProviderType
  display_name: string
  enabled: boolean
  client_id: string
  has_secret: boolean
  secret_hint: string
  issuer_url: string
  redirect_url: string
  callback_url: string
  scopes: string[]
  sort_order: number
  is_builtin: boolean
  updated_at: string
}

export interface OAuthProviderAdminListResponse {
  oauth_enabled: boolean
  callback_base_url: string
  encryption_configured: boolean
  items: OAuthProviderAdminItem[]
}

export interface UpsertOAuthProviderInput {
  type: OAuthProviderType
  display_name: string
  enabled: boolean
  client_id: string
  client_secret?: string
  clear_secret?: boolean
  issuer_url?: string
  redirect_url?: string
  scopes?: string[]
  sort_order?: number
}

export const OAUTH_ADMIN_QUERY_KEY = ['system-oauth-providers'] as const

export const oauthAdminApi = {
  listProviders: () =>
    apiRequest<OAuthProviderAdminListResponse>('/auth/oauth/admin/providers'),
  upsertProvider: (providerKey: string, body: UpsertOAuthProviderInput) =>
    apiRequest<OAuthProviderAdminItem>(
      `/auth/oauth/admin/providers/${encodeURIComponent(providerKey)}`,
      {
        method: 'PUT',
        body: JSON.stringify(body),
      }
    ),
  deleteProvider: (providerKey: string) =>
    apiRequest<void>(
      `/auth/oauth/admin/providers/${encodeURIComponent(providerKey)}`,
      {
        method: 'DELETE',
      }
    ),
}
