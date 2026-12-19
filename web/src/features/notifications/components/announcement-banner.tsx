import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import {
  AlertTriangle,
  ChevronLeft,
  ChevronRight,
  Megaphone,
  Pin,
  X,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { isApiError } from '@/lib/api-client'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { notificationKeys, notificationsApi } from '../api'

/**
 * Renders a slim, full-bleed single-line top strip for unread pinned or critical
 * active announcements. Multiple items cycle through a compact pager rather than stacking.
 */
export function AnnouncementBanner() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [index, setIndex] = useState(0)

  const { data: announcements } = useQuery({
    queryKey: notificationKeys.activeAnnouncements,
    queryFn: notificationsApi.listActiveAnnouncements,
    staleTime: 30_000,
  })

  const dismissMutation = useMutation({
    mutationFn: (id: string) => notificationsApi.markAnnouncementRead(id),
    onSuccess: () => {
      void queryClient.invalidateQueries({
        queryKey: notificationKeys.activeAnnouncements,
      })
      void queryClient.invalidateQueries({ queryKey: notificationKeys.unread })
    },
    onError: (err) =>
      toast.error(
        isApiError(err) ? err.message : t('notifications.toast.actionFailed')
      ),
  })

  const banners = (announcements ?? []).filter(
    (ann) => !ann.is_read && (ann.pinned || ann.severity === 'critical')
  )

  if (banners.length === 0) return null

  const safeIndex = index % banners.length
  const current = banners[safeIndex]
  const isCritical = current.severity === 'critical'
  const isWarning = current.severity === 'warning'

  return (
    <div
      role='status'
      className={cn(
        'flex min-h-10 w-full items-center gap-2 border-b px-3 py-1.5 text-xs transition-colors sm:px-4 sm:text-sm',
        'md:peer-data-[variant=inset]:rounded-t-xl',
        isCritical &&
          'border-rose-500/20 bg-rose-500/8 text-rose-800 dark:border-rose-500/25 dark:bg-rose-500/12 dark:text-rose-200',
        !isCritical &&
          isWarning &&
          'border-amber-500/25 bg-amber-500/8 text-amber-900 dark:border-amber-500/25 dark:bg-amber-500/12 dark:text-amber-200',
        !isCritical && !isWarning && 'border-border bg-muted/60 text-foreground'
      )}
    >
      <div className='flex min-w-0 flex-1 items-center gap-2 overflow-hidden'>
        <span
          className={cn(
            'inline-flex shrink-0 items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-medium',
            isCritical &&
              'bg-rose-500/15 text-rose-700 dark:bg-rose-500/20 dark:text-rose-200',
            !isCritical &&
              isWarning &&
              'bg-amber-500/15 text-amber-800 dark:bg-amber-500/20 dark:text-amber-200',
            !isCritical && !isWarning && 'bg-primary/10 text-primary'
          )}
        >
          {isCritical ? (
            <AlertTriangle className='h-3 w-3' />
          ) : current.pinned ? (
            <Pin className='h-3 w-3' />
          ) : (
            <Megaphone className='h-3 w-3' />
          )}
          {t(`notifications.severity.${current.severity}`)}
        </span>

        <span className='shrink-0 font-medium'>{current.title}</span>

        {current.content ? (
          <span className='hidden truncate opacity-75 sm:inline'>
            · {current.content.replace(/\s+/g, ' ').trim()}
          </span>
        ) : null}

        <Link
          to='/notifications'
          className='ms-1 shrink-0 font-medium underline underline-offset-4 opacity-80 transition-opacity hover:opacity-100'
        >
          {t('notifications.openLink')}
        </Link>
      </div>

      <div className='flex shrink-0 items-center gap-0.5'>
        {banners.length > 1 ? (
          <div className='me-1 flex items-center gap-0.5 text-[11px] tabular-nums opacity-75'>
            <Button
              variant='ghost'
              size='icon'
              className='h-6 w-6 rounded-full hover:bg-black/5 dark:hover:bg-white/10'
              aria-label={t('notifications.bannerPrev')}
              onClick={() =>
                setIndex((prev) => (prev - 1 + banners.length) % banners.length)
              }
            >
              <ChevronLeft className='h-3.5 w-3.5' />
            </Button>
            <span>
              {safeIndex + 1}/{banners.length}
            </span>
            <Button
              variant='ghost'
              size='icon'
              className='h-6 w-6 rounded-full hover:bg-black/5 dark:hover:bg-white/10'
              aria-label={t('notifications.bannerNext')}
              onClick={() => setIndex((prev) => (prev + 1) % banners.length)}
            >
              <ChevronRight className='h-3.5 w-3.5' />
            </Button>
          </div>
        ) : null}

        <Button
          variant='ghost'
          size='icon'
          className='h-6 w-6 rounded-full opacity-70 hover:bg-black/5 hover:opacity-100 dark:hover:bg-white/10'
          aria-label={t('notifications.dismissBanner')}
          disabled={dismissMutation.isPending}
          onClick={() => dismissMutation.mutate(current.id)}
        >
          <X className='h-3.5 w-3.5' />
        </Button>
      </div>
    </div>
  )
}
