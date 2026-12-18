import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { setAppLocale } from '@/i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import type { ActiveSessionItem } from './api'
import { SettingsSessions } from './index'
import { parseUserAgent } from './ua-parser'

const {
  listMock,
  revokeMock,
  revokeOthersMock,
  revokeAllMock,
  resetMock,
  navigateMock,
  toastSuccessMock,
} = vi.hoisted(() => ({
  listMock: vi.fn(),
  revokeMock: vi.fn(),
  revokeOthersMock: vi.fn(),
  revokeAllMock: vi.fn(),
  resetMock: vi.fn(),
  navigateMock: vi.fn(),
  toastSuccessMock: vi.fn(),
}))

vi.mock('./api', () => ({
  sessionsApi: {
    list: (...args: unknown[]) => listMock(...args),
    revoke: (...args: unknown[]) => revokeMock(...args),
    revokeOthers: (...args: unknown[]) => revokeOthersMock(...args),
    revokeAll: (...args: unknown[]) => revokeAllMock(...args),
  },
}))

vi.mock('@/stores/auth-store', () => ({
  useAuthStore: (
    selector: (state: { auth: { reset: () => void } }) => unknown
  ) =>
    selector({
      auth: {
        reset: resetMock,
      },
    }),
}))

vi.mock('@tanstack/react-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@tanstack/react-router')>()
  return {
    ...actual,
    useNavigate: () => navigateMock,
  }
})

vi.mock('sonner', () => ({
  toast: {
    success: (...args: unknown[]) => toastSuccessMock(...args),
    error: vi.fn(),
  },
}))

const sampleSessions: ActiveSessionItem[] = [
  {
    id: 'fam-current',
    user_agent:
      'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 Chrome/131.0.0.0 Safari/537.36',
    ip_address: '127.0.0.1',
    is_current: true,
    created_at: '2026-01-02T10:00:00Z',
    expires_at: '2026-01-09T10:00:00Z',
  },
  {
    id: 'fam-mobile',
    user_agent:
      'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148 Safari/604.1',
    ip_address: '192.168.1.88',
    is_current: false,
    created_at: '2026-01-01T08:00:00Z',
    expires_at: '2026-01-08T08:00:00Z',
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

describe('parseUserAgent', () => {
  it('detects common desktop, mobile, and CLI user agents', () => {
    expect(
      parseUserAgent(
        'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Chrome/131.0.0.0'
      )
    ).toEqual({
      browser: 'Chrome',
      os: 'macOS',
      deviceKind: 'desktop',
      label: 'Chrome · macOS',
    })

    expect(
      parseUserAgent(
        'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) Safari/604.1'
      )
    ).toEqual({
      browser: 'Safari',
      os: 'iOS',
      deviceKind: 'mobile',
      label: 'Safari · iOS',
    })

    expect(parseUserAgent('curl/8.5.0')).toEqual({
      browser: 'curl',
      os: '',
      deviceKind: 'desktop',
      label: 'curl',
    })

    expect(parseUserAgent('')).toEqual({
      browser: '',
      os: '',
      deviceKind: 'unknown',
      label: '',
    })
  })
})

describe('SettingsSessions', () => {
  beforeEach(async () => {
    vi.clearAllMocks()
    await setAppLocale('en-US')
    listMock.mockResolvedValue(sampleSessions)
    revokeMock.mockResolvedValue(undefined)
    revokeOthersMock.mockResolvedValue(undefined)
    revokeAllMock.mockResolvedValue(undefined)
  })

  it('revokes another session without signing out the current browser', async () => {
    const queryClient = createTestQueryClient()
    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SettingsSessions />
      </QueryClientProvider>
    )

    await expect.element(screen.getByText('Chrome · macOS')).toBeInTheDocument()
    await expect.element(screen.getByText('Safari · iOS')).toBeInTheDocument()
    await expect
      .element(screen.getByText('Current Session'))
      .toBeInTheDocument()

    // Second row's Sign Out button belongs to fam-mobile
    const signOutBtns = screen.getByRole('button', {
      name: 'Sign Out',
      exact: true,
    })
    await userEvent.click(signOutBtns.nth(1))

    await expect
      .element(screen.getByText(/Safari · iOS, 192\.168\.1\.88/))
      .toBeInTheDocument()
    await userEvent.click(
      screen.getByRole('alertdialog').getByRole('button', {
        name: 'Sign Out',
        exact: true,
      })
    )

    await vi.waitFor(() =>
      expect(revokeMock).toHaveBeenCalledWith('fam-mobile')
    )
    expect(resetMock).not.toHaveBeenCalled()
    expect(navigateMock).not.toHaveBeenCalled()
  })

  it('resets local auth and navigates to sign-in when revoking current session', async () => {
    const queryClient = createTestQueryClient()
    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SettingsSessions />
      </QueryClientProvider>
    )

    await expect.element(screen.getByText('Chrome · macOS')).toBeInTheDocument()

    await userEvent.click(
      screen.getByRole('button', { name: 'Sign Out', exact: true }).nth(0)
    )
    await expect
      .element(screen.getByText(/This is your current session/i))
      .toBeInTheDocument()
    await userEvent.click(
      screen.getByRole('alertdialog').getByRole('button', {
        name: 'Sign Out',
        exact: true,
      })
    )

    await vi.waitFor(() =>
      expect(revokeMock).toHaveBeenCalledWith('fam-current')
    )
    expect(resetMock).toHaveBeenCalledTimes(1)
    expect(navigateMock).toHaveBeenCalledWith({
      to: '/sign-in',
      replace: true,
    })
  })

  it('supports signing out other devices and signing out everywhere', async () => {
    const queryClient = createTestQueryClient()
    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SettingsSessions />
      </QueryClientProvider>
    )

    await expect.element(screen.getByText('Chrome · macOS')).toBeInTheDocument()

    await userEvent.click(
      screen.getByRole('button', { name: 'Sign Out Other Devices' })
    )
    await userEvent.click(
      screen.getByRole('alertdialog').getByRole('button', {
        name: 'Sign Out',
        exact: true,
      })
    )

    await vi.waitFor(() => expect(revokeOthersMock).toHaveBeenCalledTimes(1))
    expect(resetMock).not.toHaveBeenCalled()

    await userEvent.click(
      screen.getByRole('button', { name: 'Sign Out Everywhere' })
    )
    await userEvent.click(
      screen.getByRole('alertdialog').getByRole('button', {
        name: 'Sign Out',
        exact: true,
      })
    )

    await vi.waitFor(() => expect(revokeAllMock).toHaveBeenCalledTimes(1))
    expect(resetMock).toHaveBeenCalledTimes(1)
    expect(navigateMock).toHaveBeenCalledWith({
      to: '/sign-in',
      replace: true,
    })
  })

  it('renders localized zh-CN session labels and empty other-devices state', async () => {
    await setAppLocale('zh-CN')
    listMock.mockResolvedValueOnce([sampleSessions[0]])
    const queryClient = createTestQueryClient()
    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SettingsSessions />
      </QueryClientProvider>
    )

    await expect.element(screen.getByText('活跃会话管理')).toBeInTheDocument()
    await expect.element(screen.getByText('当前会话')).toBeInTheDocument()
    await expect
      .element(screen.getByText('暂无其他活跃设备'))
      .toBeInTheDocument()
    await expect
      .element(screen.getByRole('button', { name: '一键全端下线' }))
      .toBeInTheDocument()
  })
})
