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
    <div className='mt-4 grid gap-3'>
      <div className='relative flex items-center'>
        <div className='w-full border-t border-border' />
        <span className='px-2 text-xs text-nowrap text-muted-foreground uppercase'>
          {t('auth.oauth.orContinueWith')}
        </span>
        <div className='w-full border-t border-border' />
      </div>
      <div className='grid gap-2'>
        {providers.map((provider) => (
          <Button
            key={provider.id}
            type='button'
            variant='outline'
            className='w-full'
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
