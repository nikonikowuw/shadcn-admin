import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { setAppLocale } from '@/i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import type { DictItem, DictTypeItem } from '../sysconfig-api'
import { SystemDictItemsPage } from './dict-items-page'
import { SystemDictsPage } from './index'

const {
  listDictTypesMock,
  listDictItemsMock,
  createDictTypeMock,
  updateDictTypeMock,
  deleteDictTypeMock,
  createDictItemMock,
  updateDictItemMock,
  deleteDictItemMock,
  navigateMock,
  authState,
} = vi.hoisted(() => ({
  listDictTypesMock: vi.fn(),
  listDictItemsMock: vi.fn(),
  createDictTypeMock: vi.fn(),
  updateDictTypeMock: vi.fn(),
  deleteDictTypeMock: vi.fn(),
  createDictItemMock: vi.fn(),
  updateDictItemMock: vi.fn(),
  deleteDictItemMock: vi.fn(),
  navigateMock: vi.fn(),
  authState: {
    roles: ['super_admin'] as string[],
    permissions: [] as string[],
  },
}))

vi.mock('../sysconfig-api', () => ({
  sysconfigApi: {
    listDictTypes: (...args: unknown[]) => listDictTypesMock(...args),
    listDictItems: (...args: unknown[]) => listDictItemsMock(...args),
    createDictType: (...args: unknown[]) => createDictTypeMock(...args),
    updateDictType: (...args: unknown[]) => updateDictTypeMock(...args),
    deleteDictType: (...args: unknown[]) => deleteDictTypeMock(...args),
    createDictItem: (...args: unknown[]) => createDictItemMock(...args),
    updateDictItem: (...args: unknown[]) => updateDictItemMock(...args),
    deleteDictItem: (...args: unknown[]) => deleteDictItemMock(...args),
  },
}))

vi.mock('@tanstack/react-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@tanstack/react-router')>()
  return {
    ...actual,
    useNavigate: () => navigateMock,
    useRouter: () => ({ history: { go: vi.fn() } }),
    Link: ({
      to,
      params,
      children,
      onClick,
      ...rest
    }: {
      to: string
      params?: Record<string, string>
      children?: React.ReactNode
      onClick?: React.MouseEventHandler<HTMLAnchorElement>
    } & React.AnchorHTMLAttributes<HTMLAnchorElement>) => {
      const href = params
        ? Object.entries(params).reduce(
            (acc, [k, v]) => acc.replace(`$${k}`, v),
            to
          )
        : to
      return (
        <a
          href={href}
          onClick={(e) => {
            e.preventDefault()
            onClick?.(e)
            navigateMock(params ? { to, params } : { to })
          }}
          {...rest}
        >
          {children}
        </a>
      )
    },
  }
})

