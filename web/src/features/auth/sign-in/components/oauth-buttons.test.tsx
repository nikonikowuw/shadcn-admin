import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { setAppLocale } from '@/i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { getOAuthProviders, getOAuthStartUrl } from '../../api'
import { OAuthButtons } from './oauth-buttons'

vi.mock('../../api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../api')>()
  return {
    ...actual,
    getOAuthProviders: vi.fn(),
  }
})

function renderWithQuery(ui: React.ReactElement) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
    },
  })
  return render(
    <QueryClientProvider client={queryClient}>{ui}</QueryClientProvider>
  )
}

describe('OAuthButtons', () => {
  beforeEach(async () => {
    vi.clearAllMocks()
    await setAppLocale('en-US')
  })

  it('renders nothing when no OAuth providers are enabled', async () => {
    vi.mocked(getOAuthProviders).mockResolvedValue({ items: [] })
    const screen = await renderWithQuery(<OAuthButtons />)
    await expect(screen.container.textContent).toBe('')
  })

  it('renders built-in and custom OIDC provider buttons from the API', async () => {
    vi.mocked(getOAuthProviders).mockResolvedValue({
      items: [
        { id: 'github', type: 'github', display_name: 'GitHub' },
        { id: 'google', type: 'oidc', display_name: 'Google' },
        { id: 'corp_sso', type: 'oidc', display_name: 'Corp SSO' },
      ],
    })

    const screen = await renderWithQuery(
      <OAuthButtons redirectTo='/dashboard' />
    )
    await expect
      .element(screen.getByRole('button', { name: /Continue with GitHub/i }))
      .toBeVisible()
    await expect
      .element(screen.getByRole('button', { name: /Continue with Google/i }))
      .toBeVisible()
    await expect
      .element(screen.getByRole('button', { name: /Continue with Corp SSO/i }))
      .toBeVisible()
  })

  it('sanitizes redirect parameter in generated start URL', () => {
    expect(getOAuthStartUrl('github', 'https://evil.com')).toBe(
      '/api/v1/auth/oauth/github/start'
    )
    expect(getOAuthStartUrl('google', '/tasks?page=2')).toBe(
      '/api/v1/auth/oauth/google/start?redirect=%2Ftasks%3Fpage%3D2'
    )
  })
})
