import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import {
  Bell,
  CheckCheck,
  Megaphone,
  ShieldAlert,
  Sparkles,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { formatRelativeTime } from '@/lib/datetime'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import { ScrollArea } from '@/components/ui/scroll-area'
import { Separator } from '@/components/ui/separator'
import {
  type ActiveAnnouncementItem,
  type NotificationItem,
  isSafeInternalPath,
  notificationKeys,
  notificationsApi,
} from '../api'

function getNotificationIcon(item: NotificationItem) {
  if (item.category === 'security') {
    return (
      <ShieldAlert
        aria-hidden='true'
        className='mt-0.5 h-4 w-4 shrink-0 text-destructive'
      />
    )
  }
  if (item.category === 'task') {
    return (
      <Sparkles
        aria-hidden='true'
        className={cn(
          'mt-0.5 h-4 w-4 shrink-0',
          item.severity === 'warning' ? 'text-amber-500' : 'text-emerald-600'
        )}
      />
    )
  }
  return (
    <Bell
      aria-hidden='true'
      className='mt-0.5 h-4 w-4 shrink-0 text-muted-foreground'
    />
  )
}

export function NotificationBell() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [open, setOpen] = useState(false)

  const { data: unread } = useQuery({
    queryKey: notificationKeys.unread,
    queryFn: notificationsApi.unreadCount,
    staleTime: 30_000,
  })

  const { data: recentNotifications } = useQuery({
    queryKey: notificationKeys.list({ page: 1, limit: 5, read: 'all' }),
    queryFn: () => notificationsApi.list({ page: 1, limit: 5 }),
    enabled: open,
  })

  const { data: activeAnnouncements } = useQuery({
    queryKey: notificationKeys.activeAnnouncements,
    queryFn: notificationsApi.listActiveAnnouncements,
    staleTime: 30_000,
  })

  const unreadAnnouncements = useMemo(
    () => (activeAnnouncements ?? []).filter((a) => !a.is_read).slice(0, 3),
    [activeAnnouncements]
  )

  const invalidateAll = () => {
    void queryClient.invalidateQueries({ queryKey: notificationKeys.all })
    void queryClient.invalidateQueries({
      queryKey: notificationKeys.activeAnnouncements,
    })
  }

  const markReadMutation = useMutation({
    mutationFn: (id: string) => notificationsApi.markRead(id),
    onSuccess: invalidateAll,
  })

  const markAnnouncementReadMutation = useMutation({
    mutationFn: (id: string) => notificationsApi.markAnnouncementRead(id),
    onSuccess: invalidateAll,
  })

  const markAllReadMutation = useMutation({
    mutationFn: notificationsApi.markAllRead,
    onSuccess: () => {
      invalidateAll()
      toast.success(t('notifications.toast.markAllSuccess'))
    },
  })

  const totalUnread = unread?.total ?? 0
  const markAllReadLabel = `${t('notifications.markAllRead')}. ${t(
    'notifications.markAllScope'
  )}`
  const badgeText = totalUnread > 99 ? '99+' : String(totalUnread)
  const items = recentNotifications?.items ?? []

  const handleOpenNotification = (item: NotificationItem) => {
    if (!item.read_at) {
      markReadMutation.mutate(item.id)
    }
    setOpen(false)
    if (isSafeInternalPath(item.action_url)) {
      void navigate({ to: item.action_url })
    }
  }

  const handleOpenAnnouncement = (ann: ActiveAnnouncementItem) => {
    if (!ann.is_read) {
      markAnnouncementReadMutation.mutate(ann.id)
    }
    setOpen(false)
    void navigate({ to: '/notifications' })
  }

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button
          variant='ghost'
          size='icon'
          className='relative h-8 w-8 rounded-full'
          aria-label={
            totalUnread > 0
              ? `${t('notifications.bellLabel')}. ${t('notifications.unreadBadge', { count: totalUnread })}`
              : t('notifications.bellLabel')
          }
        >
          <Bell aria-hidden='true' className='h-4 w-4' />
          {totalUnread > 0 && (
            <span className='text-destructive-foreground absolute -top-0.5 -right-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-destructive px-1 text-[10px] font-semibold tabular-nums'>
              {badgeText}
            </span>
          )}
        </Button>
      </PopoverTrigger>
      <PopoverContent align='end' className='w-80 p-0 sm:w-96'>
        <div className='flex items-center justify-between gap-3 px-4 py-3'>
          <div className='min-w-0 flex-1'>
            <div className='flex flex-wrap items-center gap-2'>
              <span className='text-sm font-semibold'>
                {t('notifications.title')}
              </span>
              {totalUnread > 0 && (
                <Badge variant='secondary' className='text-xs tabular-nums'>
                  {t('notifications.unreadBadge', { count: totalUnread })}
                </Badge>
              )}
            </div>
            {unread && (
              <p className='mt-0.5 text-[11px] text-muted-foreground'>
                {t('notifications.unreadBreakdown', {
                  notifications: unread.notifications,
                  announcements: unread.announcements,
                })}
              </p>
            )}
          </div>
          <Button
            variant='ghost'
            size='sm'
            className='h-8 shrink-0 px-2 text-xs'
            aria-label={markAllReadLabel}
            title={t('notifications.markAllScope')}
            disabled={totalUnread === 0 || markAllReadMutation.isPending}
            onClick={() => markAllReadMutation.mutate()}
          >
            <CheckCheck aria-hidden='true' className='me-1 h-3.5 w-3.5' />
            {t('notifications.markAllRead')}
          </Button>
        </div>
        <Separator />
        <ScrollArea className='max-h-96'>
          {unreadAnnouncements.length === 0 && items.length === 0 ? (
            <div className='flex flex-col items-center justify-center py-10 text-center text-sm text-muted-foreground'>
              <Bell aria-hidden='true' className='mb-2 h-6 w-6 opacity-40' />
              <p>{t('notifications.empty')}</p>
            </div>
          ) : (
            <div className='divide-y'>
              {unreadAnnouncements.map((ann) => (
                <button
                  key={`ann-${ann.id}`}
                  type='button'
                  onClick={() => handleOpenAnnouncement(ann)}
                  className='flex w-full items-start gap-3 bg-muted/30 px-4 py-3 text-start transition-colors hover:bg-muted/60'
                >
                  <Megaphone
                    aria-hidden='true'
                    className={cn(
                      'mt-0.5 h-4 w-4 shrink-0',
                      ann.severity === 'critical'
                        ? 'text-destructive'
                        : ann.severity === 'warning'
                          ? 'text-amber-500'
                          : 'text-primary'
                    )}
                  />
                  <span className='sr-only'>
                    {t('notifications.tabs.announcements')}
                  </span>
                  <div className='min-w-0 flex-1 space-y-1'>
                    <div className='flex items-center gap-1.5'>
                      <p className='truncate text-sm font-medium'>
                        {ann.title}
                      </p>
                      <Badge
                        variant='secondary'
                        className='h-5 px-1.5 py-0 text-xs'
                      >
                        {t('notifications.unread')}
                      </Badge>
                    </div>
                    <p className='line-clamp-2 text-xs whitespace-pre-wrap text-muted-foreground'>
                      {ann.content}
                    </p>
                    <p className='text-[11px] text-muted-foreground'>
                      {formatRelativeTime(ann.created_at)}
                    </p>
                  </div>
                </button>
              ))}
              {items.map((item) => {
                const title = t(item.title_key, {
                  ...(item.params ?? {}),
                  defaultValue: item.title_key,
                })
                const body = t(item.body_key, {
                  ...(item.params ?? {}),
                  defaultValue: '',
                })
                return (
                  <button
                    key={item.id}
                    type='button'
                    onClick={() => handleOpenNotification(item)}
                    className={cn(
                      'flex w-full items-start gap-3 px-4 py-3 text-start transition-colors hover:bg-muted/60',
                      !item.read_at && 'bg-muted/20'
                    )}
                  >
                    {getNotificationIcon(item)}
                    <span className='sr-only'>
                      {t(`notifications.category.${item.category}`)}
                    </span>
                    <div className='min-w-0 flex-1 space-y-1'>
                      <div className='flex items-center gap-1.5'>
                        <p className='truncate text-sm font-medium'>{title}</p>
                        {!item.read_at && (
                          <Badge
                            variant='secondary'
                            className='h-5 px-1.5 py-0 text-xs'
                          >
                            {t('notifications.unread')}
                          </Badge>
                        )}
                      </div>
                      {body && (
                        <p className='line-clamp-2 text-xs text-muted-foreground'>
                          {body}
                        </p>
                      )}
                      <p className='text-[11px] text-muted-foreground'>
                        {formatRelativeTime(item.created_at)}
                      </p>
                    </div>
                  </button>
                )
              })}
            </div>
          )}
        </ScrollArea>
        <Separator />
        <div className='p-2'>
          <Button
            variant='ghost'
            size='sm'
            className='w-full text-xs'
            asChild
            onClick={() => setOpen(false)}
          >
            <Link to='/notifications'>{t('notifications.viewAll')}</Link>
          </Button>
        </div>
      </PopoverContent>
    </Popover>
  )
}
