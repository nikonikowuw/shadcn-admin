import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { setAppLocale } from '@/i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import type { DashboardOverviewResponse } from './api'
import { Dashboard } from './index'

const { getOverviewMock, listApiKeysMock, authState } = vi.hoisted(() => ({
  getOverviewMock: vi.fn(),
  listApiKeysMock: vi.fn(),
  authState: {
    user: {
      id: 'u-1',
      email: 'admin@example.com',
      display_name: 'Admin User',
      role: 'admin',
      roles: ['super_admin'] as string[],
      permissions: [] as string[],
    },
  },
}))

vi.mock('./api', () => ({
  dashboardApi: {
    getOverview: (...args: unknown[]) => getOverviewMock(...args),
  },
}))

vi.mock('@/features/settings/api-keys/api', () => ({
  apiKeysApi: {
    list: (...args: unknown[]) => listApiKeysMock(...args),
  },
}))

vi.mock('@tanstack/react-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@tanstack/react-router')>()
  return {
    ...actual,
    Link: ({
      to,
      children,
      className,
    }: {
      to: string
      children?: React.ReactNode
      className?: string
    }) => (
      <a href={to} className={className}>
        {children}
      </a>
    ),
  }
})

vi.mock('@/stores/auth-store', () => ({
  useAuthStore: (
    selector: (state: { auth: { user: typeof authState.user } }) => unknown
  ) => selector({ auth: { user: authState.user } }),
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

function makeQueryClient() {
  return new QueryClient({
    defaultOptions: {
      queries: { retry: false },
    },
  })
}

const sampleOverview: DashboardOverviewResponse = {
  days: 7,
  time_zone: 'UTC',
  generated_at: '2026-04-11T08:00:00Z',
  users: { total: 42, active: 39, disabled: 3 },
  active_api_keys: 7,
  today_logins: { total: 10, success: 8, failed: 2 },
  operation_trend: [
    { date: '2026-04-05', total: 0, success: 0, failed: 0 },
    { date: '2026-04-06', total: 3, success: 3, failed: 0 },
    { date: '2026-04-07', total: 5, success: 4, failed: 1 },
    { date: '2026-04-08', total: 2, success: 2, failed: 0 },
    { date: '2026-04-09', total: 0, success: 0, failed: 0 },
    { date: '2026-04-10', total: 4, success: 3, failed: 1 },
    { date: '2026-04-11', total: 6, success: 5, failed: 1 },
  ],
  recent_logins: [
    {
      id: 'log-1',
      email: 'alice@example.com',
      event: 'login',
      status: 'failed',
      client_ip: '203.0.113.10',
      fail_reason: 'invalid credentials',
      created_at: '2026-04-11T07:55:00Z',
    },
  ],
}

describe('Dashboard', () => {
  beforeEach(async () => {
    await setAppLocale('zh-CN')
    getOverviewMock.mockReset()
    listApiKeysMock.mockReset()
    authState.user = {
      id: 'u-1',
      email: 'admin@example.com',
      display_name: 'Admin User',
      role: 'admin',
      roles: ['super_admin'],
      permissions: [],
    }
  })

  it('renders live system metrics and reloads when range changes', async () => {
    getOverviewMock.mockResolvedValue(sampleOverview)

    const screen = await render(
      <QueryClientProvider client={makeQueryClient()}>
        <Dashboard />
      </QueryClientProvider>
    )

    await expect.element(screen.getByText('42')).toBeVisible()
    await expect.element(screen.getByText('启用 39 · 禁用 3')).toBeVisible()
    await expect.element(screen.getByText('alice@example.com')).toBeVisible()
    await expect
      .element(screen.getByText('203.0.113.10 · invalid credentials'))
      .toBeVisible()
    expect(document.body.textContent).not.toContain('$45,231.89')
    expect(document.body.textContent).not.toContain('Recent Sales')

    await userEvent.click(screen.getByRole('tab', { name: '近 14 天' }))
    expect(getOverviewMock).toHaveBeenCalledWith(
      expect.objectContaining({ days: 14 })
    )
  })

  it('shows personal workspace overview without calling admin endpoint for regular users', async () => {
    authState.user = {
      id: 'u-2',
      email: 'member@example.com',
      display_name: 'Member',
      role: 'user',
      roles: ['member'],
      permissions: [],
    }
    listApiKeysMock.mockResolvedValue([{ id: 'k-1' }, { id: 'k-2' }])

    const screen = await render(
      <QueryClientProvider client={makeQueryClient()}>
        <Dashboard />
      </QueryClientProvider>
    )

    await expect.element(screen.getByText('欢迎回来，Member')).toBeVisible()
    await expect.element(screen.getByText('2')).toBeVisible()
    expect(getOverviewMock).not.toHaveBeenCalled()
  })

  it('renders retry action on overview fetch error', async () => {
    getOverviewMock
      .mockRejectedValueOnce(new Error('network boom'))
      .mockResolvedValueOnce(sampleOverview)

    const screen = await render(
      <QueryClientProvider client={makeQueryClient()}>
        <Dashboard />
      </QueryClientProvider>
    )

    await expect.element(screen.getByText('无法加载系统概览数据')).toBeVisible()
    await userEvent.click(screen.getByRole('button', { name: '重试' }))
    await expect.element(screen.getByText('42')).toBeVisible()
    expect(getOverviewMock).toHaveBeenCalledTimes(2)
  })
})
