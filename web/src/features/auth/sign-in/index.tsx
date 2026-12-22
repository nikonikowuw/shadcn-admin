import { useEffect, useRef, useState } from 'react'
import { Link, useNavigate, useSearch } from '@tanstack/react-router'
import { AlertCircle } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { usePublicConfigs } from '@/hooks/use-public-configs'
import {
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
} from '@/components/ui/card'
import { sanitizeRedirectPath } from '../api'
import { AuthLayout } from '../auth-layout'
import { useAuthPageGuard } from '../use-setup-guard'
import { OAuthButtons } from './components/oauth-buttons'
import { UserAuthForm } from './components/user-auth-form'

export function SignIn() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { registrationEnabled } = usePublicConfigs()
  const { redirect, oauth_error: oauthError } = useSearch({
    from: '/(auth)/sign-in',
  })
  const safeRedirect = sanitizeRedirectPath(redirect)
  const shownOAuthErrorRef = useRef<string | null>(null)
  const [persistedOAuthError, setPersistedOAuthError] = useState<string | null>(
    null
  )

  useEffect(() => {
    if (!oauthError || shownOAuthErrorRef.current === oauthError) {
      return
    }
    shownOAuthErrorRef.current = oauthError
    setPersistedOAuthError(oauthError)
    void navigate({
      to: '/sign-in',
      search: redirect ? { redirect } : {},
      replace: true,
    })
  }, [navigate, oauthError, redirect])

  useAuthPageGuard({
    redirectWhenInitialized: false,
    setupTarget: '/setup',
    authenticatedRedirect: safeRedirect,
  })

  return (
    <AuthLayout>
      <Card className='mx-auto w-full max-w-[400px] gap-6 border-border/70 bg-card/95 py-7 shadow-xl shadow-slate-950/5 backdrop-blur-sm dark:shadow-black/30'>
        <CardHeader className='gap-1.5 text-center'>
          <h1
            data-slot='card-title'
            className='text-2xl leading-none font-semibold tracking-tight text-balance'
          >
            {t('auth.signInTitle')}
          </h1>
          <CardDescription className='text-sm leading-relaxed text-balance text-muted-foreground'>
            {t('auth.signInDesc')}
          </CardDescription>
        </CardHeader>
        <CardContent>
          {persistedOAuthError && (
            <div
              role='alert'
              className='mb-4 flex items-start gap-2 rounded-md border border-destructive/30 bg-destructive/10 px-3 py-2.5 text-sm text-destructive'
            >
              <AlertCircle
                aria-hidden='true'
                className='mt-0.5 size-4 shrink-0'
              />
              <span>
                {t(`auth.oauth.errors.${persistedOAuthError}`, {
                  defaultValue: t('auth.oauth.errors.AUTH_OAUTH_FAILED'),
                })}
              </span>
            </div>
          )}
          <UserAuthForm redirectTo={redirect} />
          <OAuthButtons redirectTo={redirect} />
        </CardContent>
        <CardFooter className='flex-col gap-2 border-t border-border/60 pt-5 text-center text-sm text-muted-foreground'>
          {registrationEnabled && (
            <p>
              {t('auth.noAccount')}{' '}
              <Link
                to='/sign-up'
                className='rounded-sm font-medium text-nowrap text-primary underline-offset-4 hover:underline focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:ring-offset-2 focus-visible:outline-none'
              >
                {t('auth.signUpLink')}
              </Link>
            </p>
          )}
          <p className='text-xs text-muted-foreground'>
            {t('auth.forgotPasswordHint')}
          </p>
        </CardFooter>
      </Card>
    </AuthLayout>
  )
}
