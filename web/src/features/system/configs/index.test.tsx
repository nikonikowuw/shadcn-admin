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

const {
  listConfigsMock,
  listConfigGroupsMock,
  createConfigMock,
  listPublicConfigsMock,
  authState,
} = vi.hoisted(() => ({
  listConfigsMock: vi.fn(),
  listConfigGroupsMock: vi.fn(),
  createConfigMock: vi.fn(),
  listPublicConfigsMock: vi.fn(),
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
      listPublicConfigs: (...args: unknown[]) => listPublicConfigsMock(...args),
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
    listPublicConfigsMock.mockReset()
    listPublicConfigsMock.mockResolvedValue([])
    authState.roles = ['super_admin']
    authState.permissions = []
    listConfigGroupsMock.mockResolvedValue(['feature', 'general'])
  })

  it('lists configs and filters by group through the toolbar faceted filter', async () => {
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
    await expect.element(screen.getByText('true')).toBeVisible()
    await expect
      .element(screen.getByText('feature', { exact: true }))
      .toBeVisible()

    await userEvent.click(screen.getByRole('button', { name: '分组' }).first())
    await userEvent.click(screen.getByRole('option', { name: /feature/ }))
    await expect.element(screen.getByText('feature.beta')).toBeVisible()
    expect(document.body.textContent).not.toContain('site.name')
    expect(listConfigsMock).toHaveBeenCalledWith()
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
    const keyInput = screen.getByLabelText('参数键', { exact: true })
    await userEvent.fill(keyInput, 'smtp.password')
    await expect
      .element(screen.getByText(/敏感参数键禁止设置为公开可见/))
      .toBeVisible()

    await userEvent.click(screen.getByRole('button', { name: '取消' }))
    await userEvent.click(screen.getByRole('button', { name: '新增参数' }))
    await expect
      .element(screen.getByLabelText('参数键', { exact: true }))
      .toHaveValue('')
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

  it('clears stale group filter when the selected group no longer exists', async () => {
    listConfigGroupsMock.mockResolvedValueOnce(['feature', 'general'])
    listConfigsMock.mockResolvedValue(sampleConfigs)
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <SystemConfigsPage />
      </QueryClientProvider>
    )

    await userEvent.click(screen.getByRole('button', { name: '分组' }).first())
    await userEvent.click(screen.getByRole('option', { name: /feature/ }))
    await vi.waitFor(() => {
      expect(document.body.textContent).not.toContain('site.name')
    })

    listConfigGroupsMock.mockResolvedValue(['general'])
    await qc.invalidateQueries({ queryKey: ['system-configs', 'groups'] })

    await vi.waitFor(() => {
      expect(document.body.textContent).toContain('site.name')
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
      screen.getByLabelText('参数键', { exact: true }),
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

  it('shows error state with retry button when loading configs fails', async () => {
    listConfigsMock.mockRejectedValueOnce(new Error('boom'))
    listConfigsMock.mockResolvedValueOnce(sampleConfigs)
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <SystemConfigsPage />
      </QueryClientProvider>
    )

    await expect.element(screen.getByText('加载系统参数失败。')).toBeVisible()
    await userEvent.click(screen.getByRole('button', { name: '重试' }))
    await expect.element(screen.getByText('site.name')).toBeVisible()
  })

  it('masks sensitive config values in the parameters table', async () => {
    listConfigsMock.mockResolvedValue([
      ...sampleConfigs,
      {
        id: 'c-secret',
        key: 'smtp.password',
        value: 'super-secret-value',
        value_type: 'string',
        group_name: 'mail',
        description: 'SMTP password',
        is_public: false,
        is_system: false,
        created_at: '2026-04-01T00:00:00Z',
        updated_at: '2026-04-01T00:00:00Z',
      },
    ])
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <SystemConfigsPage />
      </QueryClientProvider>
    )

    await expect.element(screen.getByText('smtp.password')).toBeVisible()
    await expect.element(screen.getByText('••••••••')).toBeVisible()
    expect(document.body.textContent).not.toContain('super-secret-value')
  })

  it('preserves unsaved policy edits when switching tabs', async () => {
    listConfigsMock.mockResolvedValue([
      ...sampleConfigs,
      {
        id: 'c-pw-min',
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
    ])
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

    await userEvent.click(screen.getByRole('tab', { name: '系统参数' }))
    await userEvent.click(screen.getByRole('tab', { name: '安全与运行策略' }))

    await expect
      .element(screen.getByLabelText('密码最小长度（8-72）'))
      .toHaveValue(14)
  })
})
