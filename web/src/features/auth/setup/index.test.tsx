import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { setAppLocale } from '@/i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import { ApiError } from '@/lib/api-client'
import { ThemeProvider } from '@/context/theme-provider'
import { Setup } from './index'

const navigate = vi.fn()
const loginMock = vi.fn()
const getSetupStatusMock = vi.fn()
const setupSystemMock = vi.fn()
const toastErrorMock = vi.fn()
const toastSuccessMock = vi.fn()

vi.mock('sonner', () => ({
  toast: {
    error: (...args: unknown[]) => toastErrorMock(...args),
    success: (...args: unknown[]) => toastSuccessMock(...args),
  },
}))

vi.mock('../api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../api')>()
  return {
    ...actual,
    getSetupStatus: (...args: unknown[]) => getSetupStatusMock(...args),
    setupSystem: (...args: unknown[]) => setupSystemMock(...args),
  }
})

vi.mock('@/stores/auth-store', () => ({
  useAuthStore: (selector: (s: unknown) => unknown) =>
    selector({
      auth: {
        user: null,
        login: loginMock,
      },
    }),
}))

vi.mock('@tanstack/react-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@tanstack/react-router')>()
  return {
    ...actual,
    useNavigate: () => navigate,
  }
})

vi.mock('@/features/system/sysconfig-api', async (importOriginal) => {
  const actual =
    await importOriginal<typeof import('@/features/system/sysconfig-api')>()
  return {
    ...actual,
    sysconfigApi: {
      ...actual.sysconfigApi,
      listPublicConfigs: vi.fn().mockResolvedValue([]),
    },
  }
})

function renderSetup() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={queryClient}>
      <ThemeProvider>
        <Setup />
      </ThemeProvider>
    </QueryClientProvider>
  )
}

describe('Setup', () => {
  beforeEach(async () => {
    vi.clearAllMocks()
    await setAppLocale('en-US')
    getSetupStatusMock.mockResolvedValue({ initialized: false })
    setupSystemMock.mockResolvedValue({
      id: 'admin-1',
      email: 'admin@example.com',
      display_name: 'Super Admin',
      role: 'admin',
    })
    loginMock.mockResolvedValue({
      id: 'admin-1',
      email: 'admin@example.com',
      display_name: 'Super Admin',
      role: 'admin',
    })
  })

  it('redirects to /sign-in when system is already initialized', async () => {
    getSetupStatusMock.mockResolvedValueOnce({ initialized: true })
    await renderSetup()

    await vi.waitFor(() =>
      expect(navigate).toHaveBeenCalledWith({ to: '/sign-in', replace: true })
    )
  })

  it('renders localized setup form and validates required inputs', async () => {
    await setAppLocale('zh-CN')
    const screen = await renderSetup()

    await expect.element(screen.getByText('系统初始化')).toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: /初始化并登录/i }))

    await expect
      .element(screen.getByText('请输入邮箱地址。'))
      .toBeInTheDocument()
    await expect.element(screen.getByText('请输入密码。')).toBeInTheDocument()
  })

  it('creates initial super admin and signs in on success', async () => {
    const screen = await renderSetup()

    await userEvent.fill(
      screen.getByRole('textbox', { name: /^Email$/i }),
      ' admin@example.com '
    )
    await userEvent.fill(
      screen.getByLabelText(/^Password$/i),
      'strong-pass-123'
    )
    await userEvent.click(
      screen.getByRole('button', { name: /Initialize & Sign In/i })
    )

    await vi.waitFor(() =>
      expect(setupSystemMock).toHaveBeenCalledWith({
        email: 'admin@example.com',
        display_name: 'Super Admin',
        password: 'strong-pass-123',
      })
    )
    await vi.waitFor(() =>
      expect(loginMock).toHaveBeenCalledWith({
        email: 'admin@example.com',
        password: 'strong-pass-123',
      })
    )
    await vi.waitFor(() =>
      expect(navigate).toHaveBeenCalledWith({ to: '/', replace: true })
    )
  })

  it('recovers to /sign-in if setup succeeds but auto-login fails', async () => {
    loginMock.mockRejectedValueOnce(new Error('network glitch'))
    const screen = await renderSetup()

    await userEvent.fill(
      screen.getByRole('textbox', { name: /^Email$/i }),
      'admin@example.com'
    )
    await userEvent.fill(
      screen.getByLabelText(/^Password$/i),
      'strong-pass-123'
    )
    await userEvent.click(
      screen.getByRole('button', { name: /Initialize & Sign In/i })
    )

    await vi.waitFor(() =>
      expect(toastSuccessMock).toHaveBeenCalledWith(
        'System initialized. Please sign in with your new account.'
      )
    )
    await vi.waitFor(() =>
      expect(navigate).toHaveBeenCalledWith({ to: '/sign-in', replace: true })
    )
  })

  it('shows unified error toast when setup API rejects', async () => {
    setupSystemMock.mockRejectedValueOnce(
      new ApiError(
        409,
        {
          code: 'RESOURCE_CONFLICT',
          message: 'system is already initialized',
        },
        'req-789'
      )
    )
    const screen = await renderSetup()

    await userEvent.fill(
      screen.getByRole('textbox', { name: /^Email$/i }),
      'admin@example.com'
    )
    await userEvent.fill(
      screen.getByLabelText(/^Password$/i),
      'strong-pass-123'
    )
    await userEvent.click(
      screen.getByRole('button', { name: /Initialize & Sign In/i })
    )

    await vi.waitFor(() =>
      expect(toastErrorMock).toHaveBeenCalledWith(
        'Resource already exists or conflicts with current state',
        {
          id: 'server-error:409:RESOURCE_CONFLICT:Resource already exists or conflicts with current state',
          description: 'Request ID: req-789',
        }
      )
    )
  })
})
