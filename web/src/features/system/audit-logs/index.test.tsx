import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { setAppLocale } from '@/i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import type { LoginLogItem, OperationLogItem } from '../api'
import { toUtcHalfOpenRange } from './audit-log-meta'
import { JsonViewer } from './components/json-viewer'
import { SystemAuditLogsPage } from './index'

const {
  listOperationLogsMock,
  listLoginLogsMock,
  toastErrorMock,
  navigateMock,
  authState,
} = vi.hoisted(() => ({
  listOperationLogsMock: vi.fn(),
  listLoginLogsMock: vi.fn(),
  toastErrorMock: vi.fn(),
  navigateMock: vi.fn(),
  authState: {
    roles: [] as string[],
    permissions: [] as string[],
  },
}))

vi.mock('../api', () => ({
  systemApi: {
    listOperationLogs: (...args: unknown[]) => listOperationLogsMock(...args),
    listLoginLogs: (...args: unknown[]) => listLoginLogsMock(...args),
  },
}))

vi.mock('sonner', () => ({
  toast: {
    error: (...args: unknown[]) => toastErrorMock(...args),
    success: vi.fn(),
  },
}))

vi.mock('@tanstack/react-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@tanstack/react-router')>()
  return {
    ...actual,
    useNavigate: () => navigateMock,
    useRouter: () => ({
      history: { go: vi.fn() },
    }),
  }
})

