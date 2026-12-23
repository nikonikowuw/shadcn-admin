import { useState } from 'react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { setAppLocale } from '@/i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import { ApiError } from '@/lib/api-client'
import type { RoleItem, UserItem } from '../api'
import {
  AssignUserRolesDialog,
  CreateUserDialog,
  EditUserDialog,
} from './components/user-dialogs'
import { SystemUsersPage } from './index'

const {
  listUsersMock,
  createUserMock,
  updateUserMock,
  deleteUserMock,
  getUserRolesMock,
  setUserRolesMock,
  resetUserPasswordMock,
  revokeUserSessionsMock,
  listRolesMock,
  handleClientErrorMock,
  toastSuccessMock,
  toastErrorMock,
  authState,
  passwordPolicy,
} = vi.hoisted(() => ({
  listUsersMock: vi.fn(),
  createUserMock: vi.fn(),
  updateUserMock: vi.fn(),
  deleteUserMock: vi.fn(),
  getUserRolesMock: vi.fn(),
  setUserRolesMock: vi.fn(),
  resetUserPasswordMock: vi.fn(),
  revokeUserSessionsMock: vi.fn(),
  listRolesMock: vi.fn(),
  handleClientErrorMock: vi.fn(),
  toastSuccessMock: vi.fn(),
  toastErrorMock: vi.fn(),
  authState: {
    id: 'current-user',
    roles: [] as string[],
    permissions: [] as string[],
  },
  passwordPolicy: {
    passwordMinLength: 8,
  },
}))

vi.mock('sonner', async (importOriginal) => {
  const actual = await importOriginal<typeof import('sonner')>()
  return {
    ...actual,
    toast: {
      ...actual.toast,
      success: (...args: unknown[]) => toastSuccessMock(...args),
      error: (...args: unknown[]) => toastErrorMock(...args),
    },
  }
})

vi.mock('@/lib/query-client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/query-client')>()
  return {
    ...actual,
    handleClientError: (...args: unknown[]) => handleClientErrorMock(...args),
  }
})

vi.mock('../api', () => ({
  systemApi: {
    listUsers: (...args: unknown[]) => listUsersMock(...args),
    createUser: (...args: unknown[]) => createUserMock(...args),
    updateUser: (...args: unknown[]) => updateUserMock(...args),
    deleteUser: (...args: unknown[]) => deleteUserMock(...args),
    getUserRoles: (...args: unknown[]) => getUserRolesMock(...args),
    setUserRoles: (...args: unknown[]) => setUserRolesMock(...args),
    resetUserPassword: (...args: unknown[]) => resetUserPasswordMock(...args),
    revokeUserSessions: (...args: unknown[]) => revokeUserSessionsMock(...args),
    listRoles: (...args: unknown[]) => listRolesMock(...args),
  },
}))

vi.mock('@tanstack/react-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@tanstack/react-router')>()
  return {
    ...actual,
    useNavigate: () => vi.fn(),
    useRouter: () => ({ history: { go: vi.fn() } }),
  }
})

vi.mock('@/hooks/use-public-configs', async (importOriginal) => {
  const actual =
    await importOriginal<typeof import('@/hooks/use-public-configs')>()
  return {
    ...actual,
    usePublicConfigs: () => ({
      siteName: 'Tianshu',
      registrationEnabled: true,
      passwordMinLength: passwordPolicy.passwordMinLength,
      passwordPolicy: {
        minLength: passwordPolicy.passwordMinLength,
        requireUppercase: false,
        requireLowercase: false,
        requireDigit: false,
        requireSymbol: false,
      },
      isLoading: false,
    }),
  }
})

vi.mock('@/stores/auth-store', () => {
  const getState = () => ({ auth: { user: authState } })
  return {
    useAuthStore: Object.assign(
      (selector: (state: ReturnType<typeof getState>) => unknown) =>
        selector(getState()),
      { getState }
    ),
  }
})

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

