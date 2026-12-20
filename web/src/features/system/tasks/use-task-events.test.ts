import { createElement, type ReactNode } from 'react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import type {
  AsyncTaskDTO,
  AsyncTaskEvent,
  AsyncTaskListResponse,
  TaskEventStreamOptions,
} from './api'
import { useTaskEvents } from './use-task-events'

const { streamTaskEventsMock, authState } = vi.hoisted(() => ({
  streamTaskEventsMock: vi.fn(),
  authState: {
    userId: 'user-1',
  },
}))

vi.mock('./api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('./api')>()
  return {
    ...actual,
    streamTaskEvents: (...args: unknown[]) => streamTaskEventsMock(...args),
  }
})

vi.mock('@/stores/auth-store', () => ({
  useAuthStore: (
    selector: (state: { auth: { user: { id: string } | null } }) => unknown
  ) => selector({ auth: { user: { id: authState.userId } } }),
}))

function makeTask(overrides: Partial<AsyncTaskDTO> = {}): AsyncTaskDTO {
  return {
    id: 'task-1',
    task_type: 'audit_log.export',
    queue_name: 'export',
    title: 'Export logs',
    status: 'running',
    progress: 50,
    stage: 'writing',
    params: {},
    attempt: 1,
    max_attempts: 3,
    has_artifact: false,
    artifact_expired: false,
    created_by: 'user-1',
    cancel_requested: false,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:01:00Z',
    ...overrides,
  }
}

function makeResponse(items: AsyncTaskDTO[]): AsyncTaskListResponse {
  return {
    items,
    pagination: { total: items.length, page: 1, page_size: 20 },
  }
}

function Subscriber() {
  useTaskEvents(true)
  return null
}

function renderSubscriber(queryClient: QueryClient) {
  return render(
    createElement(
      QueryClientProvider,
      { client: queryClient } as { client: QueryClient; children?: ReactNode },
      createElement(Subscriber)
    )
  )
}

beforeEach(() => {
  vi.useFakeTimers()
  authState.userId = 'user-1'
  streamTaskEventsMock.mockReset()
})

afterEach(() => {
  vi.useRealTimers()
})

