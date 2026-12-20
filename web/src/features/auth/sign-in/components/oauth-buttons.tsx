import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { OAuthProviderIcon } from '@/components/oauth-provider-icon'
import { getOAuthProviders, getOAuthStartUrl } from '../../api'

interface OAuthButtonsProps {
  redirectTo?: string
}

export function OAuthButtons({ redirectTo }: OAuthButtonsProps) {
  const { t } = useTranslation()
  const { data } = useQuery({
    queryKey: ['auth', 'oauth-providers'],
    queryFn: getOAuthProviders,
    staleTime: 5 * 60 * 1000,
    retry: false,
  })

  const providers = data?.items ?? []
  if (providers.length === 0) {
    return null
  }

  return (
    <div className='mt-5 grid gap-3.5'>
      <div className='flex items-center gap-3'>
        <div className='h-px flex-1 bg-border/80' />
        <span className='text-[11px] font-medium tracking-wider text-nowrap text-muted-foreground uppercase'>
          {t('auth.oauth.orContinueWith')}
        </span>
        <div className='h-px flex-1 bg-border/80' />
      </div>
      <div className='grid gap-2.5'>
        {providers.map((provider) => (
          <Button
            key={provider.id}
            type='button'
            variant='outline'
            className='h-11 w-full touch-manipulation gap-2.5 border-border/80 font-medium transition-colors hover:bg-accent/70 motion-safe:active:scale-[0.99] sm:h-10'
            onClick={() => {
              // Top-level navigation is required so the browser follows the cross-site 302 redirect.
              window.location.assign(getOAuthStartUrl(provider.id, redirectTo))
            }}
          >
            <OAuthProviderIcon id={provider.id} type={provider.type} />
            <span>
              {t('auth.oauth.continueWith', {
                provider: provider.display_name || provider.id,
              })}
            </span>
          </Button>
        ))}
      </div>
    </div>
  )
}