const sampleUsers: UserItem[] = [
  {
    id: 'user-1',
    email: 'alice@example.com',
    display_name: 'Alice',
    role: 'admin',
    role_codes: ['admin', 'viewer'],
    status: 'active',
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  },
  {
    id: 'user-2',
    email: 'bob@example.com',
    display_name: 'Bob',
    role: 'user',
    role_codes: ['user'],
    status: 'disabled',
    created_at: '2026-01-02T00:00:00Z',
    updated_at: '2026-01-02T00:00:00Z',
  },
]

const sampleRoles: RoleItem[] = [
  {
    id: 'role-admin',
    code: 'admin',
    name: 'Admin',
    description: 'Administrator',
    is_system: true,
    status: 'active',
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  },
  {
    id: 'role-viewer',
    code: 'viewer',
    name: 'Viewer',
    description: 'Read only',
    is_system: false,
    status: 'active',
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  },
]

const sampleDisabledRole: RoleItem = {
  id: 'role-legacy',
  code: 'legacy',
  name: 'Legacy',
  description: 'Deprecated role',
  is_system: false,
  status: 'disabled',
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

function createTestQueryClient() {
  return new QueryClient({
    defaultOptions: {
      queries: {
        retry: false,
      },
    },
  })
}

describe('CreateUserDialog', () => {
  beforeEach(async () => {
    vi.clearAllMocks()
    await setAppLocale('en-US')
  })

  it('validates fields and resets sensitive inputs when closed and reopened', async () => {
    const onSubmit = vi.fn()

    function Harness() {
      const [open, setOpen] = useState(true)
      return (
        <div>
          <button type='button' onClick={() => setOpen(true)}>
            Reopen
          </button>
          <CreateUserDialog
            open={open}
            onOpenChange={setOpen}
            isPending={false}
            onSubmit={onSubmit}
          />
        </div>
      )
    }

    const screen = await render(<Harness />)

    await userEvent.click(screen.getByRole('button', { name: 'Create' }))
    await expect
      .element(screen.getByText('Please enter an email address.'))
      .toBeInTheDocument()
    await expect
      .element(screen.getByText('Please enter a display name.'))
      .toBeInTheDocument()
    await expect
      .element(screen.getByText('Please enter a password.'))
      .toBeInTheDocument()
    expect(onSubmit).not.toHaveBeenCalled()

    await userEvent.fill(screen.getByLabelText('Email'), 'new@example.com')
    await userEvent.fill(screen.getByLabelText('Display Name'), 'New User')
    await userEvent.fill(screen.getByLabelText('Password'), 'secret-12345')

    await userEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    await userEvent.click(screen.getByRole('button', { name: 'Reopen' }))

    await expect.element(screen.getByLabelText('Email')).toHaveValue('')
    await expect.element(screen.getByLabelText('Display Name')).toHaveValue('')
    await expect.element(screen.getByLabelText('Password')).toHaveValue('')
  })

  it('validates fields on first blur and clears errors immediately while editing', async () => {
    const onSubmit = vi.fn()
    const screen = await render(
      <CreateUserDialog
        open
        onOpenChange={vi.fn()}
        isPending={false}
        onSubmit={onSubmit}
      />
    )

    const emailInput = screen.getByLabelText('Email')
    const displayNameInput = screen.getByLabelText('Display Name')
    const passwordInput = screen.getByLabelText('Password')

    await userEvent.fill(emailInput, 'not-an-email')
    await expect
      .element(screen.getByText('Please enter a valid email address.'))
      .not.toBeInTheDocument()
    await userEvent.tab()
    await expect
      .element(screen.getByText('Please enter a valid email address.'))
      .toBeInTheDocument()

    await userEvent.clear(displayNameInput)
    await userEvent.tab()
    await expect
      .element(screen.getByText('Please enter a display name.'))
      .toBeInTheDocument()

    await userEvent.fill(passwordInput, '12345')
    await userEvent.tab()
    await expect
      .element(screen.getByText('Password must be at least 8 characters.'))
      .toBeInTheDocument()

    // Clear without blurring again to verify immediate recovery after touch
    await userEvent.clear(emailInput)
    await userEvent.fill(emailInput, 'valid@example.com')
    await expect
      .element(screen.getByText('Please enter a valid email address.'))
      .not.toBeInTheDocument()
    expect(onSubmit).not.toHaveBeenCalled()
  })

  it('enforces the dynamic password minimum length from public config', async () => {
    const onSubmit = vi.fn()
    const screen = await render(
      <CreateUserDialog
        open
        onOpenChange={vi.fn()}
        isPending={false}
        passwordMinLength={12}
        onSubmit={onSubmit}
      />
    )

    await userEvent.fill(screen.getByLabelText('Email'), 'new@example.com')
    await userEvent.fill(screen.getByLabelText('Display Name'), 'New User')
    await userEvent.fill(screen.getByLabelText('Password'), 'short-1234')
    await userEvent.click(screen.getByRole('button', { name: 'Create' }))

    await expect
      .element(screen.getByText('Password must be at least 12 characters.'))
      .toBeInTheDocument()
    expect(onSubmit).not.toHaveBeenCalled()
  })
})

describe('EditUserDialog', () => {
  beforeEach(async () => {
    vi.clearAllMocks()
    await setAppLocale('en-US')
  })

  it('submits updated display name and status via shadcn Select', async () => {
    const onSubmit = vi.fn()
    const screen = await render(
      <EditUserDialog
        user={sampleUsers[0]}
        onClose={vi.fn()}
        isPending={false}
        onSubmit={onSubmit}
      />
    )

    const nameInput = screen.getByLabelText('Display Name')
    await userEvent.clear(nameInput)
    await userEvent.fill(nameInput, 'Alice Updated')
    await userEvent.click(screen.getByRole('combobox'))
    await userEvent.click(screen.getByRole('option', { name: 'Disabled' }))
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))

    await vi.waitFor(() =>
      expect(onSubmit).toHaveBeenCalledWith('user-1', {
        display_name: 'Alice Updated',
        status: 'disabled',
      })
    )
  })

  it('validates display name on first blur and clears immediately while typing', async () => {
    const onSubmit = vi.fn()
    const screen = await render(
      <EditUserDialog
        user={sampleUsers[0]}
        onClose={vi.fn()}
        isPending={false}
        onSubmit={onSubmit}
      />
    )

    const nameInput = screen.getByLabelText('Display Name')
    await userEvent.clear(nameInput)
    await expect
      .element(screen.getByText('Please enter a display name.'))
      .not.toBeInTheDocument()
    await userEvent.tab()

    await expect
      .element(screen.getByText('Please enter a display name.'))
      .toBeInTheDocument()

    await userEvent.fill(nameInput, 'Alice Updated')
    await expect
      .element(screen.getByText('Please enter a display name.'))
      .not.toBeInTheDocument()
    expect(onSubmit).not.toHaveBeenCalled()
  })

  it('locks the status selector when editing the current account', async () => {
    const screen = await render(
      <EditUserDialog
        user={sampleUsers[0]}
        isSelf
        onClose={vi.fn()}
        isPending={false}
        onSubmit={vi.fn()}
      />
    )

    await expect.element(screen.getByRole('combobox')).toBeDisabled()
    await expect
      .element(screen.getByText('You cannot disable your own account.'))
      .toBeInTheDocument()
  })
})

