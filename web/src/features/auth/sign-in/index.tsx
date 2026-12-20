import { useEffect, useRef } from 'react'
import { Link, useNavigate, useSearch } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { usePublicConfigs } from '@/hooks/use-public-configs'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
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

  useEffect(() => {
    if (!oauthError || shownOAuthErrorRef.current === oauthError) {
      return
    }
    shownOAuthErrorRef.current = oauthError
    toast.error(
      t(`auth.oauth.errors.${oauthError}`, {
        defaultValue: t('auth.oauth.errors.AUTH_OAUTH_FAILED'),
      })
    )
    void navigate({
      to: '/sign-in',
      search: redirect ? { redirect } : {},
      replace: true,
    })
  }, [navigate, oauthError, redirect, t])

  useAuthPageGuard({
    redirectWhenInitialized: false,
    setupTarget: '/setup',
    authenticatedRedirect: safeRedirect,
  })

  return (
    <AuthLayout>
      <Card className='mx-auto w-full max-w-sm gap-4 border-border/80 shadow-lg shadow-indigo-500/5'>
        <CardHeader>
          <CardTitle className='text-lg tracking-tight'>
            {t('auth.signInTitle')}
          </CardTitle>
          <CardDescription>
            {t('auth.signInDesc')}
            {registrationEnabled && (
              <>
                {' '}
                {t('auth.noAccount')}{' '}
                <Link
                  to='/sign-up'
                  className='text-nowrap underline underline-offset-4 hover:text-primary'
                >
                  {t('auth.signUpLink')}
                </Link>
              </>
            )}
          </CardDescription>
        </CardHeader>
        <CardContent>
          <UserAuthForm redirectTo={redirect} />
          <OAuthButtons redirectTo={redirect} />
        </CardContent>
      </Card>
    </AuthLayout>
  )
}
