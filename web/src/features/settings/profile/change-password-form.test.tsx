import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { setAppLocale } from '@/i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import { ChangePasswordForm } from './change-password-form'

const navigate = vi.fn()
const resetMock = vi.fn()
const apiRequestMock = vi.fn()
const toastSuccessMock = vi.fn()

vi.mock('sonner', () => ({
  toast: {
    success: (...args: unknown[]) => toastSuccessMock(...args),
  },
}))

vi.mock('@/lib/api-client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/api-client')>()
  return {
    ...actual,
    apiRequest: (...args: unknown[]) => apiRequestMock(...args),
  }
})

vi.mock('@/stores/auth-store', () => ({
  useAuthStore: (selector: (s: unknown) => unknown) =>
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
    useNavigate: () => navigate,
  }
})

function renderForm() {
  const client = new QueryClient({
    defaultOptions: { mutations: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>
      <ChangePasswordForm />
    </QueryClientProvider>
  )
}

describe('ChangePasswordForm', () => {
  beforeEach(async () => {
    vi.clearAllMocks()
    await setAppLocale('en-US')
    apiRequestMock.mockResolvedValue(undefined)
  })

  it('validates unchanged and mismatched passwords in en-US', async () => {
    const screen = await renderForm()

    await userEvent.fill(
      screen.getByLabelText(/^Current Password$/i),
      'SamePass!1'
    )
    await userEvent.fill(screen.getByLabelText(/^New Password$/i), 'SamePass!1')
    await userEvent.fill(
      screen.getByLabelText(/^Confirm New Password$/i),
      'Different!2'
    )
    await userEvent.click(
      screen.getByRole('button', { name: /^Update Password$/i })
    )

    await expect
      .element(
        screen.getByText(
          'New password must be different from your current password.'
        )
      )
      .toBeInTheDocument()
    await expect
      .element(screen.getByText("New passwords don't match."))
      .toBeInTheDocument()
    expect(apiRequestMock).not.toHaveBeenCalled()
  })

  it('validates minimum length in zh-CN', async () => {
    await setAppLocale('zh-CN')
    const screen = await renderForm()

    await userEvent.fill(screen.getByLabelText(/^当前密码$/i), 'OldPass!123')
    await userEvent.fill(screen.getByLabelText(/^新密码$/i), 'short')
    await userEvent.fill(screen.getByLabelText(/^确认新密码$/i), 'short')
    await userEvent.click(screen.getByRole('button', { name: /^更新密码$/i }))

    await expect
      .element(screen.getByText('新密码长度至少为 8 位。'))
      .toBeInTheDocument()
    expect(apiRequestMock).not.toHaveBeenCalled()
  })

  it('submits PUT /auth/me/password, resets auth, and redirects to sign-in', async () => {
    const screen = await renderForm()

    const currentPassword = '𐐀'.repeat(65)
    await userEvent.fill(
      screen.getByLabelText(/^Current Password$/i),
      currentPassword
    )
    await userEvent.fill(
      screen.getByLabelText(/^New Password$/i),
      'BrandNewPass!2'
    )
    await userEvent.fill(
      screen.getByLabelText(/^Confirm New Password$/i),
      'BrandNewPass!2'
    )
    await userEvent.click(
      screen.getByRole('button', { name: /^Update Password$/i })
    )

    await vi.waitFor(() =>
      expect(apiRequestMock).toHaveBeenCalledWith('/auth/me/password', {
        method: 'PUT',
        body: JSON.stringify({
          current_password: currentPassword,
          new_password: 'BrandNewPass!2',
        }),
      })
    )
    await vi.waitFor(() => expect(resetMock).toHaveBeenCalledOnce())
    await vi.waitFor(() =>
      expect(toastSuccessMock).toHaveBeenCalledWith(
        'Password updated. Please sign in again.'
      )
    )
    await vi.waitFor(() =>
      expect(navigate).toHaveBeenCalledWith({ to: '/sign-in', replace: true })
    )
  })
})
