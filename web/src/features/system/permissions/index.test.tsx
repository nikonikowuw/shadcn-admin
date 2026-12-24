import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { setAppLocale } from '@/i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import type { PermissionNode } from '../api'
import { PermissionFormSheet } from './components/permission-sheet'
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

describe('PermissionFormSheet', () => {
  beforeEach(async () => {
    vi.clearAllMocks()
    await setAppLocale('en-US')
  })

  it('validates code, name, and integer sort order, selects icon, updates title with parent, and submits normalized payload', async () => {
    const onCreate = vi.fn()
    const screen = await render(
      <PermissionFormSheet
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

    await expect
      .element(screen.getByRole('heading', { name: 'Create Permission' }))
      .toBeInTheDocument()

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

    // Changing parent updates dialog title dynamically; picker supports collapse, search, and breadcrumb display
    await userEvent.click(screen.getByLabelText('Parent Node'))
    await userEvent.click(
      screen.getByRole('button', { name: 'Collapse System Management' })
    )
    await expect
      .element(screen.getByRole('option', { name: /Audit Logs/i }))
      .not.toBeInTheDocument()
    await userEvent.fill(
      screen.getByPlaceholder('Search by name, code, or path...'),
      'audit'
    )
    await expect
      .element(screen.getByRole('option', { name: /Audit Logs/i }))
      .toBeInTheDocument()
    await expect
      .element(screen.getByRole('option', { name: /Reports \(reports\)/i }))
      .not.toBeInTheDocument()
    await userEvent.clear(
      screen.getByPlaceholder('Search by name, code, or path...')
    )
    await userEvent.click(
      screen.getByRole('option', { name: /Reports \(reports\)/i })
    )
    await expect
      .element(screen.getByRole('heading', { name: 'Add Child to Reports' }))
      .toBeInTheDocument()

    // Select a registered icon from the picker
    await userEvent.click(screen.getByLabelText('Icon'))
    await userEvent.click(screen.getByRole('option', { name: 'Users' }))

    await userEvent.clear(screen.getByLabelText('Code'))
    await userEvent.fill(screen.getByLabelText('Code'), 'Reports:Download')
    await userEvent.clear(screen.getByLabelText('Sort'))
    await userEvent.fill(screen.getByLabelText('Sort'), '10')
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))

    await vi.waitFor(() =>
      expect(onCreate).toHaveBeenCalledWith({
        parent_id: 'perm-custom-parent',
        code: 'reports:download',
        name: 'Export Data',
        type: 'menu',
        path: '',
        icon: 'Users',
        sort_order: 10,
        status: 'active',
      })
    )
  })

  it('shows read-only code, locks status for system permissions, disables actions while pending, and localizes zh-CN labels', async () => {
    await setAppLocale('zh-CN')
    const screen = await render(
      <PermissionFormSheet
        open
        onOpenChange={vi.fn()}
        editing={sampleTree[0]}
        parentId={null}
        tree={sampleTree}
        isPending={false}
        onCreate={vi.fn()}
        onUpdate={vi.fn()}
      />
    )

    await expect.element(screen.getByLabelText('图标')).toBeInTheDocument()
    await expect
      .element(screen.getByText('系统内置权限状态不可修改。'))
      .toBeInTheDocument()
    await expect
      .element(screen.getByText('权限编码创建后不可修改。'))
      .toBeInTheDocument()

    const codeInput = screen.getByLabelText('权限编码')
    await expect.element(codeInput).toHaveValue('system')
    await expect.element(codeInput).toHaveAttribute('readonly')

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

  it('disables submit and cancel buttons with saving feedback while pending', async () => {
    const screen = await render(
      <PermissionFormSheet
        open
        onOpenChange={vi.fn()}
        editing={null}
        parentId={null}
        tree={sampleTree}
        isPending
        onCreate={vi.fn()}
        onUpdate={vi.fn()}
      />
    )

    await expect
      .element(screen.getByRole('button', { name: 'Saving...' }))
      .toBeDisabled()
    await expect
      .element(screen.getByRole('button', { name: 'Cancel' }))
      .toBeDisabled()
  })
})

describe('SystemPermissionsPage', () => {
  beforeEach(async () => {
    vi.clearAllMocks()
    await setAppLocale('en-US')
    authState.roles = []
    authState.permissions = []
    listPermissionTreeMock.mockResolvedValue(sampleTree)
    createPermissionMock.mockResolvedValue(sampleTree[1].children[0])
    updatePermissionMock.mockResolvedValue(sampleTree[1].children[0])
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
      .element(
        screen.getByRole('button', { name: 'Actions for System Management' })
      )
      .not.toBeInTheDocument()
  })

  it('renders error recovery state and retries loading permission tree', async () => {
    authState.permissions = ['permission:read']
    listPermissionTreeMock
      .mockRejectedValueOnce(new Error('network error'))
      .mockResolvedValueOnce(sampleTree)
    const queryClient = createTestQueryClient()

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemPermissionsPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('Failed to load permission tree.'))
      .toBeInTheDocument()
    await expect
      .element(screen.getByText('No permissions found.'))
      .not.toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Retry' }))

    await expect
      .element(screen.getByText('System Management'))
      .toBeInTheDocument()
    expect(listPermissionTreeMock).toHaveBeenCalledTimes(2)
  })

  it('supports search, type filtering, reset, and expand/collapse all', async () => {
    authState.permissions = ['permission:read']
    const queryClient = createTestQueryClient()

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemPermissionsPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('Export Reports', { exact: true }))
      .toBeInTheDocument()

    // Collapse all hides child nodes
    await userEvent.click(screen.getByRole('button', { name: 'Collapse All' }))
    await expect
      .element(screen.getByText('Audit Logs', { exact: true }))
      .not.toBeInTheDocument()
    await expect
      .element(screen.getByText('Export Reports', { exact: true }))
      .not.toBeInTheDocument()

    // Searching auto-expands matching ancestor without losing manual collapse state
    const searchInput = screen.getByLabelText(
      'Search by name, code, or path...'
    )
    await userEvent.fill(searchInput, 'audit')
    await expect
      .element(screen.getByText('Audit Logs', { exact: true }))
      .toBeInTheDocument()
    await expect
      .element(screen.getByText('Reports', { exact: true }))
      .not.toBeInTheDocument()

    // Clearing via Reset restores the pre-filter collapsed tree
    await userEvent.click(screen.getByRole('button', { name: 'Reset' }))
    await expect
      .element(screen.getByText('Reports', { exact: true }))
      .toBeInTheDocument()
    await expect
      .element(screen.getByText('Audit Logs', { exact: true }))
      .not.toBeInTheDocument()

    // Expand all restores children
    await userEvent.click(screen.getByRole('button', { name: 'Expand All' }))
    await expect
      .element(screen.getByText('Audit Logs', { exact: true }))
      .toBeInTheDocument()

    // Filter by type=button keeps ancestor Reports + leaf Export Reports only
    await userEvent.click(screen.getByRole('button', { name: 'Type' }))
    await userEvent.click(screen.getByRole('option', { name: 'Button' }))
    await expect
      .element(screen.getByText('Export Reports', { exact: true }))
      .toBeInTheDocument()
    await expect
      .element(screen.getByText('System Management', { exact: true }))
      .not.toBeInTheDocument()

    // Multi-select type=menu brings System Management back
    await userEvent.click(screen.getByRole('option', { name: 'Menu' }))
    await expect
      .element(screen.getByText('System Management', { exact: true }))
      .toBeInTheDocument()
    await expect
      .element(screen.getByText('Export Reports', { exact: true }))
      .toBeInTheDocument()
    await userEvent.keyboard('{Escape}')
  })

  it('supports expand/collapse, protects system/parent nodes, creates child, edits to root, and deletes leaf nodes', async () => {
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

    await expect
      .element(screen.getByText('Export Reports', { exact: true }))
      .toBeInTheDocument()

    // Collapse System Management node and verify aria-expanded & hidden child
    const collapseBtn = screen.getByRole('button', {
      name: 'Collapse System Management',
    })
    await expect.element(collapseBtn).toHaveAttribute('aria-expanded', 'true')
    await userEvent.click(collapseBtn)
    await expect
      .element(screen.getByText('Audit Logs', { exact: true }))
      .not.toBeInTheDocument()
    await expect
      .element(screen.getByRole('button', { name: 'Expand System Management' }))
      .toHaveAttribute('aria-expanded', 'false')

    // System node omits Delete menu item; adding a child auto-expands it
    await userEvent.click(
      screen.getByRole('button', { name: 'Actions for System Management' })
    )
    await expect
      .element(screen.getByRole('menuitem', { name: 'Delete' }))
      .not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('menuitem', { name: 'Add Child' }))
    const createDialog = screen.getByRole('dialog')
    await expect
      .element(
        createDialog.getByRole('heading', {
          name: 'Add Child to System Management',
        })
      )
      .toBeInTheDocument()
    await userEvent.fill(createDialog.getByLabelText('Code'), 'system:metrics')
    await userEvent.fill(createDialog.getByLabelText('Name'), 'Metrics')
    await userEvent.click(createDialog.getByRole('button', { name: 'Save' }))
    await vi.waitFor(() =>
      expect(createPermissionMock).toHaveBeenCalledWith(
        expect.objectContaining({
          parent_id: 'perm-sys',
          code: 'system:metrics',
          name: 'Metrics',
        }),
        expect.anything()
      )
    )
    await expect
      .element(screen.getByText('Audit Logs', { exact: true }))
      .toBeInTheDocument()

    // Custom parent node with children disables Delete and shows explanation hint
    await userEvent.click(
      screen.getByRole('button', { name: 'Actions for Reports' })
    )
    await expect
      .element(screen.getByRole('menuitem', { name: 'Delete' }))
      .toHaveAttribute('aria-disabled', 'true')
    await expect
      .element(screen.getByText('Delete or move child nodes first.'))
      .toBeInTheDocument()
    await userEvent.keyboard('{Escape}')

    // Edit custom leaf node and promote it to Root Node
    await userEvent.click(
      screen.getByRole('button', { name: 'Actions for Export Reports' })
    )
    await userEvent.click(screen.getByRole('menuitem', { name: 'Edit' }))
    await userEvent.click(screen.getByLabelText('Parent Node'))
    await userEvent.click(screen.getByRole('option', { name: 'Root Node' }))
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    await vi.waitFor(() =>
      expect(updatePermissionMock).toHaveBeenCalledWith(
        'perm-custom-leaf',
        expect.objectContaining({
          parent_id: null,
          name: 'Export Reports',
        })
      )
    )

    // Custom leaf node allows deletion and shows localized ConfirmDialog buttons
    await userEvent.click(
      screen.getByRole('button', { name: 'Actions for Export Reports' })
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
