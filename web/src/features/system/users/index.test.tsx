import { useState } from 'react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { setAppLocale } from '@/i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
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
  authState,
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
  authState: {
    roles: [] as string[],
    permissions: [] as string[],
  },
}))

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

const sampleUsers: UserItem[] = [
  {
    id: 'user-1',
    email: 'alice@example.com',
    display_name: 'Alice',
    role: 'user',
    status: 'active',
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  },
  {
    id: 'user-2',
    email: 'bob@example.com',
    display_name: 'Bob',
    role: 'user',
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
    await userEvent.click(screen.getByRole('option', { name: 'disabled' }))
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))

    await vi.waitFor(() =>
      expect(onSubmit).toHaveBeenCalledWith('user-1', {
        display_name: 'Alice Updated',
        status: 'disabled',
      })
    )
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
        isError={false}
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
        isError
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
  })
})

describe('SystemUsersPage', () => {
  beforeEach(async () => {
    vi.clearAllMocks()
    await setAppLocale('en-US')
    authState.roles = []
    authState.permissions = []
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
  })

  it('prevents stale role response race across user switches and supports status filtering', async () => {
    authState.permissions = [
      'user:read',
      'user:create',
      'user:update',
      'user:delete',
      'user:assign',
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

    // Save Bob's roles and confirm Alice's role did not leak into Bob
    await userEvent.click(screen.getByRole('button', { name: 'Save Roles' }))
    await vi.waitFor(() =>
      expect(setUserRolesMock).toHaveBeenCalledWith('user-2', ['role-viewer'])
    )

    // Filter by status=disabled
    await userEvent.click(screen.getByRole('button', { name: 'Status' }))
    await userEvent.click(screen.getByRole('option', { name: 'disabled' }))

    await vi.waitFor(() =>
      expect(listUsersMock).toHaveBeenLastCalledWith({
        search: undefined,
        status: 'disabled',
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
})