describe('useTaskEvents', () => {
  it('ignores out-of-order SSE events older than the cached updated_at', async () => {
    let captured: TaskEventStreamOptions | undefined
    streamTaskEventsMock.mockImplementation((opts: TaskEventStreamOptions) => {
      captured = opts
      return Promise.resolve()
    })

    const queryClient = new QueryClient()
    const key = ['system', 'tasks', { scope: 'mine', status: '' }]
    queryClient.setQueryData(
      key,
      makeResponse([
        makeTask({
          status: 'succeeded',
          progress: 100,
          updated_at: '2026-01-01T00:02:00Z',
        }),
      ])
    )

    await renderSubscriber(queryClient)
    expect(captured).toBeDefined()

    const staleEvent: AsyncTaskEvent = {
      id: 'task-1',
      task_type: 'audit_log.export',
      status: 'running',
      progress: 80,
      stage: 'writing',
      has_artifact: false,
      cancel_requested: false,
      created_by: 'user-1',
      updated_at: '2026-01-01T00:01:30Z',
    }
    captured!.onEvent(staleEvent)

    const cached = queryClient.getQueryData<AsyncTaskListResponse>(key)
    expect(cached?.items[0].status).toBe('succeeded')
    expect(cached?.items[0].progress).toBe(100)
  })

  it('does not invalidate mine queries for another user task events', async () => {
    let captured: TaskEventStreamOptions | undefined
    streamTaskEventsMock.mockImplementation((opts: TaskEventStreamOptions) => {
      captured = opts
      return Promise.resolve()
    })

    const queryClient = new QueryClient()
    const invalidateSpy = vi.spyOn(queryClient, 'invalidateQueries')
    const mineKey = ['system', 'tasks', { scope: 'mine', status: '' }]
    const allKey = ['system', 'tasks', { scope: 'all', status: '' }]
    queryClient.setQueryData(mineKey, makeResponse([]))
    queryClient.setQueryData(allKey, makeResponse([]))

    await renderSubscriber(queryClient)

    captured!.onEvent({
      id: 'other-task',
      task_type: 'audit_log.export',
      status: 'pending',
      progress: 0,
      stage: '',
      has_artifact: false,
      cancel_requested: false,
      created_by: 'user-2',
      updated_at: '2026-01-01T00:03:00Z',
    })

    await vi.advanceTimersByTimeAsync(300)
    expect(invalidateSpy).toHaveBeenCalledTimes(1)
    const arg = invalidateSpy.mock.calls[0][0]
    const predicate = arg?.predicate
    expect(predicate).toBeTypeOf('function')
    const mineQuery = queryClient.getQueryCache().find({ queryKey: mineKey })!
    const allQuery = queryClient.getQueryCache().find({ queryKey: allKey })!
    expect(predicate!(mineQuery)).toBe(false)
    expect(predicate!(allQuery)).toBe(true)
  })

  it('invalidates matching scope when an unknown task enters running or terminal state', async () => {
    let captured: TaskEventStreamOptions | undefined
    streamTaskEventsMock.mockImplementation((opts: TaskEventStreamOptions) => {
      captured = opts
      return Promise.resolve()
    })

    const queryClient = new QueryClient()
    const invalidateSpy = vi.spyOn(queryClient, 'invalidateQueries')
    const runningKey = ['system', 'tasks', { scope: 'mine', status: 'running' }]
    queryClient.setQueryData(runningKey, makeResponse([]))

    await renderSubscriber(queryClient)

    captured!.onEvent({
      id: 'task-new',
      task_type: 'audit_log.export',
      status: 'running',
      progress: 10,
      stage: 'querying',
      has_artifact: false,
      cancel_requested: false,
      created_by: 'user-1',
      updated_at: '2026-01-01T00:03:00Z',
    })

    await vi.advanceTimersByTimeAsync(300)
    expect(invalidateSpy).toHaveBeenCalledTimes(1)
    const predicate = invalidateSpy.mock.calls[0][0]?.predicate
    const runningQuery = queryClient
      .getQueryCache()
      .find({ queryKey: runningKey })!
    expect(predicate!(runningQuery)).toBe(true)
  })

  it('resyncs all task queries on SSE reconnect', async () => {
    let captured: TaskEventStreamOptions | undefined
    streamTaskEventsMock.mockImplementation((opts: TaskEventStreamOptions) => {
      captured = opts
      return Promise.resolve()
    })

    const queryClient = new QueryClient()
    const invalidateSpy = vi.spyOn(queryClient, 'invalidateQueries')
    const mineKey = ['system', 'tasks', { scope: 'mine', status: '' }]
    const allKey = ['system', 'tasks', { scope: 'all', status: '' }]
    queryClient.setQueryData(mineKey, makeResponse([]))
    queryClient.setQueryData(allKey, makeResponse([]))

    await renderSubscriber(queryClient)

    // First open should not trigger a redundant resync.
    captured!.onOpen?.()
    await vi.advanceTimersByTimeAsync(300)
    expect(invalidateSpy).not.toHaveBeenCalled()

    // Second open represents a reconnect and must resync both scopes.
    captured!.onOpen?.()
    await vi.advanceTimersByTimeAsync(300)
    expect(invalidateSpy).toHaveBeenCalledTimes(1)
    const predicate = invalidateSpy.mock.calls[0][0]?.predicate
    const mineQuery = queryClient.getQueryCache().find({ queryKey: mineKey })!
    const allQuery = queryClient.getQueryCache().find({ queryKey: allKey })!
    expect(predicate!(mineQuery)).toBe(true)
    expect(predicate!(allQuery)).toBe(true)
  })
})
