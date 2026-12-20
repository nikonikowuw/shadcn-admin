import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { BrandLogo } from './brand-logo'

const { publicConfigState } = vi.hoisted(() => ({
  publicConfigState: {
    siteName: 'Tianshu',
    siteLogoUrl: '',
  },
}))

vi.mock('@/hooks/use-public-configs', () => ({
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

describe('BrandLogo', () => {
  it('renders built-in vector mark when no custom logo is configured', async () => {
    publicConfigState.siteLogoUrl = ''
    const qc = new QueryClient()
    const screen = await render(
      <QueryClientProvider client={qc}>
        <BrandLogo />
      </QueryClientProvider>
    )

    expect(screen.container.querySelector('svg')).not.toBeNull()
    expect(screen.container.querySelector('img')).toBeNull()
  })

  it('renders custom image and falls back to built-in vector mark on load error', async () => {
    publicConfigState.siteName = 'Acme'
    publicConfigState.siteLogoUrl = '/api/v1/configs/public/logo?v=broken'
    const qc = new QueryClient()
    const screen = await render(
      <QueryClientProvider client={qc}>
        <BrandLogo />
      </QueryClientProvider>
    )

    const img = screen.container.querySelector('img')
    expect(img).not.toBeNull()
    expect(img?.getAttribute('alt')).toBe('Acme')

    img?.dispatchEvent(new Event('error'))

    await vi.waitFor(() => {
      expect(screen.container.querySelector('img')).toBeNull()
      expect(screen.container.querySelector('svg')).not.toBeNull()
    })
  })
})
