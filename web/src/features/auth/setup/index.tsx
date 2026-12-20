import { useMemo, useState } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useNavigate } from '@tanstack/react-router'
import type { TFunction } from 'i18next'
import { Loader2, ShieldCheck } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import {
  type PasswordPolicyValues,
  applyPasswordPolicyIssues,
  usePublicConfigs,
} from '@/hooks/use-public-configs'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { PasswordInput } from '@/components/password-input'
import { handleAuthFormError, setupSystem } from '../api'
import { AuthLayout } from '../auth-layout'
import { useAuthPageGuard } from '../use-setup-guard'

function createSetupSchema(t: TFunction, passwordPolicy: PasswordPolicyValues) {
  return z.object({
    email: z.email({
      error: (iss) =>
        iss.input === ''
          ? t('auth.validation.emailRequired')
          : t('auth.validation.emailInvalid'),
    }),
    display_name: z
      .string()
      .trim()
      .min(1, t('auth.validation.displayNameRequired'))
      .max(100, t('auth.validation.displayNameMax', { max: 100 })),
    password: z
      .string()
      .min(1, t('auth.validation.passwordRequired'))
      .refine((value) => Array.from(value).length >= passwordPolicy.minLength, {
        message: t('auth.validation.passwordMin', {
          min: passwordPolicy.minLength,
        }),
      })
      .refine((value) => Array.from(value).length <= 72, {
        message: t('auth.validation.passwordMax', { max: 72 }),
      })
      .superRefine((value, ctx) => {
        applyPasswordPolicyIssues(
          value,
          passwordPolicy,
          (message) => ctx.addIssue({ code: 'custom', message }),
          t
        )
      }),
  })
}

type SetupFormValues = z.infer<ReturnType<typeof createSetupSchema>>

export function Setup() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const login = useAuthStore((s) => s.auth.login)
  const [isLoading, setIsLoading] = useState(false)
  const { passwordPolicy } = usePublicConfigs()

  useAuthPageGuard({
    redirectWhenInitialized: true,
    setupTarget: '/sign-in',
  })

  const formSchema = useMemo(
    () => createSetupSchema(t, passwordPolicy),
    [t, passwordPolicy]
  )

  const form = useForm<SetupFormValues>({
    resolver: zodResolver(formSchema),
    defaultValues: {
      email: '',
      display_name: t('auth.setupDisplayNameDefault'),
      password: '',
    },
  })

  async function onSubmit(data: SetupFormValues) {
    setIsLoading(true)
    const email = data.email.trim()
    const displayName = data.display_name.trim()
    let created = false

    try {
      await setupSystem({
        email,
        display_name: displayName,
        password: data.password,
      })
      created = true
      await login({ email, password: data.password })
      toast.success(t('auth.setupSuccess'))
      void navigate({ to: '/', replace: true })
    } catch (err) {
      if (created) {
        // Account already exists after /auth/setup succeeded; send the user to sign-in
        // instead of leaving them on /setup where retrying would hit 409 Conflict.
        toast.success(t('auth.setupInitializedLoginNeeded'))
        void navigate({ to: '/sign-in', replace: true })
        return
      }
      handleAuthFormError(err, form.setError, {
        email: 'email',
        display_name: 'display_name',
        password: 'password',
      })
    } finally {
      setIsLoading(false)
    }
  }

  return (
    <AuthLayout>
      <Card className='mx-auto w-full max-w-sm gap-4 border-border/80 shadow-lg shadow-indigo-500/5'>
        <CardHeader>
          <CardTitle className='text-lg tracking-tight'>
            {t('auth.setupTitle')}
          </CardTitle>
          <CardDescription>{t('auth.setupDesc')}</CardDescription>
        </CardHeader>
        <CardContent>
          <Form {...form}>
            <form onSubmit={form.handleSubmit(onSubmit)} className='grid gap-3'>
              <FormField
                control={form.control}
                name='email'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('auth.email')}</FormLabel>
                    <FormControl>
                      <Input
                        type='email'
                        autoComplete='email'
                        placeholder={t('auth.emailPlaceholder')}
                        {...field}
                      />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
              <FormField
                control={form.control}
                name='display_name'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('auth.displayName')}</FormLabel>
                    <FormControl>
                      <Input
                        autoComplete='name'
                        placeholder={t('auth.displayNamePlaceholder')}
                        {...field}
                      />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
              <FormField
                control={form.control}
                name='password'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('auth.password')}</FormLabel>
                    <FormControl>
                      <PasswordInput
                        autoComplete='new-password'
                        placeholder={t('auth.passwordPlaceholder')}
                        {...field}
                      />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
              <Button
                type='submit'
                className='mt-2 w-full'
                disabled={isLoading}
              >
                {isLoading ? (
                  <>
                    <Loader2 className='animate-spin' />
                    {t('auth.setupInitializing')}
                  </>
                ) : (
                  <>
                    <ShieldCheck />
                    {t('auth.setupBtn')}
                  </>
                )}
              </Button>
            </form>
          </Form>
        </CardContent>
      </Card>
    </AuthLayout>
  )
}