vi.mock('@/stores/auth-store', () => ({
  useAuthStore: (
    selector: (state: {
      auth: { user: { roles: string[]; permissions: string[] } | null }
    }) => unknown
  ) =>
    selector({
      auth: {
        user: {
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

vi.mock('@/components/language-switch', () => ({
  LanguageSwitch: () => null,
}))

vi.mock('@/components/theme-switch', () => ({
  ThemeSwitch: () => null,
}))

vi.mock('@/components/layout/header-actions', () => ({
  HeaderActions: () => null,
}))

const sampleOperationLogs: OperationLogItem[] = [
  {
    id: 'op-1',
    request_id: 'req-op-1',
    user_id: 'user-1',
    user_role: 'admin',
    actor_email: 'admin@example.com',
    module: 'users',
    action: 'create',
    method: 'POST',
    path: '/api/v1/users',
    query: '',
    status_code: 201,
    latency_ms: 14,
    client_ip: '127.0.0.1',
    user_agent: 'Vitest',
    request_body: '{"email":"alice@example.com","password":"[REDACTED]"}',
    error_message: '',
    created_at: '2026-01-01T00:00:00Z',
  },
]

const sampleLoginLogs: LoginLogItem[] = [
  {
    id: 'login-1',
    request_id: 'req-login-1',
    user_id: 'user-1',
    email: 'alice@example.com',
    event: 'login',
    status: 'success',
    client_ip: '127.0.0.1',
    user_agent: 'Vitest',
    fail_reason: '',
    created_at: '2026-01-01T00:00:00Z',
  },
]

function createTestQueryClient() {
  return new QueryClient({
    defaultOptions: {
      queries: {
        retry: false,
      },
    },
  })
}

describe('JsonViewer', () => {
  beforeEach(async () => {
    vi.clearAllMocks()
    await setAppLocale('zh-CN')
  })

  it('renders localized toggle labels and handles clipboard rejection gracefully', async () => {
    const writeTextMock = vi
      .fn()
      .mockRejectedValueOnce(new Error('Clipboard blocked'))
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText: writeTextMock },
      configurable: true,
    })

    const screen = await render(
      <JsonViewer
        raw='{"email":"alice@example.com","password":"[REDACTED]"}'
        title='请求体'
        emptyText='无'
      />
    )

    await expect.element(screen.getByText('[REDACTED]')).toBeInTheDocument()
    await expect
      .element(screen.getByRole('button', { name: '格式化' }))
      .toBeInTheDocument()
    await expect
      .element(screen.getByRole('button', { name: '原文' }))
      .toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: '复制' }))

    await vi.waitFor(() =>
      expect(toastErrorMock).toHaveBeenCalledWith(
        '复制失败，请检查剪贴板权限。'
      )
    )
  })
})

describe('SystemAuditLogsPage', () => {
  beforeEach(async () => {
    vi.clearAllMocks()
    await setAppLocale('en-US')
    authState.roles = []
    authState.permissions = []
    listOperationLogsMock.mockResolvedValue({
      items: sampleOperationLogs,
      pagination: {
        total: 1,
        page: 1,
        page_size: 20,
      },
    })
    listLoginLogsMock.mockResolvedValue({
      items: sampleLoginLogs,
      pagination: {
        total: 1,
        page: 1,
        page_size: 20,
      },
    })
  })

  it('renders 403 Forbidden and skips API requests without audit_log:read permission', async () => {
    authState.permissions = ['user:read']
    const queryClient = createTestQueryClient()

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemAuditLogsPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('Access Forbidden'))
      .toBeInTheDocument()
    expect(listOperationLogsMock).not.toHaveBeenCalled()
    expect(listLoginLogsMock).not.toHaveBeenCalled()
  })

  it('lazy-loads login tab, preserves filters across tab switches, and normalizes filters', async () => {
    authState.permissions = ['audit_log:read']
    const queryClient = createTestQueryClient()

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemAuditLogsPage />
      </QueryClientProvider>
    )

    await expect.element(screen.getByText('/api/v1/users')).toBeInTheDocument()
    expect(listOperationLogsMock).toHaveBeenCalledTimes(1)
    expect(listLoginLogsMock).not.toHaveBeenCalled()

    // Single-select behavior for Method: selecting POST then DELETE keeps only DELETE
    await userEvent.click(screen.getByRole('button', { name: 'Method' }))
    await userEvent.click(screen.getByRole('option', { name: 'POST' }))
    await userEvent.click(screen.getByRole('option', { name: 'DELETE' }))

    await vi.waitFor(() =>
      expect(listOperationLogsMock).toHaveBeenLastCalledWith(
        expect.objectContaining({
          method: 'DELETE',
        })
      )
    )

    // Binary Status filter: selecting both Success and Failed sends status=undefined
    await userEvent.click(screen.getByRole('button', { name: 'Status' }))
    await userEvent.click(screen.getByRole('option', { name: 'Success' }))
    await userEvent.click(screen.getByRole('option', { name: 'Failed' }))

    await vi.waitFor(() =>
      expect(listOperationLogsMock).toHaveBeenLastCalledWith(
        expect.objectContaining({
          method: 'DELETE',
          status: undefined,
        })
      )
    )

    // Debounced search
    const searchInput = screen.getByPlaceholder(
      'Search path, IP, request ID...'
    )
    await userEvent.fill(searchInput, 'req-op-1')
    await vi.waitFor(() =>
      expect(listOperationLogsMock).toHaveBeenLastCalledWith(
        expect.objectContaining({
          search: 'req-op-1',
          method: 'DELETE',
        })
      )
    )

    // Switch to Login Logs and back: Login Logs only fetched after switch; Operation search stays intact
    await userEvent.click(screen.getByRole('tab', { name: 'Login Logs' }))
    await vi.waitFor(() => expect(listLoginLogsMock).toHaveBeenCalledTimes(1))

    await userEvent.click(screen.getByRole('tab', { name: 'Operation Logs' }))
    await expect.element(searchInput).toHaveValue('req-op-1')
  })

  it('localizes module, action, and role labels in zh-CN including kebab-case keys', async () => {
    await setAppLocale('zh-CN')
    authState.permissions = ['audit_log:read']
    listOperationLogsMock.mockResolvedValue({
      items: [
        ...sampleOperationLogs,
        {
          ...sampleOperationLogs[0],
          id: 'op-2',
          module: 'api-keys',
          path: '/api/v1/api-keys',
        },
        {
          ...sampleOperationLogs[0],
          id: 'op-3',
          module: 'files',
          path: '/api/v1/files',
        },
      ],
      pagination: {
        total: 3,
        page: 1,
        page_size: 20,
      },
    })

    const queryClient = createTestQueryClient()
    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemAuditLogsPage />
      </QueryClientProvider>
    )

    await expect.element(screen.getByText('用户')).toBeInTheDocument()
    await expect.element(screen.getByText('API 密钥')).toBeInTheDocument()
    await expect.element(screen.getByText('文件存储')).toBeInTheDocument()

    // Open detail sheet for the first row and verify localized module/action/role
    const viewButtons = screen.getByRole('button', { name: '查看' })
    await userEvent.click(viewButtons.first())

    await expect.element(screen.getByText('操作日志详情')).toBeInTheDocument()
    await expect.element(screen.getByText('创建')).toBeInTheDocument()
    await expect.element(screen.getByText('管理员')).toBeInTheDocument()
  })

  it('converts local date range selections into UTC half-open bounds and resets cleanly', async () => {
    expect(toUtcHalfOpenRange(undefined)).toEqual({})
    const singleDay = toUtcHalfOpenRange({
      from: new Date(2026, 2, 15, 14, 30),
    })
    expect(singleDay.start_at).toBe(new Date(2026, 2, 15).toISOString())
    expect(singleDay.end_at).toBe(new Date(2026, 2, 16).toISOString())

    // Exact timestamp range includes all microseconds of the selected end second.
    const exactRange = toUtcHalfOpenRange({
      from: new Date(2026, 2, 15, 14, 0, 0),
      to: new Date(2026, 2, 15, 14, 30, 59),
      exact: true,
    })
    expect(exactRange.start_at).toBe(
      new Date(2026, 2, 15, 14, 0, 0).toISOString()
    )
    expect(exactRange.end_at).toBe(
      new Date(2026, 2, 15, 14, 31, 0).toISOString()
    )
    expect(
      toUtcHalfOpenRange({
        from: new Date(2026, 2, 15, 14, 30, 0),
        to: new Date(2026, 2, 15, 14, 0, 0),
        exact: true,
      })
    ).toEqual({})

    authState.permissions = ['audit_log:read']
    const queryClient = createTestQueryClient()
    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemAuditLogsPage />
      </QueryClientProvider>
    )

    await expect.element(screen.getByText('/api/v1/users')).toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Time Range' }))
    await userEvent.click(
      screen.getByRole('button', { name: 'Today', exact: true })
    )

    const now = new Date()
    const expectedStart = new Date(
      now.getFullYear(),
      now.getMonth(),
      now.getDate()
    ).toISOString()
    const expectedEnd = new Date(
      now.getFullYear(),
      now.getMonth(),
      now.getDate() + 1
    ).toISOString()

    await vi.waitFor(() =>
      expect(listOperationLogsMock).toHaveBeenLastCalledWith(
        expect.objectContaining({
          start_at: expectedStart,
          end_at: expectedEnd,
          page: 1,
        })
      )
    )

    // Edit start and end time inputs to narrow the window to exact seconds.
    await userEvent.click(screen.getByRole('button', { name: /Time Range/ }))
    const startTimeInput = screen.getByLabelText('Start time')
    const endTimeInput = screen.getByLabelText('End time')
    await userEvent.fill(startTimeInput, '14:00:00')
    await userEvent.fill(endTimeInput, '14:30:59')

    await vi.waitFor(() =>
      expect(listOperationLogsMock).toHaveBeenLastCalledWith(
        expect.objectContaining({
          start_at: new Date(
            now.getFullYear(),
            now.getMonth(),
            now.getDate(),
            14,
            0,
            0
          ).toISOString(),
          end_at: new Date(
            now.getFullYear(),
            now.getMonth(),
            now.getDate(),
            14,
            31,
            0
          ).toISOString(),
        })
      )
    )

    // Inverted time range displays validation error without sending another query.
    const callsBeforeInvalid = listOperationLogsMock.mock.calls.length
    await userEvent.fill(startTimeInput, '15:00:00')
    await expect
      .element(
        screen.getByText(
          'Start time must be earlier than or equal to end time.'
        )
      )
      .toBeInTheDocument()
    expect(listOperationLogsMock.mock.calls.length).toBe(callsBeforeInvalid)

    await userEvent.keyboard('{Escape}')
    await userEvent.click(screen.getByRole('button', { name: 'Reset' }))
    await vi.waitFor(() =>
      expect(listOperationLogsMock).toHaveBeenLastCalledWith(
        expect.objectContaining({
          start_at: undefined,
          end_at: undefined,
        })
      )
    )
  })

  it('sends server-side sort_by and sort_order for operation and login logs', async () => {
    authState.permissions = ['audit_log:read']
    const queryClient = createTestQueryClient()
    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemAuditLogsPage />
      </QueryClientProvider>
    )
    await expect.element(screen.getByText('/api/v1/users')).toBeInTheDocument()

    // Sort operation logs by latency_ms descending (slow requests first).
    await userEvent.click(screen.getByRole('button', { name: 'Latency' }))
    await userEvent.click(screen.getByRole('menuitem', { name: 'Desc' }))
    await vi.waitFor(() =>
      expect(listOperationLogsMock).toHaveBeenLastCalledWith(
        expect.objectContaining({
          sort_by: 'latency_ms',
          sort_order: 'desc',
          page: 1,
        })
      )
    )

    // Sort operation logs by created_at ascending.
    await userEvent.click(
      screen.getByRole('button', { name: 'Time', exact: true })
    )
    await userEvent.click(screen.getByRole('menuitem', { name: 'Asc' }))
    await vi.waitFor(() =>
      expect(listOperationLogsMock).toHaveBeenLastCalledWith(
        expect.objectContaining({
          sort_by: 'created_at',
          sort_order: 'asc',
          page: 1,
        })
      )
    )

    // Switch to login logs tab and sort by created_at ascending.
    await userEvent.click(screen.getByRole('tab', { name: 'Login Logs' }))
    await expect
      .element(screen.getByText('alice@example.com'))
      .toBeInTheDocument()
    await userEvent.click(
      screen.getByRole('button', { name: 'Time', exact: true })
    )
    await userEvent.click(screen.getByRole('menuitem', { name: 'Asc' }))
    await vi.waitFor(() =>
      expect(listLoginLogsMock).toHaveBeenLastCalledWith(
        expect.objectContaining({
          sort_by: 'created_at',
          sort_order: 'asc',
          page: 1,
        })
      )
    )
  })
})
