import { useRef } from 'react'
import { useMutation } from '@tanstack/react-query'
import { Loader2, Trash2, Upload } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { isApiError } from '@/lib/api-client'
import { getDisplayNameInitials } from '@/lib/utils'
import { Avatar, AvatarFallback } from '@/components/ui/avatar'
import { Button } from '@/components/ui/button'
import { AuthAvatarImage } from '@/components/auth-avatar-image'
import { deleteMyAvatar, uploadMyAvatar } from '@/features/system/files/api'

const ACCEPTED_TYPES = 'image/png,image/jpeg,image/gif,image/webp'

export function AvatarUpload() {
  const { t } = useTranslation()
  const inputRef = useRef<HTMLInputElement>(null)
  const user = useAuthStore((state) => state.auth.user)
  const setUser = useAuthStore((state) => state.auth.setUser)
  const initials = getDisplayNameInitials(
    user?.display_name || user?.email || t('app.name')
  )

  const uploadMutation = useMutation({
    mutationFn: (file: File) => uploadMyAvatar(file),
    onSuccess: (updated) => {
      setUser(updated)
      toast.success(t('settings.profile.avatarUploadSuccess'))
    },
    onError: (err) => {
      toast.error(
        isApiError(err) ? err.message : t('settings.profile.avatarUploadFailed')
      )
    },
    onSettled: () => {
      if (inputRef.current) {
        inputRef.current.value = ''
      }
    },
  })

  const removeMutation = useMutation({
    mutationFn: () => deleteMyAvatar(),
    onSuccess: (updated) => {
      setUser(updated)
      toast.success(t('settings.profile.avatarRemoveSuccess'))
    },
    onError: (err) => {
      toast.error(
        isApiError(err) ? err.message : t('settings.profile.avatarRemoveFailed')
      )
    },
  })

  const busy = uploadMutation.isPending || removeMutation.isPending

  return (
    <div className='flex flex-col gap-4 sm:flex-row sm:items-center'>
      <Avatar className='h-16 w-16 border'>
        <AuthAvatarImage
          src={user?.avatar_url}
          alt={user?.display_name || user?.email || ''}
        />
        <AvatarFallback className='text-lg'>{initials}</AvatarFallback>
      </Avatar>

      <div className='space-y-2'>
        <div>
          <p className='text-sm font-medium'>
            {t('settings.profile.avatarLabel')}
          </p>
          <p className='text-xs text-muted-foreground'>
            {t('settings.profile.avatarDesc')}
          </p>
        </div>

        <div className='flex flex-wrap gap-2'>
          <input
            ref={inputRef}
            type='file'
            accept={ACCEPTED_TYPES}
            className='hidden'
            onChange={(e) => {
              const file = e.target.files?.[0]
              if (file) {
                uploadMutation.mutate(file)
              }
            }}
          />
          <Button
            type='button'
            size='sm'
            variant='outline'
            disabled={busy}
            onClick={() => inputRef.current?.click()}
          >
            {uploadMutation.isPending ? (
              <Loader2 className='me-1.5 h-3.5 w-3.5 animate-spin' />
            ) : (
              <Upload className='me-1.5 h-3.5 w-3.5' />
            )}
            {t('settings.profile.avatarUpload')}
          </Button>
          {user?.avatar_url ? (
            <Button
              type='button'
              size='sm'
              variant='ghost'
              disabled={busy}
              onClick={() => removeMutation.mutate()}
            >
              {removeMutation.isPending ? (
                <Loader2 className='me-1.5 h-3.5 w-3.5 animate-spin' />
              ) : (
                <Trash2 className='me-1.5 h-3.5 w-3.5' />
              )}
              {t('settings.profile.avatarRemove')}
            </Button>
          ) : null}
        </div>
      </div>
    </div>
  )
}