describe('AssignUserRolesDialog', () => {
  beforeEach(async () => {
    vi.clearAllMocks()
    await setAppLocale('en-US')
  })

  it('disables Save Roles while loading or errored', async () => {
    const loadingScreen = await render(
      <AssignUserRolesDialog
        user={sampleUsers[0]}
        roles={[]}
        initialRoleIds={undefined}
        isLoading
        rolesError={false}
        rolesDenied={false}
        userRolesError={false}
        onClose={vi.fn()}
        isPending={false}
        onSave={vi.fn()}
      />
    )

    await expect
      .element(loadingScreen.getByText('Loading...'))
      .toBeInTheDocument()
    await expect
      .element(loadingScreen.getByRole('button', { name: 'Save Roles' }))
      .toBeDisabled()

    await loadingScreen.unmount()

    const errorScreen = await render(
      <AssignUserRolesDialog
        user={sampleUsers[0]}
        roles={sampleRoles}
        initialRoleIds={undefined}
        isLoading={false}
        rolesError={false}
        rolesDenied={false}
        userRolesError
        onClose={vi.fn()}
        isPending={false}
        onSave={vi.fn()}
      />
    )

    await expect
      .element(errorScreen.getByText('Failed to load user roles.'))
      .toBeInTheDocument()
    await expect
      .element(errorScreen.getByRole('button', { name: 'Save Roles' }))
      .toBeDisabled()

    await errorScreen.unmount()

    const deniedScreen = await render(
      <AssignUserRolesDialog
        user={sampleUsers[0]}
        roles={[]}
        initialRoleIds={undefined}
        isLoading={false}
        rolesError={false}
        rolesDenied
        userRolesError={false}
        onClose={vi.fn()}
        isPending={false}
        onSave={vi.fn()}
      />
    )

    await expect
      .element(
        deniedScreen.getByText(
          'You do not have permission to view roles (role:read).'
        )
      )
      .toBeInTheDocument()

    await deniedScreen.unmount()

    const rolesFailedScreen = await render(
      <AssignUserRolesDialog
        user={sampleUsers[0]}
        roles={[]}
        initialRoleIds={undefined}
        isLoading={false}
        rolesError
        rolesDenied={false}
        userRolesError={false}
        onClose={vi.fn()}
        isPending={false}
        onSave={vi.fn()}
      />
    )

    await expect
      .element(rolesFailedScreen.getByText('Failed to load roles.'))
      .toBeInTheDocument()
  })

  it('disables Save Roles until the selection changes and blocks assigning disabled roles', async () => {
    const onSave = vi.fn()
    const screen = await render(
      <AssignUserRolesDialog
        user={sampleUsers[0]}
        roles={[...sampleRoles, sampleDisabledRole]}
        initialRoleIds={['role-viewer']}
        isLoading={false}
        rolesError={false}
        rolesDenied={false}
        userRolesError={false}
        onClose={vi.fn()}
        isPending={false}
        onSave={onSave}
      />
    )

    const saveButton = screen.getByRole('button', { name: 'Save Roles' })
    await expect.element(saveButton).toBeDisabled()
    await expect
      .element(screen.getByRole('checkbox', { name: 'Legacy' }))
      .toBeDisabled()

    await userEvent.click(screen.getByRole('checkbox', { name: 'Admin' }))
    await expect.element(saveButton).toBeEnabled()
    await userEvent.click(saveButton)

    await vi.waitFor(() =>
      expect(onSave).toHaveBeenCalledWith('user-1', [
        'role-viewer',
        'role-admin',
      ])
    )
  })
})

