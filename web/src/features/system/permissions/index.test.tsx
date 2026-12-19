import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { setAppLocale } from '@/i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import type { PermissionNode } from '../api'
import { PermissionFormDialog } from './components/permission-dialog'
import { SystemPermissionsPage } from './index'

const {
  listPermissionTreeMock,
  createPermissionMock,
  updatePermissionMock,
  deletePermissionMock,
  authState,
} = vi.hoisted(() => ({
  listPermissionTreeMock: vi.fn(),
  createPermissionMock: vi.fn(),
  updatePermissionMock: vi.fn(),
  deletePermissionMock: vi.fn(),
  authState: {
    roles: [] as string[],
    permissions: [] as string[],
  },
}))

vi.mock('../api', () => ({
  systemApi: {
    listPermissionTree: (...args: unknown[]) => listPermissionTreeMock(...args),
    createPermission: (...args: unknown[]) => createPermissionMock(...args),
    updatePermission: (...args: unknown[]) => updatePermissionMock(...args),
    deletePermission: (...args: unknown[]) => deletePermissionMock(...args),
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

const sampleTree: PermissionNode[] = [
  {
    id: 'perm-sys',
    parent_id: null,
    code: 'system',
    name: 'System Management',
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
        id: 'perm-audit',
        parent_id: 'perm-sys',
        code: 'system:audit-logs',
        name: 'Audit Logs',
        type: 'menu',
        path: '/system/audit-logs',
        icon: 'ScrollText',
        sort_order: 2,
        status: 'active',
        is_system: false,
        created_at: '2026-01-01T00:00:00Z',
        updated_at: '2026-01-01T00:00:00Z',
        children: [],
      },
    ],
  },
  {
    id: 'perm-custom-parent',
    parent_id: null,
    code: 'reports',
    name: 'Reports',
    type: 'menu',
    path: '/reports',
    icon: 'Users',
    sort_order: 2,
    status: 'active',
    is_system: false,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    children: [
      {
        id: 'perm-custom-leaf',
        parent_id: 'perm-custom-parent',
        code: 'reports:export',
        name: 'Export Reports',
        type: 'button',
        path: '',
        icon: '',
        sort_order: 1,
        status: 'active',
        is_system: false,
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
  })
}

describe('PermissionFormDialog', () => {
  beforeEach(async () => {
    vi.clearAllMocks()
    await setAppLocale('en-US')
  })

  it('validates code, name, and integer sort order and submits normalized payload', async () => {
    const onCreate = vi.fn()
    const screen = await render(
      <PermissionFormDialog
        open
        onOpenChange={vi.fn()}
        editing={null}
        parentId={null}
        tree={sampleTree}
        isPending={false}
        onCreate={onCreate}
        onUpdate={vi.fn()}
      />
    )

    await userEvent.click(screen.getByRole('button', { name: 'Save' }))

    await expect
      .element(screen.getByText('Please enter a permission code.'))
      .toBeInTheDocument()
    await expect
      .element(screen.getByText('Please enter a permission name.'))
      .toBeInTheDocument()
    expect(onCreate).not.toHaveBeenCalled()

    await userEvent.fill(screen.getByLabelText('Code'), 'invalid code!')
    await userEvent.fill(screen.getByLabelText('Name'), 'Export Data')
    await userEvent.clear(screen.getByLabelText('Sort'))
    await userEvent.fill(screen.getByLabelText('Sort'), '1.5')
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))

    await expect
      .element(
        screen.getByText("Use letters, numbers, '_', '-', ':', or '.' only.")
      )
      .toBeInTheDocument()
    await expect
      .element(screen.getByText('Sort order must be an integer.'))
      .toBeInTheDocument()
    expect(onCreate).not.toHaveBeenCalled()

    await userEvent.clear(screen.getByLabelText('Code'))
    await userEvent.fill(screen.getByLabelText('Code'), 'Reports:Download')
    await userEvent.clear(screen.getByLabelText('Sort'))
    await userEvent.fill(screen.getByLabelText('Sort'), '10')
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))

    await vi.waitFor(() =>
      expect(onCreate).toHaveBeenCalledWith({
        parent_id: null,
        code: 'reports:download',
        name: 'Export Data',
        type: 'menu',
        path: '',
        icon: '',
        sort_order: 10,
        status: 'active',
      })
    )
  })

  it('locks status for system permissions and localizes zh-CN labels', async () => {
    await setAppLocale('zh-CN')
    const onUpdate = vi.fn()
    const screen = await render(
      <PermissionFormDialog
        open
        onOpenChange={vi.fn()}
        editing={sampleTree[0]}
        parentId={null}
        tree={sampleTree}
        isPending={false}
        onCreate={vi.fn()}
        onUpdate={onUpdate}
      />
    )

    await expect.element(screen.getByLabelText('图标')).toBeInTheDocument()
    await expect
      .element(screen.getByText('系统内置权限状态不可修改。'))
      .toBeInTheDocument()

    const statusTrigger = screen.getByLabelText('状态')
    await expect.element(statusTrigger).toBeDisabled()

    // Parent selector must exclude self and descendant nodes
    await userEvent.click(screen.getByLabelText('父级节点'))
    await expect
      .element(screen.getByRole('option', { name: /System Management/i }))
      .not.toBeInTheDocument()
    await expect
      .element(screen.getByRole('option', { name: /Audit Logs/i }))
      .not.toBeInTheDocument()
    await expect
      .element(screen.getByRole('option', { name: /Reports \(reports\)/i }))
      .toBeInTheDocument()
  })
})

