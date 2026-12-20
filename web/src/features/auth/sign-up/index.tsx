import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { usePublicConfigs } from '@/hooks/use-public-configs'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { AuthLayout } from '../auth-layout'
import { useAuthPageGuard } from '../use-setup-guard'
import { SignUpForm } from './components/sign-up-form'

export function SignUp() {
  const { t } = useTranslation()
  const { registrationEnabled, passwordMinLength, passwordPolicy } =
    usePublicConfigs()

  useAuthPageGuard({
    redirectWhenInitialized: false,
    setupTarget: '/setup',
  })

  return (
    <AuthLayout>
      <Card className='mx-auto w-full max-w-sm gap-4 border-border/80 shadow-lg shadow-indigo-500/5'>
        <CardHeader>
          <CardTitle className='text-lg tracking-tight'>
            {registrationEnabled
              ? t('auth.signUpTitle')
              : t('auth.registrationDisabledTitle')}
          </CardTitle>
          <CardDescription>
            {registrationEnabled ? (
              <>
                {t('auth.signUpDesc')} {t('auth.hasAccount')}{' '}
                <Link
                  to='/sign-in'
                  className='underline underline-offset-4 hover:text-primary'
                >
                  {t('auth.signInLink')}
                </Link>
              </>
            ) : (
              t('auth.registrationDisabledDesc')
            )}
          </CardDescription>
        </CardHeader>
        <CardContent>
          {registrationEnabled ? (
            <SignUpForm
              passwordMinLength={passwordMinLength}
              passwordPolicy={passwordPolicy}
            />
          ) : (
            <Button asChild className='w-full'>
              <Link to='/sign-in'>{t('auth.signInLink')}</Link>
            </Button>
          )}
        </CardContent>
      </Card>
    </AuthLayout>
  )
}