describe('SystemUsersPage', () => {
  beforeEach(async () => {
    vi.clearAllMocks()
    await setAppLocale('en-US')
    authState.id = 'current-user'
    authState.roles = []
    authState.permissions = []
    passwordPolicy.passwordMinLength = 8
    listUsersMock.mockResolvedValue({
      items: sampleUsers,
      pagination: { total: 2, page: 1, page_size: 20 },
    })
    listRolesMock.mockResolvedValue(sampleRoles)
  })

  it('does not fetch roles or render mutation actions for read-only viewers', async () => {
    authState.permissions = ['user:read']
    const queryClient = createTestQueryClient()

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemUsersPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('alice@example.com'))
      .toBeInTheDocument()
    expect(listRolesMock).not.toHaveBeenCalled()
    await expect
      .element(screen.getByRole('button', { name: 'New User' }))
      .not.toBeInTheDocument()
    await expect
      .element(screen.getByRole('button', { name: 'Actions' }))
      .not.toBeInTheDocument()
    await expect
      .element(screen.getByRole('checkbox', { name: 'Select row' }))
      .not.toBeInTheDocument()
  })

  it('renders the forbidden page and skips loading data without user:read', async () => {
    authState.permissions = []
    const queryClient = createTestQueryClient()

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemUsersPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('Access Forbidden'))
      .toBeInTheDocument()
    expect(listUsersMock).not.toHaveBeenCalled()
  })

  it('renders an error state with retry when the user list request fails', async () => {
    authState.permissions = ['user:read']
    listUsersMock
      .mockRejectedValueOnce(new Error('boom'))
      .mockResolvedValueOnce({
        items: sampleUsers,
        pagination: { total: 2, page: 1, page_size: 20 },
      })
    const queryClient = createTestQueryClient()

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemUsersPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('Failed to load users.'))
      .toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Retry' }))
    await expect
      .element(screen.getByText('alice@example.com'))
      .toBeInTheDocument()
  })

  it('displays every assigned role and sorts server-side through query params', async () => {
    authState.permissions = ['user:read']
    const queryClient = createTestQueryClient()

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemUsersPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('alice@example.com'))
      .toBeInTheDocument()
    await expect.element(screen.getByText('viewer')).toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Email' }))
    await userEvent.click(screen.getByRole('menuitem', { name: 'Asc' }))

    await vi.waitFor(() =>
      expect(listUsersMock).toHaveBeenLastCalledWith({
        search: undefined,
        status: undefined,
        sort: 'email',
        order: 'asc',
        page: 1,
        page_size: 20,
      })
    )

    await userEvent.click(screen.getByRole('button', { name: 'Created At' }))
    await userEvent.click(screen.getByRole('menuitem', { name: 'Desc' }))

    await vi.waitFor(() =>
      expect(listUsersMock).toHaveBeenLastCalledWith({
        search: undefined,
        status: undefined,
        sort: 'created_at',
        order: 'desc',
        page: 1,
        page_size: 20,
      })
    )

    await expect
      .element(screen.getByRole('button', { name: 'Display Name' }))
      .not.toBeInTheDocument()
    await expect
      .element(screen.getByRole('button', { name: 'Updated At' }))
      .not.toBeInTheDocument()
  })

  it('prevents stale role response race across user switches and supports status filtering', async () => {
    authState.permissions = [
      'user:read',
      'user:create',
      'user:update',
      'user:delete',
      'user:assign',
      'role:read',
    ]

    let resolveAlice!: (value: { role_ids: string[] }) => void
    const alicePromise = new Promise<{ role_ids: string[] }>((resolve) => {
      resolveAlice = resolve
    })

    getUserRolesMock.mockImplementation((id: string) => {
      if (id === 'user-1') return alicePromise
      return Promise.resolve({ role_ids: ['role-viewer'] })
    })
    setUserRolesMock.mockResolvedValue(undefined)

    const queryClient = createTestQueryClient()
    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemUsersPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('alice@example.com'))
      .toBeInTheDocument()

    // Open Alice's Assign Roles dialog while response is still pending
    await userEvent.click(
      screen.getByRole('button', { name: 'Actions' }).nth(0)
    )
    await userEvent.click(
      screen.getByRole('menuitem', { name: 'Assign Roles' })
    )

    await expect
      .element(screen.getByRole('button', { name: 'Save Roles' }))
      .toBeDisabled()

    // Close Alice and open Bob before Alice's request finishes
    await userEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    await expect.element(screen.getByRole('dialog')).not.toBeInTheDocument()
    await userEvent.click(
      screen.getByRole('button', { name: 'Actions' }).nth(1)
    )
    await userEvent.click(
      screen.getByRole('menuitem', { name: 'Assign Roles' })
    )

    await expect
      .element(screen.getByText('Viewer', { exact: true }))
      .toBeInTheDocument()

    // Resolve Alice's stale request after Bob's dialog is already open
    resolveAlice({ role_ids: ['role-admin'] })

    // Assign an extra role for Bob, then confirm Alice's role did not leak into Bob
    await userEvent.click(screen.getByRole('checkbox', { name: 'Admin' }))
    await userEvent.click(screen.getByRole('button', { name: 'Save Roles' }))
    await vi.waitFor(() =>
      expect(setUserRolesMock).toHaveBeenCalledWith('user-2', [
        'role-viewer',
        'role-admin',
      ])
    )

    // Filter by status=disabled
    await userEvent.click(
      screen.getByRole('button', { name: 'Status' }).first()
    )
    await userEvent.click(screen.getByRole('option', { name: 'Disabled' }))

    await vi.waitFor(() =>
      expect(listUsersMock).toHaveBeenLastCalledWith({
        search: undefined,
        status: 'disabled',
        sort: undefined,
        order: undefined,
        page: 1,
        page_size: 20,
      })
    )
  })

  it('allows admins with user:update to force sign out a user', async () => {
    authState.permissions = ['user:read', 'user:update']
    revokeUserSessionsMock.mockResolvedValue(undefined)
    const queryClient = createTestQueryClient()

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemUsersPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('alice@example.com'))
      .toBeInTheDocument()

    await userEvent.click(
      screen.getByRole('button', { name: 'Actions' }).nth(0)
    )
    await userEvent.click(
      screen.getByRole('menuitem', { name: 'Force Sign Out' })
    )
    await expect
      .element(screen.getByText(/Revoke all active login sessions/i))
      .toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Sign Out User' }))

    await vi.waitFor(() =>
      expect(revokeUserSessionsMock).toHaveBeenCalledWith('user-1')
    )
  })

  it('disables destructive actions for the current account row', async () => {
    authState.id = 'user-1'
    authState.permissions = [
      'user:read',
      'user:update',
      'user:delete',
      'user:assign',
    ]
    const queryClient = createTestQueryClient()

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemUsersPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('alice@example.com'))
      .toBeInTheDocument()

    await userEvent.click(
      screen.getByRole('button', { name: 'Actions' }).nth(0)
    )
    await expect
      .element(screen.getByText('Current account'))
      .toBeInTheDocument()
    await expect
      .element(screen.getByRole('menuitem', { name: 'Delete' }))
      .toHaveAttribute('aria-disabled', 'true')
    await expect
      .element(screen.getByRole('menuitem', { name: 'Force Sign Out' }))
      .toHaveAttribute('aria-disabled', 'true')
    await expect
      .element(screen.getByRole('menuitem', { name: 'Assign Roles' }))
      .toHaveAttribute('aria-disabled', 'true')
    await expect
      .element(screen.getByRole('menuitem', { name: 'Edit' }))
      .not.toHaveAttribute('aria-disabled', 'true')
  })

  it('bulk updates selected users and excludes the current account from selection', async () => {
    authState.id = 'user-1'
    authState.permissions = ['user:read', 'user:update']
    updateUserMock.mockResolvedValue(sampleUsers[1])
    const queryClient = createTestQueryClient()

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemUsersPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('bob@example.com'))
      .toBeInTheDocument()

    const rowCheckboxes = screen.getByRole('checkbox', { name: 'Select row' })
    await expect.element(rowCheckboxes.nth(0)).toBeDisabled()
    await expect.element(rowCheckboxes.nth(1)).toBeEnabled()

    await userEvent.click(rowCheckboxes.nth(1))
    await userEvent.click(screen.getByRole('button', { name: 'Disable' }))

    await vi.waitFor(() =>
      expect(updateUserMock).toHaveBeenCalledWith('user-2', {
        status: 'disabled',
      })
    )
    expect(toastSuccessMock).toHaveBeenCalledWith('Processed 1 users.')
  })

  it('bulk deletes all rows on page 2 and returns to page 1 without refetching page 2', async () => {
    authState.permissions = ['user:read', 'user:delete']
    listUsersMock.mockImplementation((params: { page?: number }) => {
      if (params.page === 2) {
        return Promise.resolve({
          items: [sampleUsers[1]],
          pagination: { total: 21, page: 2, page_size: 20 },
        })
      }
      return Promise.resolve({
        items: sampleUsers,
        pagination: { total: 21, page: 1, page_size: 20 },
      })
    })
    deleteUserMock.mockResolvedValue(undefined)
    const queryClient = createTestQueryClient()

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemUsersPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('alice@example.com'))
      .toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: /Go to page 2/ }))
    await expect
      .element(screen.getByText('bob@example.com'))
      .toBeInTheDocument()
    const callsBeforeDelete = listUsersMock.mock.calls.length

    await userEvent.click(screen.getByRole('checkbox', { name: 'Select row' }))
    await userEvent.click(screen.getByRole('button', { name: 'Delete' }))
    await userEvent.click(
      screen.getByRole('alertdialog').getByRole('button', { name: 'Delete' })
    )

    await vi.waitFor(() => {
      expect(deleteUserMock).toHaveBeenCalledWith('user-2')
      expect(listUsersMock).toHaveBeenLastCalledWith(
        expect.objectContaining({ page: 1 })
      )
    })
    const callsAfterDelete = listUsersMock.mock.calls.slice(callsBeforeDelete)
    expect(callsAfterDelete.every(([params]) => params.page === 1)).toBe(true)
    expect(toastSuccessMock).toHaveBeenCalledWith('Processed 1 users.')
  })

  it('bulk revokes sessions and reports partial failures accurately', async () => {
    authState.permissions = ['user:read', 'user:update']
    revokeUserSessionsMock
      .mockResolvedValueOnce(undefined)
      .mockRejectedValueOnce(new Error('network error'))
    const queryClient = createTestQueryClient()

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemUsersPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('alice@example.com'))
      .toBeInTheDocument()

    await userEvent.click(screen.getByRole('checkbox', { name: 'Select all' }))
    await userEvent.click(
      screen.getByRole('button', { name: 'Force Sign Out' })
    )
    await userEvent.click(
      screen
        .getByRole('alertdialog')
        .getByRole('button', { name: 'Force Sign Out' })
    )

    await vi.waitFor(() => {
      expect(revokeUserSessionsMock).toHaveBeenCalledTimes(2)
      expect(toastErrorMock).toHaveBeenCalledWith('1 of 2 operations failed.')
    })
    const selectedRows = screen.getByRole('checkbox', { name: 'Select row' })
    await expect.element(selectedRows.nth(0)).not.toBeChecked()
    await expect.element(selectedRows.nth(1)).toBeChecked()
  })

  it('paces bulk updates and retries a rate-limited row after Retry-After', async () => {
    authState.permissions = ['user:read', 'user:update']
    const calls: { id: string; start: number }[] = []
    updateUserMock.mockImplementation(async (id: string) => {
      calls.push({ id, start: performance.now() })
      if (calls.length === 1) {
        throw new ApiError(
          429,
          { code: 'RATE_LIMITED', message: 'Wait' },
          undefined,
          '1'
        )
      }
      return sampleUsers.find((user) => user.id === id)
    })
    const screen = await render(
      <QueryClientProvider client={createTestQueryClient()}>
        <SystemUsersPage />
      </QueryClientProvider>
    )

    await userEvent.click(screen.getByRole('checkbox', { name: 'Select all' }))
    await userEvent.click(screen.getByRole('button', { name: 'Disable' }))

    await vi.waitFor(
      () => {
        expect(toastSuccessMock).toHaveBeenCalledWith('Processed 2 users.')
      },
      { timeout: 2500 }
    )
    expect(calls.map(({ id }) => id)).toEqual(['user-1', 'user-1', 'user-2'])
    expect(calls[1].start - calls[0].start).toBeGreaterThanOrEqual(950)
    expect(calls[2].start - calls[1].start).toBeGreaterThanOrEqual(90)
  })

  it('delegates 401 errors from bulk mutations to handleClientError', async () => {
    authState.permissions = ['user:read', 'user:update']
    const authError = new ApiError(401, {
      code: 'UNAUTHORIZED',
      message: 'Session expired',
    })
    updateUserMock.mockRejectedValue(authError)
    const queryClient = createTestQueryClient()

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemUsersPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('alice@example.com'))
      .toBeInTheDocument()

    await userEvent.click(
      screen.getByRole('checkbox', { name: 'Select row' }).nth(0)
    )
    await userEvent.click(screen.getByRole('button', { name: 'Disable' }))

    await vi.waitFor(() =>
      expect(handleClientErrorMock).toHaveBeenCalledWith(authError)
    )
    expect(toastErrorMock).not.toHaveBeenCalled()
  })

  it('waits for search debounce before resetting page 2 back to page 1', async () => {
    authState.permissions = ['user:read']
    listUsersMock.mockImplementation((params: { page?: number }) => {
      if (params.page === 2) {
        return Promise.resolve({
          items: [sampleUsers[1]],
          pagination: { total: 21, page: 2, page_size: 20 },
        })
      }
      return Promise.resolve({
        items: sampleUsers,
        pagination: { total: 21, page: 1, page_size: 20 },
      })
    })
    const queryClient = createTestQueryClient()

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemUsersPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('alice@example.com'))
      .toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: /Go to page 2/ }))
    await expect
      .element(screen.getByText('bob@example.com'))
      .toBeInTheDocument()
    const callsBeforeSearch = listUsersMock.mock.calls.length

    await userEvent.fill(
      screen.getByPlaceholder('Search by email or name...'),
      'bob'
    )

    await vi.waitFor(() =>
      expect(listUsersMock).toHaveBeenLastCalledWith(
        expect.objectContaining({ search: 'bob', page: 1 })
      )
    )
    const callsDuringSearch = listUsersMock.mock.calls.slice(callsBeforeSearch)
    expect(callsDuringSearch).toHaveLength(1)
    expect(callsDuringSearch[0][0]).toMatchObject({ search: 'bob', page: 1 })
  })

  it('immediately reflects saved roles when reopening Assign Roles', async () => {
    authState.permissions = ['user:read', 'user:assign', 'role:read']
    getUserRolesMock.mockResolvedValue({ role_ids: ['role-viewer'] })
    setUserRolesMock.mockResolvedValue(undefined)
    const queryClient = createTestQueryClient()

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemUsersPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('alice@example.com'))
      .toBeInTheDocument()

    await userEvent.click(
      screen.getByRole('button', { name: 'Actions' }).nth(0)
    )
    await userEvent.click(
      screen.getByRole('menuitem', { name: 'Assign Roles' })
    )
    await userEvent.click(screen.getByRole('checkbox', { name: 'Admin' }))
    await userEvent.click(screen.getByRole('button', { name: 'Save Roles' }))
    await expect.element(screen.getByRole('dialog')).not.toBeInTheDocument()

    // Simulate slow background revalidation returning stale data; cache must already hold saved roles.
    getUserRolesMock.mockImplementation(() => new Promise(() => {}))
    await userEvent.click(
      screen.getByRole('button', { name: 'Actions' }).nth(0)
    )
    await userEvent.click(
      screen.getByRole('menuitem', { name: 'Assign Roles' })
    )

    await expect
      .element(screen.getByRole('checkbox', { name: 'Admin' }))
      .toBeChecked()
    await expect
      .element(screen.getByRole('checkbox', { name: 'Viewer' }))
      .toBeChecked()
  })

  it('returns to the previous page after deleting the last row of a later page', async () => {
    authState.permissions = ['user:read', 'user:delete']
    listUsersMock.mockImplementation((params: { page?: number }) => {
      if (params.page === 2) {
        return Promise.resolve({
          items: [sampleUsers[1]],
          pagination: { total: 21, page: 2, page_size: 20 },
        })
      }
      return Promise.resolve({
        items: sampleUsers,
        pagination: { total: 21, page: 1, page_size: 20 },
      })
    })
    deleteUserMock.mockResolvedValue(undefined)
    const queryClient = createTestQueryClient()

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemUsersPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('alice@example.com'))
      .toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: /Go to page 2/ }))
    await vi.waitFor(() =>
      expect(listUsersMock).toHaveBeenLastCalledWith({
        search: undefined,
        status: undefined,
        sort: undefined,
        order: undefined,
        page: 2,
        page_size: 20,
      })
    )
    const callsBeforeDelete = listUsersMock.mock.calls.length

    await userEvent.click(screen.getByRole('button', { name: 'Actions' }))
    await userEvent.click(screen.getByRole('menuitem', { name: 'Delete' }))
    await userEvent.click(screen.getByRole('button', { name: 'Delete' }))

    await vi.waitFor(() =>
      expect(listUsersMock).toHaveBeenLastCalledWith({
        search: undefined,
        status: undefined,
        sort: undefined,
        order: undefined,
        page: 1,
        page_size: 20,
      })
    )
    expect(
      listUsersMock.mock.calls
        .slice(callsBeforeDelete)
        .every(([params]) => params.page === 1)
    ).toBe(true)
  })
})