vi.mock('@/stores/auth-store', () => ({
  useAuthStore: (
    selector: (state: {
      auth: { user: { roles: string[]; permissions: string[] } }
    }) => unknown
  ) =>
    selector({
      auth: {
        user: { roles: authState.roles, permissions: authState.permissions },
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
vi.mock('@/components/search', () => ({ Search: () => null }))
vi.mock('@/components/layout/header-actions', () => ({
  HeaderActions: () => null,
}))

const sampleTypes: DictTypeItem[] = [
  {
    id: 'dt-1',
    code: 'common_status',
    name: '通用状态',
    description: '生命周期状态',
    is_system: true,
    status: 'active',
    item_count: 1,
    created_at: '2026-04-01T00:00:00Z',
    updated_at: '2026-04-01T00:00:00Z',
  },
  {
    id: 'dt-2',
    code: 'order_status',
    name: '订单状态',
    description: '支付状态',
    is_system: false,
    status: 'disabled',
    item_count: 1,
    created_at: '2026-04-01T00:00:00Z',
    updated_at: '2026-04-01T00:00:00Z',
  },
]

const itemsByType: Record<string, DictItem[]> = {
  'dt-1': [
    {
      id: 'di-1',
      type_id: 'dt-1',
      label: '启用中',
      value: 'active',
      color: 'emerald',
      sort_order: 1,
      is_system: true,
      status: 'active',
      remark: '默认可用',
      created_at: '2026-04-01T00:00:00Z',
      updated_at: '2026-04-01T00:00:00Z',
    },
  ],
  'dt-2': [
    {
      id: 'di-2',
      type_id: 'dt-2',
      label: '已支付',
      value: 'paid',
      color: 'blue',
      sort_order: 1,
      is_system: false,
      status: 'active',
      remark: '',
      created_at: '2026-04-01T00:00:00Z',
      updated_at: '2026-04-01T00:00:00Z',
    },
  ],
}

describe('SystemDictsPage', () => {
  beforeEach(async () => {
    await setAppLocale('zh-CN')
    listDictTypesMock.mockReset()
    listDictItemsMock.mockReset()
    createDictTypeMock.mockReset()
    updateDictTypeMock.mockReset()
    deleteDictTypeMock.mockReset()
    createDictItemMock.mockReset()
    updateDictItemMock.mockReset()
    deleteDictItemMock.mockReset()
    navigateMock.mockReset()
    authState.roles = ['super_admin']
    authState.permissions = []
  })

  it('opens the dictionary item page via a semantic link and exposes description title', async () => {
    listDictTypesMock.mockResolvedValue(sampleTypes)
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <SystemDictsPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('生命周期状态'))
      .toHaveAttribute('title', '生命周期状态')

    const manageLink = screen.getByRole('link', { name: '管理选项: 通用状态' })
    await expect
      .element(manageLink)
      .toHaveAttribute('href', '/system/dicts/dt-1')
    await userEvent.click(manageLink)
    expect(navigateMock).toHaveBeenCalledWith({
      to: '/system/dicts/$typeId',
      params: { typeId: 'dt-1' },
    })
    expect(listDictItemsMock).not.toHaveBeenCalled()
  })

  it('blocks access without dict:read permission and renders 403 page', async () => {
    authState.roles = ['member']
    authState.permissions = []
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <SystemDictsPage />
      </QueryClientProvider>
    )

    expect(listDictTypesMock).not.toHaveBeenCalled()
    await expect.element(screen.getByText('403')).toBeVisible()
  })

  it('hides item write actions and uses five columns for read-only users', async () => {
    authState.roles = ['viewer']
    authState.permissions = ['dict:read']
    listDictTypesMock.mockResolvedValue([sampleTypes[0]])
    listDictItemsMock.mockResolvedValue([])
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <SystemDictItemsPage typeId='dt-1' />
      </QueryClientProvider>
    )

    const emptyCell = screen.getByText('当前字典下暂无选项。')
    await expect.element(emptyCell).toBeVisible()
    await expect.element(emptyCell).toHaveAttribute('colspan', '5')
    await expect
      .element(screen.getByRole('button', { name: '新增字典项' }))
      .not.toBeInTheDocument()
    await expect
      .element(screen.getByRole('button', { name: '编辑' }).first())
      .not.toBeInTheDocument()
  })

  it('hides row action menu on system items for delete-only users', async () => {
    authState.roles = ['cleaner']
    authState.permissions = ['dict:read', 'dict:delete']
    listDictTypesMock.mockResolvedValue([sampleTypes[0]])
    listDictItemsMock.mockResolvedValue(itemsByType['dt-1'])
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <SystemDictItemsPage typeId='dt-1' />
      </QueryClientProvider>
    )

    await expect.element(screen.getByText('启用中')).toBeVisible()
    await expect.element(screen.getByText('翠绿')).toBeInTheDocument()
    await expect
      .element(screen.getByRole('button', { name: '操作' }))
      .not.toBeInTheDocument()
  })

  it('filters the type list and distinguishes filtered empty from true empty', async () => {
    listDictTypesMock.mockResolvedValue(sampleTypes)
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <SystemDictsPage />
      </QueryClientProvider>
    )

    await userEvent.fill(
      screen.getByPlaceholder('按编码或名称搜索...'),
      'order'
    )
    await expect
      .element(screen.getByRole('link', { name: '管理选项: 订单状态' }))
      .toBeVisible()
    await userEvent.fill(screen.getByPlaceholder('按编码或名称搜索...'), 'nope')
    await expect
      .element(screen.getByText('没有匹配当前筛选条件的字典类型。'))
      .toBeVisible()
    expect(listDictItemsMock).not.toHaveBeenCalled()
  })

  it('rejects non-integer sort order with field-level aria attributes in DictItemDialog', async () => {
    listDictTypesMock.mockResolvedValue([sampleTypes[0]])
    listDictItemsMock.mockResolvedValue(itemsByType['dt-1'])
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <SystemDictItemsPage typeId='dt-1' />
      </QueryClientProvider>
    )

    await userEvent.click(screen.getByRole('button', { name: '新增字典项' }))
    await userEvent.fill(
      screen.getByLabelText('显示文本', { exact: true }),
      '待审'
    )
    await userEvent.fill(
      screen.getByLabelText('字典值', { exact: true }),
      'pending'
    )
    const sortInput = screen.getByLabelText('排序')
    await userEvent.fill(sortInput, '1.5')
    await userEvent.click(screen.getByRole('button', { name: '创建' }))

    await expect.element(sortInput).toHaveAttribute('aria-invalid', 'true')
    await expect
      .element(sortInput)
      .toHaveAttribute('aria-describedby', 'item-sort-error')
    await expect
      .element(screen.getByRole('alert'))
      .toHaveTextContent('排序值须为有效的 32 位整数。')

    await userEvent.fill(sortInput, '2')
    await expect.element(screen.getByRole('alert')).not.toBeInTheDocument()
  })

  it('shows all missing required field errors at once and clears on edit', async () => {
    listDictTypesMock.mockResolvedValue(sampleTypes)
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <SystemDictsPage />
      </QueryClientProvider>
    )

    await userEvent.click(
      screen.getByRole('button', { name: '新增字典', exact: true })
    )
    await userEvent.click(screen.getByRole('button', { name: '创建' }))

    await expect.element(screen.getByText('请输入字典编码。')).toBeVisible()
    await expect.element(screen.getByText('请输入字典名称。')).toBeVisible()

    await userEvent.fill(screen.getByLabelText('字典编码'), 'bad code!')
    await expect
      .element(screen.getByText('请输入字典编码。'))
      .not.toBeInTheDocument()
    await expect.element(screen.getByText('请输入字典名称。')).toBeVisible()
  })

  it('resets create dialog state and validation errors after close and reopen', async () => {
    listDictTypesMock.mockResolvedValue(sampleTypes)
    listDictItemsMock.mockResolvedValue(itemsByType['dt-1'])
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <SystemDictsPage />
      </QueryClientProvider>
    )

    await userEvent.click(
      screen.getByRole('button', { name: '新增字典', exact: true })
    )
    await userEvent.fill(screen.getByLabelText('字典编码'), 'bad code!')
    await userEvent.click(screen.getByRole('button', { name: '创建' }))
    await expect
      .element(screen.getByText('仅支持字母、数字及 . _ : -，长度 2–64。'))
      .toBeVisible()

    await userEvent.click(screen.getByRole('button', { name: '取消' }))
    await userEvent.click(
      screen.getByRole('button', { name: '新增字典', exact: true })
    )
    await expect.element(screen.getByLabelText('字典编码')).toHaveValue('')
    await expect.element(screen.getByRole('alert')).not.toBeInTheDocument()
  })

  it('locks status on system dict type and value/status on system dict item', async () => {
    listDictTypesMock.mockResolvedValue(sampleTypes)
    listDictItemsMock.mockResolvedValue(itemsByType['dt-1'])
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const typesScreen = await render(
      <QueryClientProvider client={qc}>
        <SystemDictsPage />
      </QueryClientProvider>
    )
    await userEvent.click(
      typesScreen.getByRole('button', { name: '操作' }).first()
    )
    await userEvent.click(typesScreen.getByRole('menuitem', { name: '编辑' }))
    await expect.element(typesScreen.getByLabelText('字典编码')).toBeDisabled()
    await expect
      .element(typesScreen.getByRole('combobox', { name: '状态' }))
      .toBeDisabled()
    await userEvent.click(typesScreen.getByRole('button', { name: '取消' }))
    await typesScreen.unmount()

    const itemsScreen = await render(
      <QueryClientProvider client={qc}>
        <SystemDictItemsPage typeId='dt-1' />
      </QueryClientProvider>
    )
    await userEvent.click(itemsScreen.getByRole('button', { name: '操作' }))
    await userEvent.click(itemsScreen.getByRole('menuitem', { name: '编辑' }))
    await expect
      .element(itemsScreen.getByLabelText('字典值', { exact: true }))
      .toBeDisabled()
    await expect
      .element(itemsScreen.getByRole('combobox', { name: '状态' }))
      .toBeDisabled()
  })

  it('creates a dictionary type, blocks dismiss while pending, invalidates cache, and navigates', async () => {
    let resolveCreate!: (value: DictTypeItem) => void
    const createdType: DictTypeItem = {
      id: 'dt-new',
      code: 'ticket_status',
      name: '工单状态',
      description: '工单流转',
      is_system: false,
      status: 'active',
      item_count: 0,
      created_at: '2026-04-02T00:00:00Z',
      updated_at: '2026-04-02T00:00:00Z',
    }
    listDictTypesMock.mockResolvedValue(sampleTypes)
    createDictTypeMock.mockReturnValue(
      new Promise<DictTypeItem>((resolve) => {
        resolveCreate = resolve
      })
    )
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    const invalidateSpy = vi.spyOn(qc, 'invalidateQueries')

    const screen = await render(
      <QueryClientProvider client={qc}>
        <SystemDictsPage />
      </QueryClientProvider>
    )

    await userEvent.click(
      screen.getByRole('button', { name: '新增字典', exact: true })
    )
    await userEvent.fill(screen.getByLabelText('字典编码'), 'ticket_status')
    await userEvent.fill(screen.getByLabelText('字典名称'), '工单状态')
    await userEvent.fill(screen.getByLabelText('描述'), '工单流转')
    await userEvent.click(screen.getByRole('button', { name: '创建' }))

    await expect
      .element(screen.getByRole('button', { name: '取消' }))
      .toBeDisabled()
    await userEvent.keyboard('{Escape}')
    await expect.element(screen.getByRole('dialog')).toBeVisible()

    resolveCreate(createdType)
    await expect.element(screen.getByRole('dialog')).not.toBeInTheDocument()
    expect(invalidateSpy).toHaveBeenCalledWith({
      queryKey: ['system-dict-types'],
    })
    expect(navigateMock).toHaveBeenCalledWith({
      to: '/system/dicts/$typeId',
      params: { typeId: 'dt-new' },
    })
  })

  it('removes cached dict items when deleting a non-system dictionary type', async () => {
    listDictTypesMock.mockResolvedValue(sampleTypes)
    deleteDictTypeMock.mockResolvedValue(undefined)
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    qc.setQueryData(['system-dict-items', 'dt-2'], itemsByType['dt-2'])
    const removeSpy = vi.spyOn(qc, 'removeQueries')
    const invalidateSpy = vi.spyOn(qc, 'invalidateQueries')

    const screen = await render(
      <QueryClientProvider client={qc}>
        <SystemDictsPage />
      </QueryClientProvider>
    )

    await userEvent.click(screen.getByRole('button', { name: '操作' }).nth(1))
    await userEvent.click(screen.getByRole('menuitem', { name: '删除' }))
    await userEvent.click(
      screen.getByRole('alertdialog').getByRole('button', { name: '删除' })
    )

    await expect.poll(() => deleteDictTypeMock.mock.calls.length).toBe(1)
    expect(deleteDictTypeMock).toHaveBeenCalledWith('dt-2', expect.anything())
    expect(removeSpy).toHaveBeenCalledWith({
      queryKey: ['system-dict-items', 'dt-2'],
    })
    expect(invalidateSpy).toHaveBeenCalledWith({
      queryKey: ['system-dict-types'],
    })
  })

  it('invalidates the item type cache on createDictItem and deleteDictItem', async () => {
    const createdItem: DictItem = {
      id: 'di-new',
      type_id: 'dt-2',
      label: '待支付',
      value: 'unpaid',
      color: 'amber',
      sort_order: 2,
      is_system: false,
      status: 'active',
      remark: '',
      created_at: '2026-04-02T00:00:00Z',
      updated_at: '2026-04-02T00:00:00Z',
    }
    listDictTypesMock.mockResolvedValue(sampleTypes)
    listDictItemsMock.mockResolvedValue(itemsByType['dt-2'])
    createDictItemMock.mockResolvedValue(createdItem)
    deleteDictItemMock.mockResolvedValue(undefined)
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    const invalidateSpy = vi.spyOn(qc, 'invalidateQueries')

    const screen = await render(
      <QueryClientProvider client={qc}>
        <SystemDictItemsPage typeId='dt-2' />
      </QueryClientProvider>
    )

    await userEvent.click(screen.getByRole('button', { name: '新增字典项' }))
    await userEvent.fill(
      screen.getByLabelText('显示文本', { exact: true }),
      '待支付'
    )
    await userEvent.fill(
      screen.getByLabelText('字典值', { exact: true }),
      'unpaid'
    )
    await userEvent.click(screen.getByRole('button', { name: '创建' }))

    await expect.poll(() => createDictItemMock.mock.calls.length).toBe(1)
    expect(invalidateSpy).toHaveBeenCalledWith({
      queryKey: ['system-dict-items', 'dt-2'],
    })
    expect(invalidateSpy).toHaveBeenCalledWith({
      queryKey: ['system-dict-types'],
    })

    invalidateSpy.mockClear()
    await userEvent.click(screen.getByRole('button', { name: '操作' }))
    await userEvent.click(screen.getByRole('menuitem', { name: '删除' }))
    await userEvent.click(
      screen.getByRole('alertdialog').getByRole('button', { name: '删除' })
    )

    await expect.poll(() => deleteDictItemMock.mock.calls.length).toBe(1)
    expect(deleteDictItemMock).toHaveBeenCalledWith('di-2')
    expect(invalidateSpy).toHaveBeenCalledWith({
      queryKey: ['system-dict-items', 'dt-2'],
    })
    expect(invalidateSpy).toHaveBeenCalledWith({
      queryKey: ['system-dict-types'],
    })
  })

  it('renders typeNotFound state and supports retrying failed itemsQuery', async () => {
    listDictTypesMock.mockResolvedValue(sampleTypes)
    const qcNotFound = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const notFoundScreen = await render(
      <QueryClientProvider client={qcNotFound}>
        <SystemDictItemsPage typeId='missing-id' />
      </QueryClientProvider>
    )
    await expect
      .element(notFoundScreen.getByText('该字典类型已不存在。'))
      .toBeVisible()
    expect(listDictItemsMock).not.toHaveBeenCalled()

    listDictItemsMock
      .mockRejectedValueOnce(new Error('items down'))
      .mockResolvedValueOnce(itemsByType['dt-2'])
    const qcRetry = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const retryScreen = await render(
      <QueryClientProvider client={qcRetry}>
        <SystemDictItemsPage typeId='dt-2' />
      </QueryClientProvider>
    )
    await expect.element(retryScreen.getByText('加载数据失败。')).toBeVisible()
    await userEvent.click(retryScreen.getByRole('button', { name: '重试' }))
    await expect.element(retryScreen.getByText('已支付')).toBeVisible()
  })

  it('resets local filter state when remounted with a new typeId key', async () => {
    listDictTypesMock.mockResolvedValue(sampleTypes)
    listDictItemsMock.mockImplementation((id: string) =>
      Promise.resolve(itemsByType[id] ?? [])
    )
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <SystemDictItemsPage key='dt-1' typeId='dt-1' />
      </QueryClientProvider>
    )
    const searchInput = screen.getByPlaceholder('按显示文本或字典值搜索...')
    await userEvent.fill(searchInput, '启用')
    await expect.element(searchInput).toHaveValue('启用')

    await screen.rerender(
      <QueryClientProvider client={qc}>
        <SystemDictItemsPage key='dt-2' typeId='dt-2' />
      </QueryClientProvider>
    )
    await expect
      .element(screen.getByPlaceholder('按显示文本或字典值搜索...'))
      .toHaveValue('')
    await expect.element(screen.getByText('已支付')).toBeVisible()
  })

  it('renders error state with retry button when loading dictionary types fails', async () => {
    listDictTypesMock
      .mockRejectedValueOnce(new Error('network down'))
      .mockResolvedValueOnce(sampleTypes)
    listDictItemsMock.mockResolvedValue(itemsByType['dt-1'])
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <SystemDictsPage />
      </QueryClientProvider>
    )

    await expect.element(screen.getByText('加载数据失败。')).toBeVisible()
    await userEvent.click(screen.getByRole('button', { name: '重试' }))
    await expect.element(screen.getByText('通用状态').first()).toBeVisible()
  })
})
