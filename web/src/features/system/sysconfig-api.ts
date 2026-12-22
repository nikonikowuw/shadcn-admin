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

interface SiteLogoResponse {
  logo_url: string
}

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

interface DictLookupItem {
  label: string
  value: string
  color: DictColor
  sort_order: number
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
