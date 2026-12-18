import { Link, useSearch } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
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
import { UserAuthForm } from './components/user-auth-form'

export function SignIn() {
  const { t } = useTranslation()
  const { registrationEnabled } = usePublicConfigs()
  const { redirect } = useSearch({ from: '/(auth)/sign-in' })
  const safeRedirect = sanitizeRedirectPath(redirect)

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
        </CardContent>
      </Card>
    </AuthLayout>
  )
}
