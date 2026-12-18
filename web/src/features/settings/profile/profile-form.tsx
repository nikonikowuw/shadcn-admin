import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { apiRequest, type ApiUser } from '@/lib/api-client'
import { Button } from '@/components/ui/button'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'

const profileFormSchema = z.object({
  display_name: z.string().trim().min(1).max(80),
})

type ProfileFormValues = z.infer<typeof profileFormSchema>

export function ProfileForm() {
  const { t } = useTranslation()
  const user = useAuthStore((state) => state.auth.user)
  const setUser = useAuthStore((state) => state.auth.setUser)

  const form = useForm<ProfileFormValues>({
    resolver: zodResolver(profileFormSchema),
    values: {
      display_name: user?.display_name ?? '',
    },
  })

  const updateMutation = useMutation({
    mutationFn: (values: ProfileFormValues) =>
      apiRequest<ApiUser>('/auth/me', {
        method: 'PATCH',
        body: JSON.stringify(values),
      }),
    onSuccess: (updated) => {
      setUser(updated)
      toast.success(t('settings.profile.saveSuccess'))
    },
  })

  return (
    <Form {...form}>
      <form
        onSubmit={form.handleSubmit((data) => updateMutation.mutate(data))}
        className='space-y-6'
      >
        <FormItem>
          <FormLabel>{t('settings.profile.emailLabel')}</FormLabel>
          <FormControl>
            <Input value={user?.email ?? ''} disabled readOnly />
          </FormControl>
          <FormDescription>{t('settings.profile.emailDesc')}</FormDescription>
        </FormItem>

        <FormField
          control={form.control}
          name='display_name'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('settings.profile.displayNameLabel')}</FormLabel>
              <FormControl>
                <Input
                  placeholder={t('settings.profile.displayNamePlaceholder')}
                  {...field}
                />
              </FormControl>
              <FormDescription>
                {t('settings.profile.displayNameDesc')}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />

        <Button type='submit' disabled={updateMutation.isPending}>
          {updateMutation.isPending ? t('common.saving') : t('common.save')}
        </Button>
      </form>
    </Form>
  )
}
