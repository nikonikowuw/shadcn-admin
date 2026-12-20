import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { setAppLocale } from '@/i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import type { SysConfigItem } from '../../sysconfig-api'
import { BrandingSettings } from './branding-settings'

const {
  uploadSiteLogoMock,
  deleteSiteLogoMock,
  updateConfigMock,
  publicConfigState,
  authState,
} = vi.hoisted(() => ({
  uploadSiteLogoMock: vi.fn(),
  deleteSiteLogoMock: vi.fn(),
  updateConfigMock: vi.fn(),
  publicConfigState: {
    siteName: 'Tianshu',
    siteLogoUrl: '',
  },
  authState: {
    roles: ['super_admin'] as string[],
    permissions: [] as string[],
  },
}))

vi.mock('../../sysconfig-api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../sysconfig-api')>()
  return {
    ...actual,
    sysconfigApi: {
      ...actual.sysconfigApi,
      uploadSiteLogo: (...args: unknown[]) => uploadSiteLogoMock(...args),
      deleteSiteLogo: (...args: unknown[]) => deleteSiteLogoMock(...args),
      updateConfig: (...args: unknown[]) => updateConfigMock(...args),
    },
  }
})

vi.mock('@/hooks/use-public-configs', () => ({
  PUBLIC_CONFIGS_QUERY_KEY: ['public-configs'],
  usePublicConfigs: () => ({
    siteName: publicConfigState.siteName,
    siteLogoUrl: publicConfigState.siteLogoUrl,
    registrationEnabled: true,
    passwordMinLength: 8,
    passwordPolicy: {
      minLength: 8,
      requireUppercase: false,
      requireLowercase: false,
      requireDigit: false,
      requireSymbol: false,
    },
    isLoading: false,
  }),
}))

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

const sampleConfigs: SysConfigItem[] = [
  {
    id: 'cfg-name',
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
    id: 'cfg-logo',
    key: 'site.logo_file_id',
    value: '',
    value_type: 'string',
    group_name: 'general',
    description: 'Managed file ID for the custom site logo',
    is_public: false,
    is_system: true,
    created_at: '2026-04-01T00:00:00Z',
    updated_at: '2026-04-01T00:00:00Z',
  },
]

describe('BrandingSettings', () => {
  beforeEach(async () => {
    await setAppLocale('zh-CN')
    uploadSiteLogoMock.mockReset()
    deleteSiteLogoMock.mockReset()
    updateConfigMock.mockReset()
    publicConfigState.siteName = 'Tianshu'
    publicConfigState.siteLogoUrl = ''
    authState.roles = ['super_admin']
    authState.permissions = []
  })

  it('uploads a custom logo and saves updated site name', async () => {
    uploadSiteLogoMock.mockResolvedValue({
      logo_url: '/api/v1/configs/public/logo?v=file-1',
    })
    updateConfigMock.mockResolvedValue({
      ...sampleConfigs[0],
      value: 'Acme Admin',
    })
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <BrandingSettings configs={sampleConfigs} />
      </QueryClientProvider>
    )

    await expect.element(screen.getByText('系统默认')).toBeVisible()

    const fileInput = screen.container.querySelector(
      'input[type="file"]'
    ) as HTMLInputElement
    const file = new File([new Uint8Array([137, 80, 78, 71])], 'brand.png', {
      type: 'image/png',
    })
    await userEvent.upload(fileInput, file)

    await vi.waitFor(() => {
      expect(uploadSiteLogoMock).toHaveBeenCalledOnce()
    })

    const nameInput = screen.getByLabelText('站点显示名称')
    await userEvent.clear(nameInput)
    await userEvent.fill(nameInput, 'Acme Admin')
    await userEvent.click(screen.getByRole('button', { name: '保存' }))

    await vi.waitFor(() => {
      expect(updateConfigMock).toHaveBeenCalledWith('cfg-name', {
        value: 'Acme Admin',
        value_type: 'string',
        group_name: 'general',
        description: 'Workspace display name',
        is_public: true,
      })
    })
  })

  it('resets a configured custom logo back to default', async () => {
    publicConfigState.siteLogoUrl = '/api/v1/configs/public/logo?v=file-1'
    deleteSiteLogoMock.mockResolvedValue({ logo_url: '' })
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <BrandingSettings
          configs={[sampleConfigs[0], { ...sampleConfigs[1], value: 'file-1' }]}
        />
      </QueryClientProvider>
    )

    await expect.element(screen.getByText('自定义')).toBeVisible()
    await userEvent.click(screen.getByRole('button', { name: '恢复默认' }))
    await expect.element(screen.getByText('恢复默认站点 Logo？')).toBeVisible()
    await userEvent.click(
      screen.getByRole('alertdialog').getByRole('button', { name: '恢复默认' })
    )

    await vi.waitFor(() => {
      expect(deleteSiteLogoMock).toHaveBeenCalledOnce()
    })
  })

  it('rejects unsupported logo file types before uploading', async () => {
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <BrandingSettings configs={sampleConfigs} />
      </QueryClientProvider>
    )

    const fileInput = screen.container.querySelector(
      'input[type="file"]'
    ) as HTMLInputElement
    const svgFile = new File(['<svg></svg>'], 'evil.svg', {
      type: 'image/svg+xml',
    })
    await userEvent.upload(fileInput, svgFile)

    expect(uploadSiteLogoMock).not.toHaveBeenCalled()
  })

  it('disables write actions when parent configs failed to load', async () => {
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <BrandingSettings configs={[]} configsError />
      </QueryClientProvider>
    )

    await expect.element(screen.getByText('加载系统参数失败。')).toBeVisible()
    await expect
      .element(screen.getByRole('button', { name: '上传 Logo' }).last())
      .toBeDisabled()
    await expect
      .element(screen.getByRole('button', { name: '保存' }))
      .toBeDisabled()
  })

  it('hides upload and save controls for read-only users', async () => {
    authState.roles = ['viewer']
    authState.permissions = ['config:read']
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <BrandingSettings configs={sampleConfigs} />
      </QueryClientProvider>
    )

    expect(screen.container.querySelector('input[type="file"]')).toBeNull()
    expect(screen.container.querySelector('button[type="submit"]')).toBeNull()
  })
})
