import { apiRequest } from '@/lib/api-client'

export type ConfigValueType = 'string' | 'number' | 'boolean' | 'json'

export type DictColor =
  | ''
  | 'slate'
  | 'blue'
  | 'emerald'
  | 'amber'
  | 'rose'
  | 'violet'

export interface SysConfigItem {
  id: string
  key: string
  value: string
  value_type: ConfigValueType
  group_name: string
  description: string
  is_public: boolean
  is_system: boolean
  created_at: string
  updated_at: string
}

export interface PublicSysConfigItem {
  key: string
  value: string
  value_type: ConfigValueType
}

export interface SiteLogoResponse {
  logo_url: string
}

export const MANAGED_SITE_LOGO_KEYS = new Set([
  'site.logo_file_id',
  'site.logo_url',
])

export interface DictTypeItem {
  id: string
  code: string
  name: string
  description: string
  is_system: boolean
  status: 'active' | 'disabled'
  item_count: number
  created_at: string
  updated_at: string
}

export interface DictItem {
  id: string
  type_id: string
  label: string
  value: string
  color: DictColor
  sort_order: number
  is_system: boolean
  status: 'active' | 'disabled'
  remark: string
  created_at: string
  updated_at: string
}

export interface DictLookupItem {
  label: string
  value: string
  color: DictColor
  sort_order: number
  remark: string
}

export const STRICT_NUMBER_PATTERN =
  /^-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?$/

const SENSITIVE_SINGLE_SEGMENTS = new Set([
  'secret',
  'secrets',
  'token',
  'tokens',
  'apikey',
  'apikeys',
  'secretkey',
  'secretkeys',
  'accesskey',
  'accesskeys',
  'signingkey',
  'signingkeys',
  'masterkey',
  'masterkeys',
  'encryptionkey',
  'encryptionkeys',
  'authkey',
  'authkeys',
  'webhooksecret',
  'webhooksecrets',
  'sshkey',
  'sshkeys',
  'bearer',
  'passphrase',
  'dsn',
  'connstring',
  'connectionstring',
  'databaseurl',
  'dburl',
  'redisurl',
  'credential',
  'credentials',
  'jwt',
  'privatekey',
  'privatekeys',
  'clientsecret',
  'clientsecrets',
])

const SENSITIVE_PAIR_SEGMENTS = new Set([
  'api:key',
  'api:keys',
  'private:key',
  'private:keys',
  'access:key',
  'access:keys',
  'secret:key',
  'secret:keys',
  'client:secret',
  'client:secrets',
  'signing:key',
  'signing:keys',
  'master:key',
  'master:keys',
  'encryption:key',
  'encryption:keys',
  'auth:key',
  'auth:keys',
  'webhook:secret',
  'webhook:secrets',
  'ssh:key',
  'ssh:keys',
  'conn:string',
  'connection:string',
  'database:url',
  'db:url',
  'redis:url',
])

const PASSWORD_SEGMENTS = new Set(['password', 'passwords', 'passwd', 'pwd'])
const PASSWORD_POLICY_QUALIFIERS = new Set([
  'min',
  'max',
  'length',
  'policy',
  'ttl',
  'expire',
  'expiry',
  'age',
  'history',
  'complexity',
  'rules',
])
const PASSWORD_VALUE_QUALIFIERS = new Set([
  'default',
  'value',
  'raw',
  'hash',
  'plain',
])

// Mirrors server/internal/modules/sysconfig.IsSensitiveKey so UI warnings match backend enforcement.
export function isSensitiveConfigKey(key: string): boolean {
  const trimmed = key.trim()
  if (!trimmed) return false
  const parts = trimmed
    .replace(/([a-z0-9])([A-Z])/g, '$1.$2')
    .replace(/([A-Z]+)([A-Z][a-z])/g, '$1.$2')
    .toLowerCase()
    .split(/[._\-:]+/)
    .filter(Boolean)
  if (parts.length === 0) return false
  let hasPassword = false
  let hasPolicyQualifier = false
  let hasValueQualifier = false
  for (let i = 0; i < parts.length; i++) {
    const part = parts[i]
    if (SENSITIVE_SINGLE_SEGMENTS.has(part)) return true
    if (i + 1 < parts.length) {
      if (SENSITIVE_PAIR_SEGMENTS.has(`${part}:${parts[i + 1]}`)) return true
    }
    if (PASSWORD_SEGMENTS.has(part)) hasPassword = true
    if (PASSWORD_POLICY_QUALIFIERS.has(part)) hasPolicyQualifier = true
    if (PASSWORD_VALUE_QUALIFIERS.has(part)) hasValueQualifier = true
  }
  return hasPassword && (!hasPolicyQualifier || hasValueQualifier)
}

