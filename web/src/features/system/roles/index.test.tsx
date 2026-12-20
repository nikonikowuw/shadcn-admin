import { useState } from 'react'
import {
  MutationCache,
  QueryClient,
  QueryClientProvider,
} from '@tanstack/react-query'
import { setAppLocale } from '@/i18n'
import { toast } from 'sonner'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import { ApiError } from '@/lib/api-client'
import { handleClientError } from '@/lib/query-client'
import type { PermissionNode, RoleItem } from '../api'
import {
  AssignRolePermissionsDialog,
  CreateRoleDialog,
  EditRoleDialog,
} from './components/role-dialogs'
import { SystemRolesPage } from './index'

const {
  listRolesMock,
  createRoleMock,
  updateRoleMock,
  deleteRoleMock,
  listPermissionTreeMock,
  getRolePermissionsMock,
  setRolePermissionsMock,
  authState,
} = vi.hoisted(() => ({
  listRolesMock: vi.fn(),
  createRoleMock: vi.fn(),
  updateRoleMock: vi.fn(),
  deleteRoleMock: vi.fn(),
  listPermissionTreeMock: vi.fn(),
  getRolePermissionsMock: vi.fn(),
  setRolePermissionsMock: vi.fn(),
  authState: {
    roles: [] as string[],
    permissions: [] as string[],
  },
}))

