import {
  MutationCache,
  QueryClient,
  QueryClientProvider,
} from '@tanstack/react-query'
import { setAppLocale } from '@/i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import { ApiError } from '@/lib/api-client'
import { handleClientError } from '@/lib/query-client'
import type { OAuthProviderAdminListResponse } from '../../oauth-api'
import type { SysConfigItem } from '../../sysconfig-api'
import { AuthOAuthSettings } from './auth-oauth-settings'

const {
  listProvidersMock,
  updateConfigMock,
  createConfigMock,
  toastErrorMock,
} = vi.hoisted(() => ({
  listProvidersMock: vi.fn<() => Promise<OAuthProviderAdminListResponse>>(),
  updateConfigMock: vi.fn(),
  createConfigMock: vi.fn(),
  toastErrorMock: vi.fn(),
}))

vi.mock('sonner', () => ({
  toast: {
    error: (...args: unknown[]) => toastErrorMock(...args),
    success: vi.fn(),
  },
}))

vi.mock('../../oauth-api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../oauth-api')>()
  return {
    ...actual,
    oauthAdminApi: {
      listProviders: () => listProvidersMock(),
      upsertProvider: vi.fn(),
      deleteProvider: vi.fn(),
    },
  }
})

vi.mock('../../sysconfig-api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../sysconfig-api')>()
  return {
    ...actual,
    sysconfigApi: {
      ...actual.sysconfigApi,
      updateConfig: (...args: unknown[]) => updateConfigMock(...args),
      createConfig: (...args: unknown[]) => createConfigMock(...args),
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
        user: { roles: ['super_admin'], permissions: [] },
      },
    }),
}))

function renderWithQuery(ui: React.ReactElement) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
    },
    // Mirror the production MutationCache wiring so error-toast behavior is exercised
    // exactly once per failed mutation (handlers must live in one place only).
    mutationCache: new MutationCache({
      onError: (error) => handleClientError(error),
    }),
  })
  return render(
    <QueryClientProvider client={queryClient}>{ui}</QueryClientProvider>
  )
}

const sampleConfigs: SysConfigItem[] = [
  {
    id: 'cfg-reg',
    key: 'feature.registration_enabled',
    value: 'true',
    value_type: 'boolean',
    group_name: 'feature',
    description: 'Registration switch',
    is_public: true,
    is_system: true,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  },
  {
    id: 'cfg-oauth',
    key: 'feature.oauth_enabled',
    value: 'false',
    value_type: 'boolean',
    group_name: 'feature',
    description: 'OAuth switch',
    is_public: true,
    is_system: true,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  },
]

describe('AuthOAuthSettings', () => {
  beforeEach(async () => {
    vi.clearAllMocks()
    await setAppLocale('en-US')
    listProvidersMock.mockResolvedValue({
      oauth_enabled: false,
      callback_base_url: 'http://localhost:5173',
      encryption_configured: true,
      items: [
        {
          id: 'github',
          type: 'github',
          display_name: 'GitHub',
          enabled: false,
          client_id: 'gh-id',
          has_secret: true,
          secret_hint: '••••1234',
          issuer_url: '',
          redirect_url: '',
          callback_url:
            'http://localhost:5173/api/v1/auth/oauth/github/callback',
          scopes: ['read:user', 'user:email'],
          sort_order: 10,
          is_builtin: true,
          updated_at: '2026-01-01T00:00:00Z',
        },
      ],
    })
    updateConfigMock.mockResolvedValue({
      ...sampleConfigs[1],
      value: 'true',
    })
  })

  it('renders providers and updates feature.oauth_enabled when toggled', async () => {
    const screen = await renderWithQuery(
      <AuthOAuthSettings configs={sampleConfigs} />
    )

    await expect.element(screen.getByText('GitHub')).toBeVisible()
    await expect.element(screen.getByText(/••••1234/)).toBeVisible()

    const switches = screen.getByRole('switch').all()
    // [0] registration, [1] global OAuth, [2] GitHub provider
    await userEvent.click(switches[1])

    expect(updateConfigMock).toHaveBeenCalledWith('cfg-oauth', {
      value: 'true',
      value_type: 'boolean',
      group_name: 'feature',
      description: 'OAuth switch',
      is_public: true,
    })
  })

  it('shows a single error toast when toggling registration is rejected', async () => {
    updateConfigMock.mockRejectedValue(
      new ApiError(400, {
        code: 'CONFIG_SENSITIVE_PUBLIC',
        message: 'Sensitive configuration keys cannot be exposed publicly.',
      })
    )
    const screen = await renderWithQuery(
      <AuthOAuthSettings configs={sampleConfigs} />
    )

    const switches = screen.getByRole('switch').all()
    // [0] registration, [1] global OAuth, [2] GitHub provider
    await userEvent.click(switches[0])

    await vi.waitFor(() => expect(toastErrorMock).toHaveBeenCalled())
    expect(toastErrorMock).toHaveBeenCalledTimes(1)
  })
})
