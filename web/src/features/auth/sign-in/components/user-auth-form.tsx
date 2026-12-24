import { useMemo, useState } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useNavigate } from '@tanstack/react-router'
import type { TFunction } from 'i18next'
import { AlertCircle, Loader2, Lock, LogIn, Mail } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { cn } from '@/lib/utils'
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
import { handleAuthFormError, sanitizeRedirectPath } from '../../api'

function createSignInSchema(t: TFunction) {
  return z.object({
    email: z.email({
      error: (iss) =>
        iss.input === ''
          ? t('auth.validation.emailRequired')
          : t('auth.validation.emailInvalid'),
    }),
    password: z
      .string()
      .min(1, t('auth.validation.passwordRequired'))
      .refine((value) => Array.from(value).length <= 128, {
        message: t('auth.validation.passwordMax', { max: 128 }),
      }),
  })
}

type SignInFormValues = z.infer<ReturnType<typeof createSignInSchema>>

interface UserAuthFormProps extends React.HTMLAttributes<HTMLFormElement> {
  redirectTo?: string
}

export function UserAuthForm({
  className,
  redirectTo,
  ...props
}: UserAuthFormProps) {
  const { t } = useTranslation()
  const [isLoading, setIsLoading] = useState(false)
  const [formError, setFormError] = useState<string | null>(null)
  const navigate = useNavigate()
  const { auth } = useAuthStore()

  const formSchema = useMemo(() => createSignInSchema(t), [t])

  const form = useForm<SignInFormValues>({
    resolver: zodResolver(formSchema),
    defaultValues: {
      email: '',
      password: '',
    },
  })

  async function onSubmit(data: SignInFormValues) {
    setFormError(null)
    setIsLoading(true)
    try {
      const user = await auth.login({
        email: data.email.trim(),
        password: data.password,
      })
      toast.success(
        t('auth.welcomeBack', { name: user.display_name || user.email })
      )
      const targetPath = sanitizeRedirectPath(redirectTo)
      void navigate({ to: targetPath, replace: true })
    } catch (err) {
      const errMsg = handleAuthFormError(err, form.setError, {
        email: 'email',
        password: 'password',
      })
      if (errMsg) {
        setFormError(errMsg)
      }
    } finally {
      setIsLoading(false)
    }
  }

  return (
    <Form {...form}>
      <form
        noValidate
        onSubmit={form.handleSubmit(onSubmit)}
        className={cn('grid gap-4', className)}
        {...props}
      >
        {formError && (
          <div
            role='alert'
            className='flex items-start gap-2 rounded-md border border-destructive/30 bg-destructive/10 px-3 py-2.5 text-sm text-destructive'
          >
            <AlertCircle
              aria-hidden='true'
              className='mt-0.5 size-4 shrink-0'
            />
            <span>{formError}</span>
          </div>
        )}
        <FormField
          control={form.control}
          name='email'
          render={({ field, fieldState }) => (
            <FormItem className='gap-1.5'>
              <FormLabel>{t('auth.email')}</FormLabel>
              {/* Keep FormControl as the direct parent of Input so Radix Slot attaches id and aria-invalid to the input itself. */}
              <div className='group relative'>
                <Mail
                  aria-hidden='true'
                  className='pointer-events-none absolute inset-s-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground transition-colors group-focus-within:text-foreground'
                />
                <FormControl>
                  <Input
                    type='email'
                    autoComplete='email'
                    autoCapitalize='none'
                    spellCheck={false}
                    placeholder={t('auth.emailPlaceholder')}
                    className='h-11 ps-9 sm:h-10'
                    {...field}
                  />
                </FormControl>
              </div>
              {fieldState.error?.message && (
                <div
                  role='alert'
                  className='flex items-start gap-1.5 text-xs font-medium text-destructive'
                >
                  <AlertCircle
                    aria-hidden='true'
                    className='mt-0.5 size-3.5 shrink-0'
                  />
                  <FormMessage className='text-xs font-medium' />
                </div>
              )}
            </FormItem>
          )}
        />
        <FormField
          control={form.control}
          name='password'
          render={({ field, fieldState }) => (
            <FormItem className='gap-1.5'>
              <FormLabel>{t('auth.password')}</FormLabel>
              <FormControl>
                <PasswordInput
                  autoComplete='current-password'
                  placeholder='••••••••'
                  inputClassName='h-11 sm:h-10'
                  startIcon={<Lock />}
                  {...field}
                />
              </FormControl>
              {fieldState.error?.message && (
                <div
                  role='alert'
                  className='flex items-start gap-1.5 text-xs font-medium text-destructive'
                >
                  <AlertCircle
                    aria-hidden='true'
                    className='mt-0.5 size-3.5 shrink-0'
                  />
                  <FormMessage className='text-xs font-medium' />
                </div>
              )}
            </FormItem>
          )}
        />
        <Button
          type='submit'
          aria-busy={isLoading}
          className='mt-1 h-11 w-full touch-manipulation font-medium shadow-sm motion-safe:active:scale-[0.99] sm:h-10'
          disabled={isLoading}
        >
          {isLoading ? (
            <Loader2 aria-hidden='true' className='animate-spin' />
          ) : (
            <LogIn aria-hidden='true' />
          )}
          {t('auth.signInBtn')}
        </Button>
      </form>
    </Form>
  )
}
