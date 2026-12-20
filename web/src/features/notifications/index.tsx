import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import {
  Bell,
  Check,
  CheckCheck,
  ChevronDown,
  ExternalLink,
  Megaphone,
  Pin,
  ShieldAlert,
  Sparkles,
  Trash2,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { formatDateTime } from '@/lib/datetime'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Header } from '@/components/layout/header'
import { HeaderActions } from '@/components/layout/header-actions'
import { Main } from '@/components/layout/main'
import { Search } from '@/components/search'
import {
  type ActiveAnnouncementItem,
  type NotificationItem,
  isSafeInternalPath,
  notificationKeys,
  notificationsApi,
} from './api'

type InboxTab = 'all' | 'unread' | 'notifications' | 'announcements'

const PAGE_SIZE = 20

function NotificationIcon({ item }: { item: NotificationItem }) {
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

export function NotificationsPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [tab, setTab] = useState<InboxTab>('all')
  const [page, setPage] = useState(1)

  const readFilter = tab === 'unread' ? 'unread' : 'all'
  const showAnnouncements =
    tab === 'all' || tab === 'unread' || tab === 'announcements'
  const showNotifications =
    tab === 'all' || tab === 'unread' || tab === 'notifications'

  const { data: unread } = useQuery({
    queryKey: notificationKeys.unread,
    queryFn: notificationsApi.unreadCount,
  })

  const { data: listData, isLoading: loadingList } = useQuery({
    queryKey: notificationKeys.list({
      page,
      limit: PAGE_SIZE,
      read: readFilter,
    }),
    queryFn: () =>
      notificationsApi.list({
        page,
        limit: PAGE_SIZE,
        read: readFilter,
      }),
    enabled: showNotifications,
  })

  const { data: activeAnnouncements, isLoading: loadingAnnouncements } =
    useQuery({
      queryKey: notificationKeys.activeAnnouncements,
      queryFn: notificationsApi.listActiveAnnouncements,
      enabled: showAnnouncements,
    })

  const visibleAnnouncements = useMemo(() => {
    const all = activeAnnouncements ?? []
    return tab === 'unread' ? all.filter((a) => !a.is_read) : all
  }, [activeAnnouncements, tab])

  const urgentAnnouncements = visibleAnnouncements.filter(
    (announcement) =>
      announcement.pinned || announcement.severity === 'critical'
  )
  const otherAnnouncements = visibleAnnouncements.filter(
    (announcement) =>
      !announcement.pinned && announcement.severity !== 'critical'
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

  const deleteMutation = useMutation({
    mutationFn: (id: string) => notificationsApi.remove(id),
    onSuccess: invalidateAll,
  })

  const items = listData?.items ?? []
  const total = listData?.pagination.total ?? 0
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))
  const totalUnread = unread?.total ?? 0
  const markAllReadLabel = `${t('notifications.markAllRead')}. ${t(
    'notifications.markAllScope'
  )}`

  const renderAnnouncement = (ann: ActiveAnnouncementItem) => (
    <article
      key={ann.id}
      className={cn(
        'flex flex-col gap-3 px-6 py-4 sm:flex-row sm:items-start sm:justify-between',
        !ann.is_read && 'bg-muted/25'
      )}
    >
      <div className='min-w-0 flex-1 space-y-1.5'>
        <div className='flex flex-wrap items-center gap-2'>
          <span className='font-medium'>{ann.title}</span>
          {ann.pinned && (
            <Badge variant='outline' className='gap-1 text-xs'>
              <Pin aria-hidden='true' className='h-3 w-3' />
              {t('notifications.pinned')}
            </Badge>
          )}
          <Badge
            variant={
              ann.severity === 'critical'
                ? 'destructive'
                : ann.severity === 'warning'
                  ? 'secondary'
                  : 'outline'
            }
            className='text-xs'
          >
            {t(`notifications.severity.${ann.severity}`)}
          </Badge>
          {!ann.is_read && (
            <Badge variant='secondary' className='text-xs'>
              {t('notifications.unread')}
            </Badge>
          )}
        </div>
        <p className='text-sm whitespace-pre-wrap text-muted-foreground'>
          {ann.content}
        </p>
        <p className='text-xs text-muted-foreground'>
          {formatDateTime(ann.created_at)}
        </p>
      </div>
      {!ann.is_read && (
        <Button
          variant='ghost'
          size='sm'
          disabled={markAnnouncementReadMutation.isPending}
          onClick={() => markAnnouncementReadMutation.mutate(ann.id)}
        >
          <Check aria-hidden='true' className='me-1 h-3.5 w-3.5' />
          {t('notifications.markRead')}
        </Button>
      )}
    </article>
  )

  const handleTabChange = (next: string) => {
    setTab(next as InboxTab)
    setPage(1)
  }

  return (
    <>
      <Header fixed>
        <Search />
        <HeaderActions />
      </Header>

      <Main className='flex flex-1 flex-col gap-4 sm:gap-6'>
        <div className='flex flex-wrap items-end justify-between gap-2'>
          <div>
            <h2 className='text-2xl font-bold tracking-tight'>
              {t('notifications.title')}
            </h2>
            <p className='text-muted-foreground'>
              {t('notifications.description')}
            </p>
            {unread && (
              <p role='status' className='text-sm text-muted-foreground'>
                {t('notifications.unreadBreakdown', {
                  notifications: unread.notifications,
                  announcements: unread.announcements,
                })}
              </p>
            )}
          </div>
          <div className='flex flex-col items-end gap-1'>
            <Button
              variant='outline'
              size='sm'
              aria-label={markAllReadLabel}
              title={t('notifications.markAllScope')}
              disabled={totalUnread === 0 || markAllReadMutation.isPending}
              onClick={() => markAllReadMutation.mutate()}
            >
              <CheckCheck aria-hidden='true' className='me-1.5 h-4 w-4' />
              {t('notifications.markAllRead')}
            </Button>
            <span className='max-w-56 text-end text-xs text-muted-foreground'>
              {t('notifications.markAllScope')}
            </span>
          </div>
        </div>

        <Tabs value={tab} onValueChange={handleTabChange}>
          <TabsList className='h-auto max-w-full flex-wrap'>
            <TabsTrigger value='all'>{t('notifications.tabs.all')}</TabsTrigger>
            <TabsTrigger value='unread'>
              {t('notifications.tabs.unread')}
              {totalUnread > 0 ? ` (${totalUnread})` : ''}
            </TabsTrigger>
            <TabsTrigger value='notifications'>
              {t('notifications.tabs.notifications')}
            </TabsTrigger>
            <TabsTrigger value='announcements'>
              {t('notifications.tabs.announcements')}
            </TabsTrigger>
          </TabsList>
        </Tabs>

        {showAnnouncements &&
          (loadingAnnouncements ? (
            <Skeleton className='h-24 w-full' />
          ) : visibleAnnouncements.length > 0 ? (
            <Card>
              <CardHeader className='pb-3'>
                <CardTitle className='flex items-center gap-2 text-base'>
                  <Megaphone aria-hidden='true' className='h-4 w-4' />
                  {t('notifications.tabs.announcements')}
                </CardTitle>
              </CardHeader>
              <CardContent className='divide-y p-0'>
                {urgentAnnouncements.map(renderAnnouncement)}
                {otherAnnouncements.length > 0 &&
                  (tab === 'announcements' ? (
                    otherAnnouncements.map(renderAnnouncement)
                  ) : (
                    <Collapsible>
                      <CollapsibleTrigger className='group flex min-h-11 w-full items-center justify-between px-6 py-3 text-start text-sm font-medium transition-colors hover:bg-muted/50 focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none focus-visible:ring-inset'>
                        {t('notifications.otherAnnouncements', {
                          total: otherAnnouncements.length,
                        })}
                        <ChevronDown
                          aria-hidden='true'
                          className='h-4 w-4 shrink-0 text-muted-foreground transition-transform group-data-[state=open]:rotate-180'
                        />
                      </CollapsibleTrigger>
                      <CollapsibleContent className='divide-y border-t'>
                        {otherAnnouncements.map(renderAnnouncement)}
                      </CollapsibleContent>
                    </Collapsible>
                  ))}
              </CardContent>
            </Card>
          ) : tab === 'announcements' ? (
            <Card>
              <CardContent className='py-12 text-center text-sm text-muted-foreground'>
                {t('notifications.emptyAnnouncements')}
              </CardContent>
            </Card>
          ) : null)}

        {showNotifications && (
          <Card>
            <CardHeader className='pb-3'>
              <CardTitle className='text-base'>
                {t('notifications.tabs.notifications')}
              </CardTitle>
              <CardDescription>
                {t('notifications.pagination', { page, totalPages, total })}
              </CardDescription>
            </CardHeader>
            <CardContent className='divide-y p-0'>
              {loadingList ? (
                <div className='space-y-3 p-6'>
                  {Array.from({ length: 4 }).map((_, i) => (
                    <Skeleton key={i} className='h-14 w-full' />
                  ))}
                </div>
              ) : items.length === 0 ? (
                <div className='py-12 text-center text-sm text-muted-foreground'>
                  {t('notifications.emptyNotifications')}
                </div>
              ) : (
                items.map((item) => {
                  const title = t(item.title_key, {
                    ...(item.params ?? {}),
                    defaultValue: item.title_key,
                  })
                  const body = t(item.body_key, {
                    ...(item.params ?? {}),
                    defaultValue: '',
                  })
                  const hasLink = isSafeInternalPath(item.action_url)
                  return (
                    <div
                      key={item.id}
                      className={cn(
                        'flex flex-col gap-3 px-6 py-4 sm:flex-row sm:items-start sm:justify-between',
                        !item.read_at && 'bg-muted/20'
                      )}
                    >
                      <div className='flex min-w-0 flex-1 items-start gap-3'>
                        <NotificationIcon item={item} />
                        <div className='min-w-0 flex-1 space-y-1'>
                          <div className='flex flex-wrap items-center gap-2'>
                            <span className='font-medium'>{title}</span>
                            <Badge variant='outline' className='text-xs'>
                              {t(`notifications.category.${item.category}`)}
                            </Badge>
                            {!item.read_at && (
                              <Badge variant='secondary' className='text-xs'>
                                {t('notifications.unread')}
                              </Badge>
                            )}
                          </div>
                          {body && (
                            <p className='text-sm text-muted-foreground'>
                              {body}
                            </p>
                          )}
                          <p className='text-xs text-muted-foreground'>
                            {formatDateTime(item.created_at)}
                          </p>
                        </div>
                      </div>
                      <div className='flex shrink-0 items-center gap-1'>
                        {hasLink && (
                          <Button
                            variant='ghost'
                            size='sm'
                            onClick={() => {
                              if (!item.read_at) {
                                markReadMutation.mutate(item.id)
                              }
                              void navigate({ to: item.action_url })
                            }}
                          >
                            <ExternalLink
                              aria-hidden='true'
                              className='me-1 h-3.5 w-3.5'
                            />
                            {t('notifications.openLink')}
                          </Button>
                        )}
                        {!item.read_at && (
                          <Button
                            variant='ghost'
                            size='sm'
                            disabled={markReadMutation.isPending}
                            onClick={() => markReadMutation.mutate(item.id)}
                          >
                            <Check
                              aria-hidden='true'
                              className='me-1 h-3.5 w-3.5'
                            />
                            {t('notifications.markRead')}
                          </Button>
                        )}
                        <Button
                          variant='ghost'
                          size='icon'
                          className='h-8 w-8 text-muted-foreground hover:text-destructive'
                          aria-label={t('notifications.delete')}
                          disabled={deleteMutation.isPending}
                          onClick={() => deleteMutation.mutate(item.id)}
                        >
                          <Trash2 aria-hidden='true' className='h-4 w-4' />
                        </Button>
                      </div>
                    </div>
                  )
                })
              )}
            </CardContent>
            {totalPages > 1 && (
              <div className='flex items-center justify-end gap-2 border-t px-6 py-3'>
                <Button
                  variant='outline'
                  size='sm'
                  disabled={page <= 1}
                  onClick={() => setPage((p) => Math.max(1, p - 1))}
                >
                  {t('common.previous')}
                </Button>
                <Button
                  variant='outline'
                  size='sm'
                  disabled={page >= totalPages}
                  onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
                >
                  {t('common.next')}
                </Button>
              </div>
            )}
          </Card>
        )}
      </Main>
    </>
  )
}
