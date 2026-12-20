import { setAppLocale } from '@/i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import type { UserItem } from '../../api'
import { ResetPasswordDialog } from './user-dialogs'

const targetUser: UserItem = {
  id: 'user-1',
  email: 'bob@example.com',
  display_name: 'Bob',
  role: 'user',
  role_codes: ['user'],
  status: 'active',
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

describe('ResetPasswordDialog', () => {
  beforeEach(async () => {
    vi.clearAllMocks()
    await setAppLocale('en-US')
  })

  it('validates minimum length and password confirmation mismatch', async () => {
    const onSubmit = vi.fn()
    const screen = await render(
      <ResetPasswordDialog
        user={targetUser}
        onClose={vi.fn()}
        isPending={false}
        onSubmit={onSubmit}
      />
    )

    await expect
      .element(screen.getByText(/bob@example\.com/i))
      .toBeInTheDocument()

    await userEvent.fill(screen.getByLabelText(/^New Password$/i), '1234567')
    await userEvent.fill(
      screen.getByLabelText(/^Confirm Password$/i),
      '7654321'
    )
    await userEvent.click(
      screen.getByRole('button', { name: /^Reset Password$/i })
    )

    await expect
      .element(screen.getByText('Password must be at least 8 characters.'))
      .toBeInTheDocument()
    await expect
      .element(screen.getByText("Passwords don't match."))
      .toBeInTheDocument()
    expect(onSubmit).not.toHaveBeenCalled()
  })

  it('validates on first blur and clears errors immediately while editing', async () => {
    const onSubmit = vi.fn()
    const screen = await render(
      <ResetPasswordDialog
        user={targetUser}
        onClose={vi.fn()}
        isPending={false}
        onSubmit={onSubmit}
      />
    )

    const newPasswordInput = screen.getByLabelText(/^New Password$/i)
    const confirmPasswordInput = screen.getByLabelText(/^Confirm Password$/i)

    await userEvent.fill(newPasswordInput, '1234567')
    await expect
      .element(screen.getByText('Password must be at least 8 characters.'))
      .not.toBeInTheDocument()
    await userEvent.tab()
    await expect
      .element(screen.getByText('Password must be at least 8 characters.'))
      .toBeInTheDocument()

    await userEvent.fill(confirmPasswordInput, 'ValidPass!123')
    await expect
      .element(screen.getByText("Passwords don't match."))
      .not.toBeInTheDocument()
    await userEvent.tab()
    await expect
      .element(screen.getByText("Passwords don't match."))
      .toBeInTheDocument()

    // Fix new_password without blurring again to confirm immediate cross-field recovery
    await userEvent.clear(newPasswordInput)
    await userEvent.fill(newPasswordInput, 'ValidPass!123')

    await expect
      .element(screen.getByText('Password must be at least 8 characters.'))
      .not.toBeInTheDocument()
    await expect
      .element(screen.getByText("Passwords don't match."))
      .not.toBeInTheDocument()
    expect(onSubmit).not.toHaveBeenCalled()
  })

  it('submits validated new_password for target user', async () => {
    const onSubmit = vi.fn()
    const screen = await render(
      <ResetPasswordDialog
        user={targetUser}
        onClose={vi.fn()}
        isPending={false}
        onSubmit={onSubmit}
      />
    )

    await userEvent.fill(
      screen.getByLabelText(/^New Password$/i),
      'AdminReset!123'
    )
    await userEvent.fill(
      screen.getByLabelText(/^Confirm Password$/i),
      'AdminReset!123'
    )
    await userEvent.click(
      screen.getByRole('button', { name: /^Reset Password$/i })
    )

    await vi.waitFor(() =>
      expect(onSubmit).toHaveBeenCalledWith('user-1', {
        new_password: 'AdminReset!123',
      })
    )
  })

  it('renders localized zh-CN validation messages', async () => {
    await setAppLocale('zh-CN')
    const screen = await render(
      <ResetPasswordDialog
        user={targetUser}
        onClose={vi.fn()}
        isPending={false}
        onSubmit={vi.fn()}
      />
    )

    await userEvent.click(screen.getByRole('button', { name: /^确认重置$/i }))

    await expect.element(screen.getByText('请输入密码。')).toBeInTheDocument()
    await expect
      .element(screen.getByText('请再次确认新密码。'))
      .toBeInTheDocument()
  })

  it('enforces the dynamic password minimum length from public config', async () => {
    const onSubmit = vi.fn()
    const screen = await render(
      <ResetPasswordDialog
        user={targetUser}
        onClose={vi.fn()}
        isPending={false}
        passwordMinLength={12}
        onSubmit={onSubmit}
      />
    )

    await userEvent.fill(screen.getByLabelText(/^New Password$/i), 'short-1234')
    await userEvent.fill(
      screen.getByLabelText(/^Confirm Password$/i),
      'short-1234'
    )
    await userEvent.click(
      screen.getByRole('button', { name: /^Reset Password$/i })
    )

    await expect
      .element(screen.getByText('Password must be at least 12 characters.'))
      .toBeInTheDocument()
    expect(onSubmit).not.toHaveBeenCalled()
  })

  it('enforces dynamic password complexity requirements', async () => {
    const onSubmit = vi.fn()
    const screen = await render(
      <ResetPasswordDialog
        user={targetUser}
        onClose={vi.fn()}
        isPending={false}
        passwordPolicy={{
          minLength: 8,
          requireUppercase: true,
          requireLowercase: true,
          requireDigit: true,
          requireSymbol: true,
        }}
        onSubmit={onSubmit}
      />
    )

    await userEvent.fill(screen.getByLabelText(/^New Password$/i), 'weakpass')
    await userEvent.fill(
      screen.getByLabelText(/^Confirm Password$/i),
      'weakpass'
    )
    await userEvent.click(
      screen.getByRole('button', { name: /^Reset Password$/i })
    )

    await expect
      .element(
        screen.getByText('Password must contain at least one uppercase letter.')
      )
      .toBeInTheDocument()
    expect(onSubmit).not.toHaveBeenCalled()
  })
})
