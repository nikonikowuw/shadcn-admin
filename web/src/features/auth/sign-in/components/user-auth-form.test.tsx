import { setAppLocale } from '@/i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render, type RenderResult } from 'vitest-browser-react'
import { type Locator, userEvent } from 'vitest/browser'
import { ApiError } from '@/lib/api-client'
import { UserAuthForm } from './user-auth-form'

const navigate = vi.fn()
const loginMock = vi.fn(async ({ email }: { email: string }) => ({
  id: 'user-1',
  email,
  display_name: 'Alice',
  role: 'user',
}))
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
      login: loginMock,
    },
  }),
}))

vi.mock('@tanstack/react-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@tanstack/react-router')>()
  return {
    ...actual,
    useNavigate: () => navigate,
    Link: ({
      children,
      to,
      className,
      ...rest
    }: {
      children?: React.ReactNode
      to: string
      className?: string
    }) => (
      <a href={to} className={className} {...rest}>
        {children}
      </a>
    ),
  }
})

describe('UserAuthForm', () => {
  describe('Rendering without redirectTo', () => {
    let screen: RenderResult
    let emailInput: Locator
    let passwordInput: Locator
    let signInButton: Locator

    beforeEach(async () => {
      vi.clearAllMocks()
      await setAppLocale('en-US')
      screen = await render(<UserAuthForm />)
      emailInput = screen.getByRole('textbox', { name: /^Email$/i })
      passwordInput = screen.getByLabelText(/^Password$/i)
      signInButton = screen.getByRole('button', { name: /^Sign in$/i })
    })

    it('renders fields and submit button without dead OAuth buttons', async () => {
      await expect.element(emailInput).toBeInTheDocument()
      await expect.element(emailInput).not.toHaveAttribute('aria-describedby')
      await expect.element(passwordInput).toBeInTheDocument()
      await expect
        .element(passwordInput)
        .not.toHaveAttribute('aria-describedby')
      await expect.element(signInButton).toBeInTheDocument()
      await expect
        .element(screen.getByRole('button', { name: /GitHub/i }))
        .not.toBeInTheDocument()
    })

    it('shows validation messages when submitting empty form', async () => {
      await userEvent.click(signInButton)

      await expect
        .element(screen.getByText('Please enter your email.'))
        .toBeInTheDocument()
      await expect
        .element(screen.getByText('Please enter your password.'))
        .toBeInTheDocument()
    })

    it('authenticates and navigates to default route on success', async () => {
      await userEvent.fill(emailInput, ' a@b.com ')
      await userEvent.fill(passwordInput, '123456')

      await userEvent.click(signInButton)

      await vi.waitFor(() =>
        expect(loginMock).toHaveBeenCalledWith({
          email: 'a@b.com',
          password: '123456',
        })
      )
      await vi.waitFor(() =>
        expect(navigate).toHaveBeenCalledWith({ to: '/', replace: true })
      )
    })

    it('accepts a password containing 65 supplementary Unicode characters', async () => {
      const password = '𐐀'.repeat(65)
      await userEvent.fill(emailInput, 'a@b.com')
      await userEvent.fill(passwordInput, password)
      await userEvent.click(signInButton)

      await vi.waitFor(() =>
        expect(loginMock).toHaveBeenCalledWith({ email: 'a@b.com', password })
      )
    })

    it('maps VALIDATION_FAILED field errors onto form inputs', async () => {
      loginMock.mockRejectedValueOnce(
        new ApiError(422, {
          code: 'VALIDATION_FAILED',
          message: 'Validation failed',
          details: [{ field: 'email', tag: 'email', message: 'Invalid email' }],
        })
      )

      await userEvent.fill(emailInput, 'a@b.com')
      await userEvent.fill(passwordInput, '12345678')
      await userEvent.click(signInButton)

      await expect
        .element(screen.getByText('Invalid email'))
        .toBeInTheDocument()
      expect(toastErrorMock).not.toHaveBeenCalled()
    })

    it('delegates ApiError to unified handler with requestId', async () => {
      loginMock.mockRejectedValueOnce(
        new ApiError(
          401,
          {
            code: 'AUTH_INVALID_CREDENTIALS',
            message: 'Invalid credentials',
          },
          'req-123'
        )
      )

      await userEvent.fill(emailInput, 'a@b.com')
      await userEvent.fill(passwordInput, '12345678')
      await userEvent.click(signInButton)

      await vi.waitFor(() =>
        expect(toastErrorMock).toHaveBeenCalledWith(
          'Invalid email or password',
          {
            id: 'server-error:401:AUTH_INVALID_CREDENTIALS:Invalid email or password',
            description: 'Request ID: req-123',
          }
        )
      )
      await expect
        .element(screen.getByRole('alert'))
        .toHaveTextContent('Invalid email or password')
    })
  })

  it('shows localized validation messages in zh-CN', async () => {
    vi.clearAllMocks()
    await setAppLocale('zh-CN')
    const screen = await render(<UserAuthForm />)

    await userEvent.click(screen.getByRole('button', { name: /^登录$/i }))

    await expect
      .element(screen.getByText('请输入邮箱地址。'))
      .toBeInTheDocument()
    await expect.element(screen.getByText('请输入密码。')).toBeInTheDocument()
  })

  it('navigates to safe relative redirectTo when provided', async () => {
    vi.clearAllMocks()
    await setAppLocale('en-US')

    const { getByRole, getByLabelText } = await render(
      <UserAuthForm redirectTo='/settings' />
    )

    await userEvent.fill(getByRole('textbox', { name: /Email/i }), 'a@b.com')
    await userEvent.fill(getByLabelText('Password'), '12345678')
    await userEvent.click(getByRole('button', { name: /Sign in/i }))

    await vi.waitFor(() =>
      expect(navigate).toHaveBeenCalledWith({
        to: '/settings',
        replace: true,
      })
    )
  })

  it('blocks external or protocol-relative redirectTo values', async () => {
    vi.clearAllMocks()
    await setAppLocale('en-US')

    const { getByRole, getByLabelText } = await render(
      <UserAuthForm redirectTo='//evil.example/phish' />
    )

    await userEvent.fill(getByRole('textbox', { name: /Email/i }), 'a@b.com')
    await userEvent.fill(getByLabelText('Password'), '12345678')
    await userEvent.click(getByRole('button', { name: /Sign in/i }))

    await vi.waitFor(() =>
      expect(navigate).toHaveBeenCalledWith({
        to: '/',
        replace: true,
      })
    )
  })
})
