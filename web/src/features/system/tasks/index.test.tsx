import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { setAppLocale } from '@/i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import { ApiError } from '@/lib/api-client'
import type { AsyncTaskDTO } from './api'
import { SystemTasksPage } from './index'

const {
  listTasksMock,
  cancelTaskMock,
  retryTaskMock,
  downloadTaskArtifactMock,
  handleClientErrorMock,
  useTaskEventsMock,
  authState,
} = vi.hoisted(() => ({
  listTasksMock: vi.fn(),
  cancelTaskMock: vi.fn(),
  retryTaskMock: vi.fn(),
  downloadTaskArtifactMock: vi.fn(),
  handleClientErrorMock: vi.fn(),
  useTaskEventsMock: vi.fn(),
  authState: {
    id: 'user-1',
    roles: [] as string[],
    permissions: [] as string[],
  },
}))

vi.mock('./api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('./api')>()
  return {
    ...actual,
    listTasks: (...args: unknown[]) => listTasksMock(...args),
    cancelTask: (...args: unknown[]) => cancelTaskMock(...args),
    retryTask: (...args: unknown[]) => retryTaskMock(...args),
    downloadTaskArtifact: (...args: unknown[]) =>
      downloadTaskArtifactMock(...args),
  }
})

vi.mock('./use-task-events', () => ({
  useTaskEvents: (...args: unknown[]) => useTaskEventsMock(...args),
}))

vi.mock('@/lib/query-client', () => ({
  handleClientError: (...args: unknown[]) => handleClientErrorMock(...args),
}))

vi.mock('@/stores/auth-store', () => ({
  useAuthStore: (
    selector: (state: {
      auth: {
        user: { id: string; roles: string[]; permissions: string[] } | null
      }
    }) => unknown
  ) =>
    selector({
      auth: {
        user: {
          id: authState.id,
          roles: authState.roles,
          permissions: authState.permissions,
        },
      },
    }),
}))

vi.mock('@/components/layout/header', () => ({
  Header: ({ children }: { children?: React.ReactNode }) => (
    <header>{children}</header>
  ),
}))

vi.mock('@/components/layout/main', () => ({
  Main: ({ children }: { children?: React.ReactNode }) => (
    <main>{children}</main>
  ),
}))

vi.mock('@/components/search', () => ({
  Search: () => null,
}))

vi.mock('@/components/layout/header-actions', () => ({
  HeaderActions: () => null,
}))

const sampleTasks: AsyncTaskDTO[] = [
  {
    id: 'task-own',
    task_type: 'audit_log.export',
    queue_name: 'export',
    title: 'My Export',
    status: 'succeeded',
    progress: 100,
    stage: 'done',
    params: {},
    attempt: 1,
    max_attempts: 3,
    has_artifact: true,
    artifact_name: 'my-export.csv',
    artifact_size: 2048,
    artifact_expired: false,
    created_by: 'user-1',
    cancel_requested: false,
    created_at: '2026-01-02T00:00:00Z',
    updated_at: '2026-01-02T00:00:00Z',
  },
  {
    id: 'task-other',
    task_type: 'audit_log.export',
    queue_name: 'export',
    title: 'Other Export',
    status: 'succeeded',
    progress: 100,
    stage: 'done',
    params: {},
    attempt: 1,
    max_attempts: 3,
    has_artifact: true,
    artifact_name: 'other-export.csv',
    artifact_size: 4096,
    artifact_expired: false,
    created_by: 'user-2',
    cancel_requested: false,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  },
]

function renderPage() {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  })
  return render(
    <QueryClientProvider client={queryClient}>
      <SystemTasksPage />
    </QueryClientProvider>
  )
}

beforeEach(async () => {
  await setAppLocale('en-US')
  authState.id = 'user-1'
  authState.roles = []
  authState.permissions = []
  listTasksMock.mockReset()
  cancelTaskMock.mockReset()
  retryTaskMock.mockReset()
  downloadTaskArtifactMock.mockReset()
  handleClientErrorMock.mockReset()
  useTaskEventsMock.mockReset()
})

describe('SystemTasksPage', () => {
  it('enforces maxLength=100 on the search input', async () => {
    listTasksMock.mockResolvedValue({
      items: [],
      pagination: { total: 0, page: 1, page_size: 20 },
    })

    const screen = await renderPage()
    const input = screen.getByPlaceholder('Search by task title or type...')
    await expect.element(input).toHaveAttribute('maxLength', '100')
  })

  it('shows error state and retry button instead of empty state on load failure', async () => {
    listTasksMock.mockRejectedValueOnce(new Error('network failure'))
    listTasksMock.mockResolvedValueOnce({
      items: sampleTasks,
      pagination: { total: 2, page: 1, page_size: 20 },
    })

    const screen = await renderPage()
    await expect
      .element(screen.getByText('Failed to load async tasks.'))
      .toBeVisible()
    await expect
      .element(screen.getByText('No async tasks found.'))
      .not.toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Retry' }))
    await expect.element(screen.getByText('My Export')).toBeVisible()
  })

  it('allows owner actions in All Tasks tab without global permissions while hiding other users actions', async () => {
    authState.permissions = ['async_task:read_all']
    listTasksMock.mockResolvedValue({
      items: sampleTasks,
      pagination: { total: 2, page: 1, page_size: 20 },
    })

    const screen = await renderPage()
    await userEvent.click(screen.getByRole('tab', { name: 'All Tasks' }))

    await expect.element(screen.getByText('My Export')).toBeVisible()
    await expect.element(screen.getByText('Other Export')).toBeVisible()

    // Only the user's own task row should expose an Actions menu button.
    const actionButtons = screen.getByRole('button', { name: 'Actions' })
    await expect.element(actionButtons).toBeVisible()
    expect(actionButtons.elements()).toHaveLength(1)
  })

  it('delegates 401 download errors to handleClientError', async () => {
    downloadTaskArtifactMock.mockRejectedValueOnce(
      new ApiError(401, { code: 'UNAUTHORIZED', message: 'Expired' })
    )
    listTasksMock.mockResolvedValue({
      items: [sampleTasks[0]],
      pagination: { total: 1, page: 1, page_size: 20 },
    })

    const screen = await renderPage()
    await expect.element(screen.getByText('My Export')).toBeVisible()

    await userEvent.click(screen.getByRole('button', { name: 'Actions' }))
    await userEvent.click(
      screen.getByRole('menuitem', { name: 'Download artifact' })
    )

    expect(handleClientErrorMock).toHaveBeenCalledTimes(1)
  })
})
