import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { setAppLocale } from '@/i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import { type SysConfigItem } from '../sysconfig-api'
import { SystemConfigsPage } from './index'

const { listConfigsMock, listPublicConfigsMock, authState } = vi.hoisted(
  () => ({
    listConfigsMock: vi.fn(),
    listPublicConfigsMock: vi.fn(),
    authState: {
      roles: ['super_admin'] as string[],
      permissions: [] as string[],
    },
  })
)

vi.mock('../sysconfig-api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../sysconfig-api')>()
  return {
    ...actual,
    sysconfigApi: {
      listConfigs: (...args: unknown[]) => listConfigsMock(...args),
      listPublicConfigs: (...args: unknown[]) => listPublicConfigsMock(...args),
      batchUpsertConfigs: vi.fn(),
    },
  }
})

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
vi.mock('@/components/layout/header-actions', () => ({
  HeaderActions: () => null,
}))

const sampleConfigs: SysConfigItem[] = [
  {
    id: 'c-1',
    key: 'site.name',
    value: 'Tianshu',
    value_type: 'string',
    group_name: 'general',
    description: 'Workspace display name',
    is_public: true,
    is_system: true,
    created_at: '2026-04-01T00:00:00Z',
    updated_at: '2026-04-01T00:00:00Z',
  },
  {
    id: 'c-2',
    key: 'security.password_min_length',
    value: '8',
    value_type: 'number',
    group_name: 'security',
    description: 'Minimum password length policy',
    is_public: true,
    is_system: true,
    created_at: '2026-04-01T00:00:00Z',
    updated_at: '2026-04-01T00:00:00Z',
  },
]

describe('SystemConfigsPage', () => {
  beforeEach(async () => {
    await setAppLocale('zh-CN')
    listConfigsMock.mockReset()
    listPublicConfigsMock.mockReset()
    listPublicConfigsMock.mockResolvedValue([])
    authState.roles = ['super_admin']
    authState.permissions = []
  })

  it('renders only the three structured configuration tabs and defaults to Site Branding', async () => {
    listConfigsMock.mockResolvedValue(sampleConfigs)
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <SystemConfigsPage />
      </QueryClientProvider>
    )

    const tabs = screen.getByRole('tab')
    expect(tabs.all()).toHaveLength(3)
    await expect.element(tabs.nth(0)).toHaveTextContent('站点品牌')
    await expect.element(tabs.nth(0)).toHaveAttribute('aria-selected', 'true')
    await expect.element(tabs.nth(1)).toHaveTextContent('安全与运行策略')
    await expect.element(tabs.nth(2)).toHaveTextContent('登录与 OAuth')
  })

  it('preserves unsaved policy edits when switching tabs', async () => {
    listConfigsMock.mockResolvedValue(sampleConfigs)
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <SystemConfigsPage />
      </QueryClientProvider>
    )

    await userEvent.click(screen.getByRole('tab', { name: '安全与运行策略' }))
    const pwMinInput = screen.getByLabelText('密码最小长度（8-72）')
    await userEvent.clear(pwMinInput)
    await userEvent.fill(pwMinInput, '14')

    await userEvent.click(screen.getByRole('tab', { name: '站点品牌' }))
    await userEvent.click(screen.getByRole('tab', { name: '安全与运行策略' }))

    await expect
      .element(screen.getByLabelText('密码最小长度（8-72）'))
      .toHaveValue(14)
  })

  it('renders ForbiddenError when caller lacks config:read', async () => {
    authState.roles = ['member']
    authState.permissions = []
    listConfigsMock.mockResolvedValue(sampleConfigs)
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <SystemConfigsPage />
      </QueryClientProvider>
    )

    await expect.element(screen.getByText('403')).toBeVisible()
    expect(listConfigsMock).not.toHaveBeenCalled()
  })
})
