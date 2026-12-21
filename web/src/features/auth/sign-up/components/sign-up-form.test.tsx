import { setAppLocale } from '@/i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render, type RenderResult } from 'vitest-browser-react'
import { type Locator, userEvent } from 'vitest/browser'
import { ApiError } from '@/lib/api-client'
import { SignUpForm } from './sign-up-form'

const navigate = vi.fn()
const registerMock = vi.fn(
  async ({ email, display_name }: { email: string; display_name: string }) => ({
    id: 'user-1',
    email,
    display_name,
    role: 'user',
  })
)
const toastErrorMock = vi.fn()
const toastSuccessMock = vi.fn()

vi.mock('sonner', () => ({
  toast: {
    error: (...args: unknown[]) => toastErrorMock(...args),
    success: (...args: unknown[]) => toastSuccessMock(...args),
  },
}))

vi.mock('@/stores/auth-store', () => ({
  useAuthStore: () => ({
    auth: {
      register: registerMock,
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

describe('SignUpForm', () => {
  let screen: RenderResult
  let emailInput: Locator
  let displayNameInput: Locator
  let passwordInput: Locator
  let confirmPasswordInput: Locator
  let submitButton: Locator

  beforeEach(async () => {
    vi.clearAllMocks()
    await setAppLocale('en-US')

    screen = await render(<SignUpForm />)
    emailInput = screen.getByRole('textbox', { name: /^Email$/i })
    displayNameInput = screen.getByRole('textbox', { name: /^Display Name$/i })
    passwordInput = screen.getByLabelText(/^Password$/i)
    confirmPasswordInput = screen.getByLabelText(/^Confirm Password$/i)
    submitButton = screen.getByRole('button', { name: /^Create Account$/i })
  })

  it('renders fields and submit button without dead OAuth buttons', async () => {
    await expect.element(emailInput).toBeInTheDocument()
    await expect.element(displayNameInput).toBeInTheDocument()
    await expect.element(passwordInput).toBeInTheDocument()
    await expect.element(confirmPasswordInput).toBeInTheDocument()
    await expect.element(submitButton).toBeInTheDocument()
    await expect
      .element(screen.getByRole('button', { name: /GitHub/i }))
      .not.toBeInTheDocument()
  })

  it('shows validation messages when submitting empty form', async () => {
    await userEvent.click(submitButton)

    await expect
      .element(screen.getByText('Please enter your email.'))
      .toBeInTheDocument()
    await expect
      .element(screen.getByText('Please enter your display name.'))
      .toBeInTheDocument()
    await expect
      .element(screen.getByText('Please enter your password.'))
      .toBeInTheDocument()
    await expect
      .element(screen.getByText('Please confirm your password.'))
      .toBeInTheDocument()
  })

  it('enforces minimum 8 character password matching backend contract', async () => {
    await userEvent.fill(emailInput, 'alice@example.com')
    await userEvent.fill(displayNameInput, 'Alice')
    await userEvent.fill(passwordInput, '1234567')
    await userEvent.fill(confirmPasswordInput, '1234567')

    await userEvent.click(submitButton)

    await expect
      .element(screen.getByText('Password must be at least 8 characters long.'))
      .toBeInTheDocument()
    expect(registerMock).not.toHaveBeenCalled()
  })

  it('shows a mismatch error when passwords do not match', async () => {
    await userEvent.fill(emailInput, 'a@b.com')
    await userEvent.fill(displayNameInput, 'Alice')
    await userEvent.fill(passwordInput, '12345678')
    await userEvent.fill(confirmPasswordInput, '87654321')

    await userEvent.click(submitButton)
    await expect
      .element(screen.getByText("Passwords don't match."))
      .toBeInTheDocument()
  })

  it('registers account and navigates home on submit', async () => {
    await userEvent.fill(emailInput, ' alice@example.com ')
    await userEvent.fill(displayNameInput, ' Alice Wang ')
    await userEvent.fill(passwordInput, '12345678')
    await userEvent.fill(confirmPasswordInput, '12345678')

    await userEvent.click(submitButton)

    await vi.waitFor(() =>
      expect(registerMock).toHaveBeenCalledWith({
        email: 'alice@example.com',
        password: '12345678',
        display_name: 'Alice Wang',
      })
    )
    await vi.waitFor(() =>
      expect(navigate).toHaveBeenCalledWith({ to: '/', replace: true })
    )
  })

  it('shows unified error toast when email already exists', async () => {
    registerMock.mockRejectedValueOnce(
      new ApiError(
        409,
        {
          code: 'AUTH_EMAIL_ALREADY_EXISTS',
          message: 'Email already exists',
        },
        'req-456'
      )
    )

    await userEvent.fill(emailInput, 'alice@example.com')
    await userEvent.fill(displayNameInput, 'Alice')
    await userEvent.fill(passwordInput, '12345678')
    await userEvent.fill(confirmPasswordInput, '12345678')
    await userEvent.click(submitButton)

    await vi.waitFor(() =>
      expect(toastErrorMock).toHaveBeenCalledWith(
        'An account with this email already exists',
        {
          id: 'server-error:409:AUTH_EMAIL_ALREADY_EXISTS:An account with this email already exists',
          description: 'Request ID: req-456',
        }
      )
    )
  })

  it('shows localized validation messages in zh-CN', async () => {
    await screen.unmount()
    await setAppLocale('zh-CN')
    const zhScreen = await render(<SignUpForm />)

    await userEvent.click(zhScreen.getByRole('button', { name: /^注册账号$/i }))

    await expect
      .element(zhScreen.getByText('请输入邮箱地址。'))
      .toBeInTheDocument()
    await expect
      .element(zhScreen.getByText('请输入显示名称。'))
      .toBeInTheDocument()
  })
})
