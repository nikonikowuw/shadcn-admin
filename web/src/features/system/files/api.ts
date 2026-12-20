import { apiFetchResponse, apiRequest, type ApiUser } from '@/lib/api-client'

export type FileCategory =
  | 'avatar'
  | 'branding'
  | 'import'
  | 'export'
  | 'attachment'
export type UploadFileCategory = 'attachment'
export type FileVisibility = 'private' | 'authenticated'

export interface StoredFileDTO {
  id: string
  storage_driver: string
  category: FileCategory
  original_name: string
  ext: string
  mime_type: string
  size_bytes: number
  sha256: string
  visibility: FileVisibility
  biz_type?: string
  biz_id?: string
  uploaded_by?: string | null
  expires_at?: string | null
  expired: boolean
  download_url: string
  created_at: string
  updated_at: string
}

export interface FileListResponse {
  items: StoredFileDTO[]
  pagination: {
    total: number
    page: number
    page_size: number
  }
}

export type FileSortBy = 'created_at'
export type FileSortOrder = 'asc' | 'desc'

export interface FileListParams {
  scope?: 'mine' | 'all'
  category?: FileCategory | ''
  search?: string
  sort_by?: FileSortBy
  sort_order?: FileSortOrder
  page?: number
  page_size?: number
}

export function listFiles(
  params: FileListParams = {}
): Promise<FileListResponse> {
  const sp = new URLSearchParams()
  if (params.scope) sp.set('scope', params.scope)
  if (params.category) sp.set('category', params.category)
  if (params.search?.trim()) sp.set('search', params.search.trim())
  if (params.sort_by) sp.set('sort_by', params.sort_by)
  if (params.sort_order) sp.set('sort_order', params.sort_order)
  if (params.page) sp.set('page', String(params.page))
  if (params.page_size) sp.set('page_size', String(params.page_size))
  const qs = sp.toString()
  return apiRequest<FileListResponse>(`/files${qs ? `?${qs}` : ''}`)
}

export function uploadFile(
  file: File,
  category: UploadFileCategory,
  options?: { signal?: AbortSignal }
): Promise<StoredFileDTO> {
  const form = new FormData()
  form.append('file', file)
  return apiRequest<StoredFileDTO>(
    `/files?category=${encodeURIComponent(category)}`,
    {
      method: 'POST',
      body: form,
      signal: options?.signal,
    }
  )
}

export function deleteFile(id: string): Promise<void> {
  return apiRequest<void>(`/files/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  })
}

export interface BatchResultResponse {
  affected: number
}

export function batchDeleteFiles(ids: string[]): Promise<BatchResultResponse> {
  return apiRequest<BatchResultResponse>('/files/batch-delete', {
    method: 'POST',
    body: JSON.stringify({ ids }),
  })
}

export async function downloadFile(
  file: Pick<StoredFileDTO, 'id' | 'original_name'>
): Promise<void> {
  const res = await apiFetchResponse(
    `/files/${encodeURIComponent(file.id)}/download`,
    { method: 'GET' }
  )
  const blob = await res.blob()
  const objectUrl = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = objectUrl
  link.download = file.original_name || `file-${file.id}`
  document.body.appendChild(link)
  link.click()
  link.remove()
  setTimeout(() => URL.revokeObjectURL(objectUrl), 1000)
}

export function uploadMyAvatar(file: File): Promise<ApiUser> {
  const form = new FormData()
  form.append('file', file)
  return apiRequest<ApiUser>('/auth/me/avatar', {
    method: 'POST',
    body: form,
  })
}

export function deleteMyAvatar(): Promise<ApiUser> {
  return apiRequest<ApiUser>('/auth/me/avatar', {
    method: 'DELETE',
  })
}

export function formatFileSize(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B'
  if (bytes < 1024) return `${Math.floor(bytes)} B`
  const units = ['KB', 'MB', 'GB']
  let value = bytes / 1024
  let idx = 0
  while (value >= 1024 && idx < units.length - 1) {
    value /= 1024
    idx += 1
  }
  return `${value.toFixed(value >= 10 ? 0 : 1)} ${units[idx]}`
}
