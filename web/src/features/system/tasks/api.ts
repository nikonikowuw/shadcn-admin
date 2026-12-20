import { apiFetchResponse, apiRequest, isApiError } from '@/lib/api-client'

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

export async function downloadTaskArtifact(
  task: Pick<AsyncTaskDTO, 'id' | 'artifact_name'>
): Promise<void> {
  const res = await apiFetchResponse(
    `/tasks/${encodeURIComponent(task.id)}/artifact`,
    { method: 'GET' }
  )
  const blob = await res.blob()
  const objectUrl = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = objectUrl
  link.download = task.artifact_name || `task-${task.id}.bin`
  document.body.appendChild(link)
  link.click()
  link.remove()
  setTimeout(() => URL.revokeObjectURL(objectUrl), 1000)
}

export interface TaskEventStreamOptions {
  signal: AbortSignal
  onOpen?: () => void
  onEvent: (event: AsyncTaskEvent) => void
  onResync?: () => void
}

function parseSSEBlock(block: string): { event: string; data: string } | null {
  const lines = block.split(/\r?\n/)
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

/**
 * Connects to GET /api/v1/tasks/events using fetch streaming so the in-memory
 * Access JWT is sent via Authorization header rather than query parameters.
 */
export async function streamTaskEvents({
  signal,
  onOpen,
  onEvent,
  onResync,
}: TaskEventStreamOptions): Promise<void> {
  let attempt = 0
  while (!signal.aborted) {
    try {
      const res = await apiFetchResponse('/tasks/events', {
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
          if (parsed.event === 'task') {
            try {
              onEvent(JSON.parse(parsed.data) as AsyncTaskEvent)
            } catch {
              // Ignore malformed frames; next resync/refresh reconciles state.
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
