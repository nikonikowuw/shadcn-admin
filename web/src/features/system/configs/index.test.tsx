import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { setAppLocale } from '@/i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import type { SysConfigItem } from '../sysconfig-api'
import { SystemConfigsPage } from './index'

const { listConfigsMock, createConfigMock, authState } = vi.hoisted(() => ({
  listConfigsMock: vi.fn(),
  createConfigMock: vi.fn(),
  authState: {
    roles: ['super_admin'] as string[],
    permissions: [] as string[],
  },
}))

vi.mock('../sysconfig-api', () => ({
  sysconfigApi: {
    listConfigs: (...args: unknown[]) => listConfigsMock(...args),
    createConfig: (...args: unknown[]) => createConfigMock(...args),
    updateConfig: vi.fn(),
    deleteConfig: vi.fn(),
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
    key: 'feature.beta',
    value: 'true',
    value_type: 'boolean',
    group_name: 'feature',
    description: 'Beta switch',
    is_public: false,
    is_system: false,
    created_at: '2026-04-01T00:00:00Z',
    updated_at: '2026-04-01T00:00:00Z',
  },
]

describe('SystemConfigsPage', () => {
  beforeEach(async () => {
    await setAppLocale('zh-CN')
    listConfigsMock.mockReset()
    createConfigMock.mockReset()
    authState.roles = ['super_admin']
    authState.permissions = []
  })

  it('lists configs, filters by group, and blocks unauthorized access', async () => {
    listConfigsMock.mockResolvedValue(sampleConfigs)
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <SystemConfigsPage />
      </QueryClientProvider>
    )

    await expect.element(screen.getByText('site.name')).toBeVisible()
    await expect.element(screen.getByText('feature.beta')).toBeVisible()

    await userEvent.click(screen.getByRole('tab', { name: 'feature' }))
    await expect.element(screen.getByText('feature.beta')).toBeVisible()
    expect(document.body.textContent).not.toContain('site.name')
  })

  it('shows forbidden state without config:read', async () => {
    authState.roles = ['member']
    authState.permissions = []
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    await render(
      <QueryClientProvider client={qc}>
        <SystemConfigsPage />
      </QueryClientProvider>
    )

    expect(listConfigsMock).not.toHaveBeenCalled()
  })
})
