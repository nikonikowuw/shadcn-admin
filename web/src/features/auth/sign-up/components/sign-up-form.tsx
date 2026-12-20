import { useMemo, useState } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useNavigate } from '@tanstack/react-router'
import type { TFunction } from 'i18next'
import { Loader2, UserPlus } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { cn } from '@/lib/utils'
import {
  type PasswordPolicyValues,
  applyPasswordPolicyIssues,
  resolvePasswordPolicy,
} from '@/hooks/use-public-configs'
import { Button } from '@/components/ui/button'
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
import { handleAuthFormError } from '../../api'

function createSignUpSchema(
  t: TFunction,
  passwordPolicy: PasswordPolicyValues
) {
  const passwordMinLength = passwordPolicy.minLength
  return z
    .object({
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
        .max(80, t('auth.validation.displayNameMax', { max: 80 })),
      password: z
        .string()
        .min(1, t('auth.validation.passwordRequired'))
        .refine((value) => Array.from(value).length >= passwordMinLength, {
          message: t('auth.validation.passwordMin', { min: passwordMinLength }),
        })
        .refine((value) => Array.from(value).length <= 72, {
          message: t('auth.validation.passwordMax', { max: 72 }),
        })
        .superRefine((val, ctx) => {
          applyPasswordPolicyIssues(
            val,
            passwordPolicy,
            (message) => ctx.addIssue({ code: 'custom', message }),
            t
          )
        }),
      confirmPassword: z
        .string()
        .min(1, t('auth.validation.confirmPasswordRequired')),
    })
    .refine((data) => data.password === data.confirmPassword, {
      message: t('auth.validation.passwordMismatch'),
      path: ['confirmPassword'],
    })
}

type SignUpFormValues = z.infer<ReturnType<typeof createSignUpSchema>>

interface SignUpFormProps extends React.HTMLAttributes<HTMLFormElement> {
  passwordMinLength?: number
  passwordPolicy?: PasswordPolicyValues
}

export function SignUpForm({
  className,
  passwordMinLength = 8,
  passwordPolicy,
  ...props
}: SignUpFormProps) {
  const { t } = useTranslation()
  const [isLoading, setIsLoading] = useState(false)
  const navigate = useNavigate()
  const { auth } = useAuthStore()

  const effectivePolicy = useMemo(
    () => resolvePasswordPolicy(passwordPolicy, passwordMinLength),
    [passwordMinLength, passwordPolicy]
  )

  const formSchema = useMemo(
    () => createSignUpSchema(t, effectivePolicy),
    [t, effectivePolicy]
  )

  const form = useForm<SignUpFormValues>({
    resolver: zodResolver(formSchema),
    defaultValues: {
      email: '',
      display_name: '',
      password: '',
      confirmPassword: '',
    },
  })

  async function onSubmit(data: SignUpFormValues) {
    setIsLoading(true)
    try {
      await auth.register({
        email: data.email.trim(),
        password: data.password,
        display_name: data.display_name.trim(),
      })
      toast.success(t('auth.signUpSuccess'))
      void navigate({ to: '/', replace: true })
    } catch (err) {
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
    <Form {...form}>
      <form
        onSubmit={form.handleSubmit(onSubmit)}
        className={cn('grid gap-3', className)}
        {...props}
      >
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
        <FormField
          control={form.control}
          name='confirmPassword'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('auth.confirmPassword')}</FormLabel>
              <FormControl>
                <PasswordInput
                  autoComplete='new-password'
                  placeholder='********'
                  {...field}
                />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
        <Button type='submit' className='mt-2' disabled={isLoading}>
          {isLoading ? <Loader2 className='animate-spin' /> : <UserPlus />}
          {t('auth.signUpBtn')}
        </Button>
      </form>
    </Form>
  )
}