describe('SystemPermissionsPage', () => {
  beforeEach(async () => {
    vi.clearAllMocks()
    await setAppLocale('en-US')
    authState.roles = []
    authState.permissions = []
    listPermissionTreeMock.mockResolvedValue(sampleTree)
    deletePermissionMock.mockResolvedValue(undefined)
  })

  it('hides create button and actions column for read-only viewers', async () => {
    authState.permissions = ['permission:read']
    const queryClient = createTestQueryClient()

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemPermissionsPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('System Management'))
      .toBeInTheDocument()
    await expect
      .element(screen.getByRole('button', { name: 'New Root Node' }))
      .not.toBeInTheDocument()
    await expect
      .element(screen.getByRole('button', { name: 'Actions' }))
      .not.toBeInTheDocument()
  })

  it('supports expand/collapse, protects system/parent nodes, and deletes leaf nodes with localized confirmation', async () => {
    authState.permissions = [
      'permission:read',
      'permission:create',
      'permission:update',
      'permission:delete',
    ]
    const queryClient = createTestQueryClient()

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemPermissionsPage />
      </QueryClientProvider>
    )

    await expect.element(screen.getByText('Export Reports')).toBeInTheDocument()

    // Collapse System Management node and verify its child hides
    await userEvent.click(
      screen.getByRole('button', { name: 'Collapse' }).nth(0)
    )
    await expect.element(screen.getByText('Audit Logs')).not.toBeInTheDocument()

    // System node omits Delete menu item
    await userEvent.click(
      screen.getByRole('button', { name: 'Actions' }).nth(0)
    )
    await expect
      .element(screen.getByRole('menuitem', { name: 'Delete' }))
      .not.toBeInTheDocument()
    await userEvent.keyboard('{Escape}')

    // Custom parent node with children disables Delete menu item
    await userEvent.click(
      screen.getByRole('button', { name: 'Actions' }).nth(1)
    )
    await expect
      .element(screen.getByRole('menuitem', { name: 'Delete' }))
      .toHaveAttribute('aria-disabled', 'true')
    await userEvent.keyboard('{Escape}')

    // Custom leaf node allows deletion and shows localized ConfirmDialog buttons
    await userEvent.click(
      screen.getByRole('button', { name: 'Actions' }).nth(2)
    )
    await userEvent.click(screen.getByRole('menuitem', { name: 'Delete' }))

    await expect
      .element(screen.getByText('Delete permission "Export Reports"?'))
      .toBeInTheDocument()
    await expect
      .element(screen.getByRole('button', { name: 'Cancel' }))
      .toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Delete' }))

    await vi.waitFor(() =>
      expect(deletePermissionMock).toHaveBeenCalledWith(
        'perm-custom-leaf',
        expect.anything()
      )
    )
  })
})