vi.mock('../api', () => ({
  systemApi: {
    listRoles: (...args: unknown[]) => listRolesMock(...args),
    createRole: (...args: unknown[]) => createRoleMock(...args),
    updateRole: (...args: unknown[]) => updateRoleMock(...args),
    deleteRole: (...args: unknown[]) => deleteRoleMock(...args),
    listPermissionTree: (...args: unknown[]) => listPermissionTreeMock(...args),
    getRolePermissions: (...args: unknown[]) => getRolePermissionsMock(...args),
    setRolePermissions: (...args: unknown[]) => setRolePermissionsMock(...args),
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

vi.mock('@/components/layout/header-actions', () => ({
  HeaderActions: () => null,
}))

const sampleRoles: RoleItem[] = [
  {
    id: 'role-system',
    code: 'super_admin',
    name: 'Super Admin',
    description: 'Built-in admin',
    is_system: true,
    status: 'active',
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  },
  {
    id: 'role-editor',
    code: 'editor',
    name: 'Editor',
    description: 'Content editor',
    is_system: false,
    status: 'active',
    created_at: '2026-01-02T00:00:00Z',
    updated_at: '2026-01-02T00:00:00Z',
  },
  {
    id: 'role-auditor',
    code: 'auditor',
    name: 'Auditor',
    description: 'Disabled auditor',
    is_system: false,
    status: 'disabled',
    created_at: '2026-01-03T00:00:00Z',
    updated_at: '2026-01-03T00:00:00Z',
  },
]

const samplePermTree: PermissionNode[] = [
  {
    id: 'perm-system',
    parent_id: null,
    code: 'system',
    name: 'System',
    type: 'menu',
    path: '/system',
    icon: 'Settings',
    sort_order: 1,
    status: 'active',
    is_system: true,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    children: [
      {
        id: 'perm-role-read',
        parent_id: 'perm-system',
        code: 'role:read',
        name: 'Read Roles',
        type: 'api',
        path: '',
        icon: '',
        sort_order: 1,
        status: 'active',
        is_system: true,
        created_at: '2026-01-01T00:00:00Z',
        updated_at: '2026-01-01T00:00:00Z',
        children: [],
      },
      {
        id: 'perm-role-write',
        parent_id: 'perm-system',
        code: 'role:update',
        name: 'Update Roles',
        type: 'api',
        path: '',
        icon: '',
        sort_order: 2,
        status: 'active',
        is_system: true,
        created_at: '2026-01-01T00:00:00Z',
        updated_at: '2026-01-01T00:00:00Z',
        children: [],
      },
    ],
  },
]

function createTestQueryClient() {
  return new QueryClient({
    defaultOptions: {
      queries: {
        retry: false,
      },
    },
    mutationCache: new MutationCache({
      onError: (error) => handleClientError(error),
    }),
  })
}

describe('CreateRoleDialog', () => {
  beforeEach(async () => {
    vi.clearAllMocks()
    await setAppLocale('en-US')
  })

  it('validates fields, submits trimmed payload, and resets state on close', async () => {
    const onSubmit = vi.fn()

    function Harness() {
      const [open, setOpen] = useState(true)
      return (
        <div>
          <button type='button' onClick={() => setOpen(true)}>
            Reopen
          </button>
          <CreateRoleDialog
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
      .element(screen.getByText('Please enter a role code.'))
      .toBeInTheDocument()
    await expect
      .element(screen.getByText('Please enter a role name.'))
      .toBeInTheDocument()
    expect(onSubmit).not.toHaveBeenCalled()

    await userEvent.fill(screen.getByLabelText('Code'), 'invalid code!')
    await userEvent.fill(screen.getByLabelText('Name'), '  QA Role  ')
    await userEvent.fill(screen.getByLabelText('Description'), '  Tests  ')
    await userEvent.click(screen.getByRole('button', { name: 'Create' }))

    await expect
      .element(
        screen.getByText(
          'Role code may only contain letters, numbers, _, -, and :.'
        )
      )
      .toBeInTheDocument()
    expect(onSubmit).not.toHaveBeenCalled()

    await userEvent.clear(screen.getByLabelText('Code'))
    await userEvent.fill(screen.getByLabelText('Code'), '  qa_role:1  ')
    await userEvent.click(screen.getByRole('button', { name: 'Create' }))

    await vi.waitFor(() =>
      expect(onSubmit).toHaveBeenCalledWith({
        code: 'qa_role:1',
        name: 'QA Role',
        description: 'Tests',
      })
    )

    await userEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    await userEvent.click(screen.getByRole('button', { name: 'Reopen' }))

    await expect.element(screen.getByLabelText('Code')).toHaveValue('')
    await expect.element(screen.getByLabelText('Name')).toHaveValue('')
    await expect.element(screen.getByLabelText('Description')).toHaveValue('')
  })
})

describe('EditRoleDialog', () => {
  beforeEach(async () => {
    vi.clearAllMocks()
    await setAppLocale('en-US')
  })

  it('updates non-system role via shadcn Select', async () => {
    const onSubmit = vi.fn()
    const screen = await render(
      <EditRoleDialog
        role={sampleRoles[1]}
        onClose={vi.fn()}
        isPending={false}
        onSubmit={onSubmit}
      />
    )

    const nameInput = screen.getByLabelText('Name')
    await userEvent.clear(nameInput)
    await userEvent.fill(nameInput, 'Senior Editor')
    await userEvent.click(screen.getByRole('combobox'))
    await userEvent.click(screen.getByRole('option', { name: 'Disabled' }))
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))

    await vi.waitFor(() =>
      expect(onSubmit).toHaveBeenCalledWith('role-editor', {
        name: 'Senior Editor',
        description: 'Content editor',
        status: 'disabled',
      })
    )
  })

  it('disables status select and shows hint for system roles', async () => {
    const onSubmit = vi.fn()
    const screen = await render(
      <EditRoleDialog
        role={sampleRoles[0]}
        onClose={vi.fn()}
        isPending={false}
        onSubmit={onSubmit}
      />
    )

    await expect.element(screen.getByRole('combobox')).toBeDisabled()
    await expect
      .element(
        screen.getByText(
          'System roles cannot be disabled, deleted, or have their permissions modified.'
        )
      )
      .toBeInTheDocument()
  })
})

describe('AssignRolePermissionsDialog', () => {
  beforeEach(async () => {
    vi.clearAllMocks()
    await setAppLocale('en-US')
  })

  it('disables Save Permissions while loading or errored', async () => {
    const loadingScreen = await render(
      <AssignRolePermissionsDialog
        role={sampleRoles[1]}
        permTree={[]}
        initialPermIds={undefined}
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
      .element(loadingScreen.getByRole('button', { name: 'Save Permissions' }))
      .toBeDisabled()
    await loadingScreen.unmount()

    const errorRetry = vi.fn()
    const errorScreen = await render(
      <AssignRolePermissionsDialog
        role={sampleRoles[1]}
        permTree={samplePermTree}
        initialPermIds={undefined}
        isLoading={false}
        isError
        onRetry={errorRetry}
        onClose={vi.fn()}
        isPending={false}
        onSave={vi.fn()}
      />
    )

    await expect
      .element(errorScreen.getByText('Failed to load permissions.'))
      .toBeInTheDocument()
    await expect
      .element(errorScreen.getByRole('button', { name: 'Save Permissions' }))
      .toBeDisabled()
    await userEvent.click(errorScreen.getByRole('button', { name: 'Retry' }))
    expect(errorRetry).toHaveBeenCalledTimes(1)
  })

  it('shows indeterminate state for partially selected parent and toggles descendants', async () => {
    const onSave = vi.fn()
    const screen = await render(
      <AssignRolePermissionsDialog
        role={sampleRoles[1]}
        permTree={samplePermTree}
        initialPermIds={['perm-role-read']}
        isLoading={false}
        isError={false}
        onClose={vi.fn()}
        isPending={false}
        onSave={onSave}
      />
    )

    const parentCheckbox = screen.getByRole('checkbox', {
      name: /System/,
    })
    await expect
      .element(parentCheckbox)
      .toHaveAttribute('data-state', 'indeterminate')

    await userEvent.click(parentCheckbox)
    await expect
      .element(parentCheckbox)
      .toHaveAttribute('data-state', 'checked')

    await userEvent.click(
      screen.getByRole('button', { name: 'Save Permissions' })
    )
    expect(onSave).toHaveBeenCalledWith('role-editor', [
      'perm-role-read',
      'perm-system',
      'perm-role-write',
    ])
  })

  it('includes ancestor IDs when checking a child permission and leaves parent when unchecking', async () => {
    const onSave = vi.fn()
    const screen = await render(
      <AssignRolePermissionsDialog
        role={sampleRoles[1]}
        permTree={samplePermTree}
        initialPermIds={[]}
        isLoading={false}
        isError={false}
        onClose={vi.fn()}
        isPending={false}
        onSave={onSave}
      />
    )

    const childCheckbox = screen.getByRole('checkbox', { name: /Read Roles/ })
    const parentCheckbox = screen.getByRole('checkbox', { name: /System/ })

    await userEvent.click(childCheckbox)
    await expect
      .element(parentCheckbox)
      .toHaveAttribute('data-state', 'indeterminate')

    await userEvent.click(
      screen.getByRole('button', { name: 'Save Permissions' })
    )
    expect(onSave).toHaveBeenLastCalledWith('role-editor', [
      'perm-system',
      'perm-role-read',
    ])

    await userEvent.click(childCheckbox)
    await expect
      .element(parentCheckbox)
      .toHaveAttribute('data-state', 'indeterminate')
    await userEvent.click(
      screen.getByRole('button', { name: 'Save Permissions' })
    )
    expect(onSave).toHaveBeenLastCalledWith('role-editor', ['perm-system'])
  })

  it('filters permission tree presentationally, drops stale IDs, and marks disabled nodes', async () => {
    const onSave = vi.fn()
    const treeWithDisabled: PermissionNode[] = [
      {
        ...samplePermTree[0],
        children: [
          samplePermTree[0].children[0],
          {
            ...samplePermTree[0].children[1],
            status: 'disabled',
          },
        ],
      },
    ]

    const screen = await render(
      <AssignRolePermissionsDialog
        role={sampleRoles[1]}
        permTree={treeWithDisabled}
        initialPermIds={['perm-role-read', 'perm-deleted-stale']}
        isLoading={false}
        isError={false}
        onClose={vi.fn()}
        isPending={false}
        onSave={onSave}
      />
    )

    // Stale ID not present in permTree is excluded from count and save payload
    await expect
      .element(screen.getByText('1 of 3 permissions selected.'))
      .toBeInTheDocument()
    await expect.element(screen.getByText('Disabled')).toBeInTheDocument()

    const searchInput = screen.getByLabelText(
      'Search permissions by name or code...'
    )
    await userEvent.fill(searchInput, 'no-such-perm')
    await expect
      .element(screen.getByText('No permissions match your search.'))
      .toBeInTheDocument()

    await userEvent.fill(searchInput, 'Read Roles')
    await expect
      .element(screen.getByRole('checkbox', { name: /System/ }))
      .toBeInTheDocument()
    await expect
      .element(screen.getByRole('checkbox', { name: /Update Roles/ }))
      .not.toBeInTheDocument()

    // Checking the filtered parent still includes its hidden descendant
    await userEvent.click(screen.getByRole('checkbox', { name: /System/ }))
    await userEvent.click(
      screen.getByRole('button', { name: 'Save Permissions' })
    )
    expect(onSave).toHaveBeenCalledWith('role-editor', [
      'perm-role-read',
      'perm-system',
      'perm-role-write',
    ])
  })

  it('renders read-only mode for system roles', async () => {
    const screen = await render(
      <AssignRolePermissionsDialog
        role={sampleRoles[0]}
        permTree={samplePermTree}
        initialPermIds={['perm-system']}
        isLoading={false}
        isError={false}
        onClose={vi.fn()}
        isPending={false}
        onSave={vi.fn()}
      />
    )

    await expect
      .element(
        screen.getByText(
          'System roles cannot be disabled, deleted, or have their permissions modified.'
        )
      )
      .toBeInTheDocument()
    await expect
      .element(screen.getByRole('checkbox', { name: /System/ }))
      .toBeDisabled()
    await expect
      .element(screen.getByRole('button', { name: 'Save Permissions' }))
      .not.toBeInTheDocument()
    await expect
      .element(screen.getByRole('button', { name: 'Close' }).first())
      .toBeInTheDocument()
  })
})

describe('SystemRolesPage', () => {
  beforeEach(async () => {
    vi.clearAllMocks()
    await setAppLocale('en-US')
    authState.roles = []
    authState.permissions = []
    listRolesMock.mockResolvedValue(sampleRoles)
    listPermissionTreeMock.mockResolvedValue(samplePermTree)
  })

  it('renders forbidden view and skips loading roles without role:read', async () => {
    authState.permissions = []
    const queryClient = createTestQueryClient()

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemRolesPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('Access Forbidden'))
      .toBeInTheDocument()
    expect(listRolesMock).not.toHaveBeenCalled()
  })

  it('scopes global search to role code and name only', async () => {
    authState.permissions = ['role:read']
    const queryClient = createTestQueryClient()

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemRolesPage />
      </QueryClientProvider>
    )

    await expect.element(screen.getByText('super_admin')).toBeInTheDocument()

    const searchInput = screen.getByPlaceholder('Search by code or name...')
    await userEvent.fill(searchInput, 'Content editor')
    await expect
      .element(screen.getByText('No roles found.'))
      .toBeInTheDocument()

    await userEvent.fill(searchInput, 'disabled')
    await expect
      .element(screen.getByText('No roles found.'))
      .toBeInTheDocument()

    await userEvent.fill(searchInput, 'auditor')
    await expect
      .element(screen.getByText('auditor', { exact: true }))
      .toBeInTheDocument()
    await expect
      .element(screen.getByText('super_admin', { exact: true }))
      .not.toBeInTheDocument()
  })

  it('does not fetch permission tree or render mutation actions for read-only viewers', async () => {
    authState.permissions = ['role:read']
    const queryClient = createTestQueryClient()

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemRolesPage />
      </QueryClientProvider>
    )

    await expect.element(screen.getByText('super_admin')).toBeInTheDocument()
    expect(listPermissionTreeMock).not.toHaveBeenCalled()
    await expect
      .element(screen.getByRole('button', { name: 'New Role' }))
      .not.toBeInTheDocument()
    await expect
      .element(screen.getByRole('button', { name: 'Actions' }))
      .not.toBeInTheDocument()
  })

  it('hides actions button on system rows when user only has role:delete', async () => {
    authState.permissions = ['role:read', 'role:delete']
    const queryClient = createTestQueryClient()

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemRolesPage />
      </QueryClientProvider>
    )

    await expect.element(screen.getByText('super_admin')).toBeInTheDocument()
    // Only the 2 non-system roles should render an Actions menu button
    await expect
      .element(screen.getByRole('button', { name: 'Actions' }))
      .toHaveLength(2)
  })

  it('prevents stale permission race across role switches, supports sorting and multi-status filtering', async () => {
    authState.permissions = [
      'role:read',
      'role:create',
      'role:update',
      'role:delete',
      'role:assign',
    ]

    let resolveEditor!: (value: string[]) => void
    const editorPromise = new Promise<string[]>((resolve) => {
      resolveEditor = resolve
    })

    getRolePermissionsMock.mockImplementation((id: string) => {
      if (id === 'role-editor') return editorPromise
      return Promise.resolve(['perm-role-write'])
    })
    setRolePermissionsMock.mockResolvedValue(undefined)

    const queryClient = createTestQueryClient()
    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemRolesPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('editor', { exact: true }))
      .toBeInTheDocument()

    // Open Editor's permissions dialog while response is still pending
    await userEvent.click(
      screen.getByRole('button', { name: 'Actions' }).nth(1)
    )
    await userEvent.click(
      screen.getByRole('menuitem', { name: 'Assign Permissions' })
    )
    await expect
      .element(screen.getByRole('button', { name: 'Save Permissions' }))
      .toBeDisabled()

    // Close Editor and open Auditor before Editor's request resolves
    await userEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    await expect.element(screen.getByRole('dialog')).not.toBeInTheDocument()
    await userEvent.click(
      screen.getByRole('button', { name: 'Actions' }).nth(2)
    )
    await userEvent.click(
      screen.getByRole('menuitem', { name: 'Assign Permissions' })
    )

    await expect
      .element(screen.getByRole('checkbox', { name: /Update Roles/ }))
      .toHaveAttribute('data-state', 'checked')

    // Resolve Editor's stale response after Auditor's dialog is open
    resolveEditor(['perm-role-read'])

    await userEvent.click(
      screen.getByRole('button', { name: 'Save Permissions' })
    )
    await vi.waitFor(() =>
      expect(setRolePermissionsMock).toHaveBeenCalledWith('role-auditor', [
        'perm-role-write',
      ])
    )

    // Multi-select status filter: selecting both active and disabled keeps all 3 rows
    await userEvent.click(
      screen.getByRole('button', { name: 'Status' }).first()
    )
    await userEvent.click(screen.getByRole('option', { name: 'Active' }))
    await userEvent.click(screen.getByRole('option', { name: 'Disabled' }))
    await userEvent.keyboard('{Escape}')

    await expect
      .element(screen.getByText('super_admin', { exact: true }))
      .toBeInTheDocument()
    await expect
      .element(screen.getByText('editor', { exact: true }))
      .toBeInTheDocument()
    await expect
      .element(screen.getByText('auditor', { exact: true }))
      .toBeInTheDocument()

    // Sorting by Code ascending puts 'auditor' in the first data row
    await userEvent.click(screen.getByRole('button', { name: 'Code' }))
    await userEvent.click(screen.getByRole('menuitem', { name: 'Asc' }))
    await expect
      .element(screen.getByRole('row').nth(1))
      .toHaveTextContent('auditor')
  })

  it('localizes delete confirmation buttons and toolbar reset in zh-CN and emits only one error toast on failure', async () => {
    await setAppLocale('zh-CN')
    authState.permissions = ['role:read', 'role:create', 'role:delete']
    const toastErrorSpy = vi.spyOn(toast, 'error')
    createRoleMock.mockRejectedValue(
      new ApiError(
        409,
        { code: 'ROLE_ALREADY_EXISTS', message: '角色编码已存在' },
        'req-1'
      )
    )

    const queryClient = createTestQueryClient()
    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemRolesPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('editor', { exact: true }))
      .toBeInTheDocument()

    // Search shows localized Reset button
    await userEvent.fill(
      screen.getByPlaceholder('按角色编码或名称搜索...'),
      'editor'
    )
    await expect
      .element(screen.getByRole('button', { name: '重置' }))
      .toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '重置' }))

    // Delete confirmation dialog renders zh-CN Cancel and Delete buttons
    await userEvent.click(screen.getByRole('button', { name: '操作' }).nth(0))
    await userEvent.click(screen.getByRole('menuitem', { name: '删除' }))
    await expect
      .element(screen.getByRole('button', { name: '取消' }))
      .toBeInTheDocument()
    await expect
      .element(screen.getByRole('button', { name: '删除' }))
      .toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '取消' }))

    // Failed create mutation emits exactly one toast through MutationCache
    await userEvent.click(screen.getByRole('button', { name: '新增角色' }))
    await userEvent.fill(
      screen.getByLabelText('角色编码', { exact: true }),
      'dup_role'
    )
    await userEvent.fill(screen.getByLabelText('角色名称'), '重复角色')
    await userEvent.click(screen.getByRole('button', { name: '创建' }))

    await vi.waitFor(() => expect(toastErrorSpy).toHaveBeenCalledTimes(1))
    toastErrorSpy.mockRestore()
  })

  it('keeps role B edit dialog open when a slow save for role A finishes', async () => {
    authState.permissions = ['role:read', 'role:update']
    let resolveEditorSave!: (value: RoleItem) => void
    const editorSavePromise = new Promise<RoleItem>((resolve) => {
      resolveEditorSave = resolve
    })
    updateRoleMock.mockReturnValueOnce(editorSavePromise)

    const queryClient = createTestQueryClient()
    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemRolesPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('editor', { exact: true }))
      .toBeInTheDocument()

    // Submit save for Editor, close its dialog before it resolves, then open Auditor
    await userEvent.click(
      screen.getByRole('button', { name: 'Actions' }).nth(1)
    )
    await userEvent.click(screen.getByRole('menuitem', { name: 'Edit' }))
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    await userEvent.click(screen.getByRole('button', { name: 'Cancel' }))

    await userEvent.click(
      screen.getByRole('button', { name: 'Actions' }).nth(2)
    )
    await userEvent.click(screen.getByRole('menuitem', { name: 'Edit' }))
    await expect
      .element(screen.getByLabelText('Name', { exact: true }))
      .toHaveValue('Auditor')

    // Resolving Editor's save must not close Auditor's dialog
    resolveEditorSave(sampleRoles[1])
    await vi.waitFor(() => expect(updateRoleMock).toHaveBeenCalledTimes(1))
    await expect.element(screen.getByRole('dialog')).toBeInTheDocument()
    await expect
      .element(screen.getByLabelText('Name', { exact: true }))
      .toHaveValue('Auditor')
  })

  it('shows error state with retry button when role list fails to load', async () => {
    authState.permissions = ['role:read']
    listRolesMock
      .mockRejectedValueOnce(new Error('network down'))
      .mockResolvedValueOnce(sampleRoles)

    const queryClient = createTestQueryClient()
    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemRolesPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('Failed to load roles.'))
      .toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Retry' }))
    await expect
      .element(screen.getByText('super_admin', { exact: true }))
      .toBeInTheDocument()
  })
})
