import { useMemo } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { apiRequest } from '@/lib/api-client'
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
import { PasswordInput } from '@/components/password-input'

function createChangePasswordSchema(
  t: TFunction,
  passwordPolicy: PasswordPolicyValues
) {
  const passwordMinLength = passwordPolicy.minLength
  return z
    .object({
      current_password: z
        .string()
        .min(1, t('settings.security.validation.currentPasswordRequired'))
        .refine((value) => Array.from(value).length <= 128, {
          message: t('auth.validation.passwordMax', { max: 128 }),
        }),
      new_password: z
        .string()
        .min(1, t('settings.security.validation.newPasswordRequired'))
        .refine((value) => Array.from(value).length >= passwordMinLength, {
          message: t('settings.security.validation.newPasswordMin', {
            min: passwordMinLength,
          }),
        })
        .refine((value) => Array.from(value).length <= 72, {
          message: t('settings.security.validation.newPasswordMax', {
            max: 72,
          }),
        })
        .superRefine((val, ctx) => {
          applyPasswordPolicyIssues(
            val,
            passwordPolicy,
            (message) => ctx.addIssue({ code: 'custom', message }),
            t
          )
        }),
      confirm_password: z
        .string()
        .min(1, t('settings.security.validation.confirmPasswordRequired')),
    })
    .refine((data) => data.new_password !== data.current_password, {
      message: t('settings.security.validation.newPasswordSame'),
      path: ['new_password'],
    })
    .refine((data) => data.new_password === data.confirm_password, {
      message: t('settings.security.validation.passwordMismatch'),
      path: ['confirm_password'],
    })
}

type ChangePasswordValues = z.infer<
  ReturnType<typeof createChangePasswordSchema>
>

interface ChangePasswordFormProps {
  passwordMinLength?: number
  passwordPolicy?: PasswordPolicyValues
}

export function ChangePasswordForm({
  passwordMinLength = 8,
  passwordPolicy,
}: ChangePasswordFormProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const resetAuth = useAuthStore((state) => state.auth.reset)

  const effectivePolicy = useMemo(
    () => resolvePasswordPolicy(passwordPolicy, passwordMinLength),
    [passwordMinLength, passwordPolicy]
  )

  const formSchema = useMemo(
    () => createChangePasswordSchema(t, effectivePolicy),
    [t, effectivePolicy]
  )

  const form = useForm<ChangePasswordValues>({
    resolver: zodResolver(formSchema),
    defaultValues: {
      current_password: '',
      new_password: '',
      confirm_password: '',
    },
  })

  const changePasswordMutation = useMutation({
    mutationFn: (values: ChangePasswordValues) =>
      apiRequest<void>('/auth/me/password', {
        method: 'PUT',
        body: JSON.stringify({
          current_password: values.current_password,
          new_password: values.new_password,
        }),
      }),
    onSuccess: () => {
      form.reset()
      toast.success(t('settings.security.changePasswordSuccess'))
      resetAuth()
      void navigate({ to: '/sign-in', replace: true })
    },
  })

  return (
    <Form {...form}>
      <form
        onSubmit={form.handleSubmit((data) =>
          changePasswordMutation.mutate(data)
        )}
        className='space-y-4'
      >
        <FormField
          control={form.control}
          name='current_password'
          render={({ field }) => (
            <FormItem>
              <FormLabel>
                {t('settings.security.currentPasswordLabel')}
              </FormLabel>
              <FormControl>
                <PasswordInput
                  autoComplete='current-password'
                  placeholder={t(
                    'settings.security.currentPasswordPlaceholder'
                  )}
                  {...field}
                />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={form.control}
          name='new_password'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('settings.security.newPasswordLabel')}</FormLabel>
              <FormControl>
                <PasswordInput
                  autoComplete='new-password'
                  placeholder={t('settings.security.newPasswordPlaceholder')}
                  {...field}
                />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={form.control}
          name='confirm_password'
          render={({ field }) => (
            <FormItem>
              <FormLabel>
                {t('settings.security.confirmPasswordLabel')}
              </FormLabel>
              <FormControl>
                <PasswordInput
                  autoComplete='new-password'
                  placeholder={t(
                    'settings.security.confirmPasswordPlaceholder'
                  )}
                  {...field}
                />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />

        <Button type='submit' disabled={changePasswordMutation.isPending}>
          {changePasswordMutation.isPending
            ? t('settings.security.submittingButton')
            : t('settings.security.submitButton')}
        </Button>
      </form>
    </Form>
  )
}
