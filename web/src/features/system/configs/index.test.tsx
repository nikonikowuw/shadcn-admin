import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { setAppLocale } from '@/i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import {
  STRICT_NUMBER_PATTERN,
  type SysConfigItem,
  isSensitiveConfigKey,
} from '../sysconfig-api'
import { SystemConfigsPage } from './index'

const { listConfigsMock, listConfigGroupsMock, createConfigMock, authState } =
  vi.hoisted(() => ({
    listConfigsMock: vi.fn(),
    listConfigGroupsMock: vi.fn(),
    createConfigMock: vi.fn(),
    authState: {
      roles: ['super_admin'] as string[],
      permissions: [] as string[],
    },
  }))

vi.mock('../sysconfig-api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../sysconfig-api')>()
  return {
    ...actual,
    sysconfigApi: {
      listConfigs: (...args: unknown[]) => listConfigsMock(...args),
      listConfigGroups: (...args: unknown[]) => listConfigGroupsMock(...args),
      createConfig: (...args: unknown[]) => createConfigMock(...args),
      updateConfig: vi.fn(),
      deleteConfig: vi.fn(),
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
    listConfigGroupsMock.mockReset()
    createConfigMock.mockReset()
    authState.roles = ['super_admin']
    authState.permissions = []
    listConfigGroupsMock.mockResolvedValue(['feature', 'general'])
  })

  it('lists configs and passes selected group to server query', async () => {
    listConfigsMock.mockImplementation(
      async (params?: { group?: string; search?: string }) => {
        if (params?.group) {
          return sampleConfigs.filter((c) => c.group_name === params.group)
        }
        return sampleConfigs
      }
    )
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
    await vi.waitFor(() => {
      expect(listConfigsMock).toHaveBeenCalledWith({
        group: 'feature',
        search: undefined,
      })
    })
    expect(document.body.textContent).not.toContain('site.name')
  })

  it('resets create dialog state when closed and reopened and blocks sensitive public keys', async () => {
    listConfigsMock.mockResolvedValue(sampleConfigs)
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <SystemConfigsPage />
      </QueryClientProvider>
    )

    await userEvent.click(screen.getByRole('button', { name: '新增参数' }))
    const keyInput = screen.getByLabelText('参数键')
    await userEvent.fill(keyInput, 'smtp.password')
    await expect
      .element(screen.getByText(/敏感参数键禁止设置为公开可见/))
      .toBeVisible()

    await userEvent.click(screen.getByRole('button', { name: '取消' }))
    await userEvent.click(screen.getByRole('button', { name: '新增参数' }))
    await expect.element(screen.getByLabelText('参数键')).toHaveValue('')
  })

  it('uses 6-column empty colSpan for read-only users', async () => {
    authState.roles = ['viewer']
    authState.permissions = ['config:read']
    listConfigsMock.mockResolvedValue([])
    listConfigGroupsMock.mockResolvedValue([])
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <SystemConfigsPage />
      </QueryClientProvider>
    )

    const emptyCell = screen.getByText('暂无系统参数。')
    await expect.element(emptyCell).toBeVisible()
    await expect.element(emptyCell).toHaveAttribute('colspan', '6')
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
    expect(listConfigGroupsMock).not.toHaveBeenCalled()
  })

  it('matches backend sensitive-key and strict-number rules including camelCase', () => {
    for (const key of [
      'smtp.password',
      'smtpPassword',
      'user.passwords',
      'auth.jwt_secret',
      'jwtSecret',
      'openai.api_key',
      'openaiApiKey',
      'openai.api_keys',
      'HTTPAuthKey',
      'accessToken',
      'db.dsn',
      'database.url',
      'redis.url',
      'db.connection_string',
      'provider.secretkey',
      'provider.secret_keys',
      'cloud.accesskey',
      'cloud.access_keys',
      'git.sshkey',
      'git.ssh_keys',
      'auth.client_secrets',
    ]) {
      expect(isSensitiveConfigKey(key)).toBe(true)
    }

    for (const key of [
      'security.password_min_length',
      'security.passwordMinLength',
      'site.name',
      'feature.registration_enabled',
    ]) {
      expect(isSensitiveConfigKey(key)).toBe(false)
    }

    for (const valid of ['0', '42', '-3.14', '1e5', '-3.14e2']) {
      expect(STRICT_NUMBER_PATTERN.test(valid)).toBe(true)
    }
    for (const invalid of ['1_000', '0x1p2', 'NaN', 'Inf', '+1']) {
      expect(STRICT_NUMBER_PATTERN.test(invalid)).toBe(false)
    }
  })

  it('falls back to all groups when the selected group no longer exists', async () => {
    listConfigGroupsMock.mockResolvedValueOnce(['feature', 'general'])
    listConfigsMock.mockImplementation(async (params?: { group?: string }) =>
      params?.group === 'feature' ? [sampleConfigs[1]] : [sampleConfigs[0]]
    )
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <SystemConfigsPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByRole('tab', { name: 'feature' }))
      .toBeVisible()
    await userEvent.click(screen.getByRole('tab', { name: 'feature' }))
    await expect
      .element(screen.getByRole('tab', { name: 'feature' }))
      .toHaveAttribute('data-state', 'active')

    listConfigGroupsMock.mockResolvedValue(['general'])
    await qc.invalidateQueries({ queryKey: ['system-configs', 'groups'] })

    await expect
      .element(screen.getByRole('tab', { name: '全部分组' }))
      .toHaveAttribute('data-state', 'active')
    await vi.waitFor(() => {
      expect(listConfigsMock).toHaveBeenLastCalledWith({
        group: undefined,
        search: undefined,
      })
    })
  })

  it('validates security.password_min_length integer bounds in the dialog', async () => {
    listConfigsMock.mockResolvedValue(sampleConfigs)
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <SystemConfigsPage />
      </QueryClientProvider>
    )

    await userEvent.click(screen.getByRole('button', { name: '新增参数' }))
    await userEvent.fill(
      screen.getByLabelText('参数键'),
      'security.password_min_length'
    )
    await userEvent.click(screen.getByRole('combobox', { name: '数据类型' }))
    await userEvent.click(screen.getByRole('option', { name: '数值' }))
    await userEvent.fill(screen.getByLabelText('参数值'), '4')
    await userEvent.click(screen.getByRole('button', { name: '创建' }))

    await expect
      .element(screen.getByText('密码最小长度须为 8 至 72 之间的整数。'))
      .toBeVisible()
    expect(createConfigMock).not.toHaveBeenCalled()
  })
})
