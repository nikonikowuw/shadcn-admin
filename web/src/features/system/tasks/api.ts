import { apiRequest, downloadApiFile } from '@/lib/api-client'
import { streamSSE } from '@/lib/sse'

export type AsyncTaskStatus =
  | 'pending'
  | 'running'
  | 'succeeded'
  | 'failed'
  | 'cancelled'

export interface AsyncTaskDTO {
  id: string
  task_type: string
  queue_name: string
  title: string
  status: AsyncTaskStatus
  progress: number
  stage: string
  params: Record<string, unknown>
  result?: Record<string, unknown>
  error_code?: string
  error_message?: string
  attempt: number
  max_attempts: number
  has_artifact: boolean
  artifact_name?: string
  artifact_mime?: string
  artifact_size?: number
  artifact_expires_at?: string
  artifact_expired: boolean
  created_by?: string | null
  cancel_requested: boolean
  started_at?: string
  finished_at?: string
  created_at: string
  updated_at: string
}

export interface AsyncTaskListResponse {
  items: AsyncTaskDTO[]
  pagination: {
    total: number
    page: number
    page_size: number
  }
}

export type AsyncTaskSortBy = 'created_at'
export type AsyncTaskSortOrder = 'asc' | 'desc'

export interface AsyncTaskListParams {
  scope?: 'mine' | 'all'
  status?: AsyncTaskStatus | ''
  task_type?: string
  search?: string
  sort_by?: AsyncTaskSortBy
  sort_order?: AsyncTaskSortOrder
  page?: number
  limit?: number
}

export interface AsyncTaskEvent {
  id: string
  task_type: string
  status: AsyncTaskStatus
  progress: number
  stage: string
  error_code?: string
  error_message?: string
  has_artifact: boolean
  cancel_requested: boolean
  created_by?: string | null
  updated_at: string
}

export interface AuditLogExportRequest {
  search?: string
  module?: string
  method?: string
  status?: string
  start_at?: string
  end_at?: string
}

export function listTasks(
  params: AsyncTaskListParams = {}
): Promise<AsyncTaskListResponse> {
  const sp = new URLSearchParams()
  if (params.scope) sp.set('scope', params.scope)
  if (params.status) sp.set('status', params.status)
  if (params.task_type) sp.set('task_type', params.task_type)
  if (params.search?.trim()) sp.set('search', params.search.trim())
  if (params.sort_by) sp.set('sort_by', params.sort_by)
  if (params.sort_order) sp.set('sort_order', params.sort_order)
  if (params.page) sp.set('page', String(params.page))
  if (params.limit) sp.set('limit', String(params.limit))
  const qs = sp.toString()
  return apiRequest<AsyncTaskListResponse>(`/tasks${qs ? `?${qs}` : ''}`)
}

export function getTask(id: string): Promise<AsyncTaskDTO> {
  return apiRequest<AsyncTaskDTO>(`/tasks/${encodeURIComponent(id)}`)
}

export function cancelTask(id: string): Promise<AsyncTaskDTO> {
  return apiRequest<AsyncTaskDTO>(`/tasks/${encodeURIComponent(id)}/cancel`, {
    method: 'POST',
  })
}

export function retryTask(id: string): Promise<AsyncTaskDTO> {
  return apiRequest<AsyncTaskDTO>(`/tasks/${encodeURIComponent(id)}/retry`, {
    method: 'POST',
  })
}

export function createAuditLogExport(
  body: AuditLogExportRequest = {}
): Promise<AsyncTaskDTO> {
  return apiRequest<AsyncTaskDTO>('/audit-logs/exports', {
    method: 'POST',
    body: JSON.stringify(body),
  })
}

export function downloadTaskArtifact(
  task: Pick<AsyncTaskDTO, 'id' | 'artifact_name'>
): Promise<void> {
  return downloadApiFile(
    `/tasks/${encodeURIComponent(task.id)}/artifact`,
    task.artifact_name || `task-${task.id}.bin`
  )
}

export interface TaskEventStreamOptions {
  signal: AbortSignal
  onOpen?: () => void
  onEvent: (event: AsyncTaskEvent) => void
  onResync?: () => void
}

const TASK_SSE_EVENTS = ['task'] as const

/**
 * Connects to GET /api/v1/tasks/events using fetch streaming so the in-memory
 * Access JWT is sent via Authorization header rather than query parameters.
 */
export function streamTaskEvents({
  signal,
  onOpen,
  onEvent,
  onResync,
}: TaskEventStreamOptions): Promise<void> {
  return streamSSE<AsyncTaskEvent>({
    path: '/tasks/events',
    events: TASK_SSE_EVENTS,
    signal,
    onOpen,
    onEvent,
    onResync,
  })
}
