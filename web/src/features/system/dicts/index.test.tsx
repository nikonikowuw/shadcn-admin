import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { setAppLocale } from '@/i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import type { DictItem, DictTypeItem } from '../sysconfig-api'
import { SystemDictsPage } from './index'

const { listDictTypesMock, listDictItemsMock, authState } = vi.hoisted(() => ({
  listDictTypesMock: vi.fn(),
  listDictItemsMock: vi.fn(),
  authState: {
    roles: ['super_admin'] as string[],
    permissions: [] as string[],
  },
}))

vi.mock('../sysconfig-api', () => ({
  sysconfigApi: {
    listDictTypes: (...args: unknown[]) => listDictTypesMock(...args),
    listDictItems: (...args: unknown[]) => listDictItemsMock(...args),
    createDictType: vi.fn(),
    updateDictType: vi.fn(),
    deleteDictType: vi.fn(),
    createDictItem: vi.fn(),
    updateDictItem: vi.fn(),
    deleteDictItem: vi.fn(),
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
vi.mock('@/components/language-switch', () => ({ LanguageSwitch: () => null }))
vi.mock('@/components/theme-switch', () => ({ ThemeSwitch: () => null }))
vi.mock('@/components/profile-dropdown', () => ({
  ProfileDropdown: () => null,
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
    authState.roles = ['super_admin']
    authState.permissions = []
  })

  it('loads items for selected dictionary type, displays remark and disabled badge', async () => {
    listDictTypesMock.mockResolvedValue(sampleTypes)
    listDictItemsMock.mockImplementation((typeId: string) =>
      Promise.resolve(itemsByType[typeId] ?? [])
    )
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <SystemDictsPage />
      </QueryClientProvider>
    )

    await expect.element(screen.getByText('启用中')).toBeVisible()
    await expect.element(screen.getByText('默认可用')).toBeVisible()
    await expect.element(screen.getByText('禁用')).toBeVisible()
    await userEvent.click(screen.getByText('订单状态'))
    await expect.element(screen.getByText('已支付')).toBeVisible()
    expect(listDictItemsMock).toHaveBeenCalledWith('dt-2')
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

  it('uses 5-column empty colSpan and hides write buttons for read-only users', async () => {
    authState.roles = ['viewer']
    authState.permissions = ['dict:read']
    listDictTypesMock.mockResolvedValue([sampleTypes[0]])
    listDictItemsMock.mockResolvedValue([])
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <SystemDictsPage />
      </QueryClientProvider>
    )

    const emptyCell = screen.getByText('当前字典下暂无选项。')
    await expect.element(emptyCell).toBeVisible()
    await expect.element(emptyCell).toHaveAttribute('colspan', '5')
    await expect
      .element(screen.getByRole('button', { name: '新增字典' }))
      .not.toBeInTheDocument()
    await expect
      .element(screen.getByRole('button', { name: '新增字典项' }))
      .not.toBeInTheDocument()
    await expect
      .element(screen.getByRole('button', { name: '编辑' }).first())
      .not.toBeInTheDocument()
  })

  it('follows filteredTypes when the active type is filtered out', async () => {
    listDictTypesMock.mockResolvedValue(sampleTypes)
    listDictItemsMock.mockImplementation((typeId: string) =>
      Promise.resolve(itemsByType[typeId] ?? [])
    )
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <SystemDictsPage />
      </QueryClientProvider>
    )

    await expect.element(screen.getByText('启用中')).toBeVisible()
    await userEvent.fill(
      screen.getByPlaceholder('按编码或名称搜索...'),
      'order'
    )
    await expect.element(screen.getByText('已支付')).toBeVisible()

    await userEvent.fill(screen.getByPlaceholder('按编码或名称搜索...'), 'nope')
    await expect
      .element(
        screen.getByText('请在左侧选择一个字典类型以管理其选项。').first()
      )
      .toBeVisible()
  })

  it('rejects non-integer sort order in DictItemDialog', async () => {
    listDictTypesMock.mockResolvedValue([sampleTypes[0]])
    listDictItemsMock.mockResolvedValue(itemsByType['dt-1'])
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <SystemDictsPage />
      </QueryClientProvider>
    )

    await userEvent.click(screen.getByRole('button', { name: '新增字典项' }))
    await userEvent.fill(screen.getByLabelText('显示文本'), '待审')
    await userEvent.fill(screen.getByLabelText('字典值'), 'pending')
    await userEvent.fill(screen.getByLabelText('排序'), '1.5')
    await userEvent.click(screen.getByRole('button', { name: '创建' }))

    await expect
      .element(screen.getByRole('alert'))
      .toHaveTextContent('排序值须为有效的 32 位整数。')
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
      .element(screen.getByRole('alert'))
      .toHaveTextContent('仅支持字母、数字及 . _ : -，长度 2–64。')

    await userEvent.click(screen.getByRole('button', { name: '取消' }))
    await userEvent.click(
      screen.getByRole('button', { name: '新增字典', exact: true })
    )
    await expect.element(screen.getByLabelText('字典编码')).toHaveValue('')
    await expect.element(screen.getByRole('alert')).not.toBeInTheDocument()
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
