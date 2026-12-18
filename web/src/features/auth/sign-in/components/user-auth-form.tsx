import { useMemo, useState } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useNavigate } from '@tanstack/react-router'
import type { TFunction } from 'i18next'
import { Loader2, LogIn } from 'lucide-react'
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
      .max(128, t('auth.validation.passwordMax', { max: 128 })),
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
      handleAuthFormError(err, form.setError, {
        email: 'email',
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
          name='password'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('auth.password')}</FormLabel>
              <FormControl>
                <PasswordInput
                  autoComplete='current-password'
                  placeholder='********'
                  {...field}
                />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
        <Button type='submit' className='mt-2' disabled={isLoading}>
          {isLoading ? <Loader2 className='animate-spin' /> : <LogIn />}
          {t('auth.signInBtn')}
        </Button>
      </form>
    </Form>
  )
}