export const sysconfigApi = {
  // System Parameters
  listConfigs: (params?: { group?: string; search?: string }) => {
    const sp = new URLSearchParams()
    if (params?.group) sp.set('group', params.group)
    if (params?.search) sp.set('search', params.search)
    const qs = sp.toString()
    return apiRequest<{ items: SysConfigItem[] }>(
      `/configs${qs ? `?${qs}` : ''}`
    ).then((res) => res.items)
  },
  listConfigGroups: () =>
    apiRequest<{ items: string[] }>('/configs/groups').then((res) => res.items),
  listPublicConfigs: () =>
    apiRequest<{ items: PublicSysConfigItem[] }>('/configs/public', {
      skipAuthRefresh: true,
    }).then((res) => res.items),
  createConfig: (body: {
    key: string
    value: string
    value_type: ConfigValueType
    group_name?: string
    description?: string
    is_public?: boolean
  }) =>
    apiRequest<SysConfigItem>('/configs', {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  updateConfig: (
    id: string,
    body: {
      value: string
      value_type: ConfigValueType
      group_name?: string
      description?: string
      is_public?: boolean
    }
  ) =>
    apiRequest<SysConfigItem>(`/configs/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),
  batchUpsertConfigs: (
    items: Array<{
      key: string
      value: string
      value_type: ConfigValueType
      group_name?: string
      description?: string
      is_public?: boolean
    }>
  ) =>
    apiRequest<{ items: SysConfigItem[] }>('/configs/batch', {
      method: 'PUT',
      body: JSON.stringify({ items }),
    }).then((res) => res.items),
  deleteConfig: (id: string) =>
    apiRequest<void>(`/configs/${id}`, { method: 'DELETE' }),
  uploadSiteLogo: (file: File) => {
    const form = new FormData()
    form.append('file', file)
    return apiRequest<SiteLogoResponse>('/configs/site-logo', {
      method: 'POST',
      body: form,
    })
  },
  deleteSiteLogo: () =>
    apiRequest<SiteLogoResponse>('/configs/site-logo', {
      method: 'DELETE',
    }),

  // Data Dictionaries
  lookupDict: (code: string) =>
    apiRequest<{ items: DictLookupItem[] }>(
      `/dicts/lookup/${encodeURIComponent(code)}`
    ).then((res) => res.items),
  listDictTypes: (params?: { search?: string; status?: string }) => {
    const sp = new URLSearchParams()
    if (params?.search) sp.set('search', params.search)
    if (params?.status) sp.set('status', params.status)
    const qs = sp.toString()
    return apiRequest<{ items: DictTypeItem[] }>(
      `/dicts/types${qs ? `?${qs}` : ''}`
    ).then((res) => res.items)
  },
  createDictType: (body: {
    code: string
    name: string
    description?: string
    status?: 'active' | 'disabled'
  }) =>
    apiRequest<DictTypeItem>('/dicts/types', {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  updateDictType: (
    id: string,
    body: {
      name: string
      description?: string
      status: 'active' | 'disabled'
    }
  ) =>
    apiRequest<DictTypeItem>(`/dicts/types/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),
  deleteDictType: (id: string) =>
    apiRequest<void>(`/dicts/types/${id}`, { method: 'DELETE' }),
  listDictItems: (typeId: string) =>
    apiRequest<{ items: DictItem[] }>(`/dicts/types/${typeId}/items`).then(
      (res) => res.items
    ),
  createDictItem: (
    typeId: string,
    body: {
      label: string
      value: string
      color?: DictColor
      sort_order?: number
      status?: 'active' | 'disabled'
      remark?: string
    }
  ) =>
    apiRequest<DictItem>(`/dicts/types/${typeId}/items`, {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  updateDictItem: (
    id: string,
    body: {
      label: string
      value: string
      color?: DictColor
      sort_order?: number
      status: 'active' | 'disabled'
      remark?: string
    }
  ) =>
    apiRequest<DictItem>(`/dicts/items/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),
  deleteDictItem: (id: string) =>
    apiRequest<void>(`/dicts/items/${id}`, { method: 'DELETE' }),
}
