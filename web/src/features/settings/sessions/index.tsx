import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import {
  Globe,
  Info,
  Laptop,
  LogOut,
  ShieldCheck,
  Smartphone,
  Tablet,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { formatDateTime } from '@/lib/datetime'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { ContentSection } from '../components/content-section'
import { type ActiveSessionItem, sessionsApi } from './api'
import { type DeviceKind, parseUserAgent } from './ua-parser'

function DeviceIcon({
  kind,
  className,
}: {
  kind: DeviceKind
  className?: string
}) {
  switch (kind) {
    case 'mobile':
      return <Smartphone className={cn('h-5 w-5', className)} />
    case 'tablet':
      return <Tablet className={cn('h-5 w-5', className)} />
    case 'desktop':
      return <Laptop className={cn('h-5 w-5', className)} />
    default:
      return <Globe className={cn('h-5 w-5', className)} />
  }
}

function SessionListSkeleton() {
  return (
    <div className='space-y-3'>
      {[0, 1].map((idx) => (
        <div
          key={idx}
          className='flex items-center justify-between gap-4 rounded-xl border bg-card p-4'
        >
          <div className='flex items-center gap-3.5'>
            <Skeleton className='h-10 w-10 rounded-lg' />
            <div className='space-y-2'>
              <Skeleton className='h-4 w-36' />
              <Skeleton className='h-3 w-56' />
            </div>
          </div>
          <Skeleton className='h-8 w-20 rounded-md' />
        </div>
      ))}
    </div>
  )
}

function SessionCard({
  session,
  isBusy,
  onRevoke,
}: {
  session: ActiveSessionItem
  isBusy: boolean
  onRevoke: (session: ActiveSessionItem) => void
}) {
  const { t } = useTranslation()
  const parsed = parseUserAgent(session.user_agent)
  const deviceLabel = parsed.label || t('settings.sessions.unknownDevice')
  const ipLabel = session.ip_address || t('settings.sessions.unknownIp')

  return (
    <div
      className={cn(
        'flex flex-col gap-3 rounded-xl border p-4 transition-colors sm:flex-row sm:items-center sm:justify-between',
        session.is_current
          ? 'border-emerald-500/30 bg-emerald-500/[0.03]'
          : 'bg-card hover:bg-muted/30'
      )}
    >
      <div className='flex min-w-0 items-start gap-3.5'>
        <div
          className={cn(
            'flex h-10 w-10 shrink-0 items-center justify-center rounded-lg border',
            session.is_current
              ? 'border-emerald-500/25 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400'
              : 'bg-muted/50 text-muted-foreground'
          )}
        >
          <DeviceIcon kind={parsed.deviceKind} />
        </div>

        <div className='min-w-0 space-y-1.5'>
          <div className='flex flex-wrap items-center gap-2'>
            <span className='text-sm font-semibold'>{deviceLabel}</span>
            {session.is_current && (
              <span className='inline-flex items-center gap-1.5 rounded-full border border-emerald-500/30 bg-emerald-500/10 px-2 py-0.5 text-[11px] font-medium text-emerald-700 dark:text-emerald-300'>
                <span className='h-1.5 w-1.5 rounded-full bg-emerald-500' />
                {t('settings.sessions.currentDevice')}
              </span>
            )}
            {session.user_agent && (
              <Tooltip>
                <TooltipTrigger asChild>
                  <button
                    type='button'
                    className='inline-flex h-5 w-5 items-center justify-center rounded text-muted-foreground transition-colors hover:bg-muted hover:text-foreground'
                    aria-label={t('settings.sessions.viewUserAgent')}
                  >
                    <Info className='h-3.5 w-3.5' />
                  </button>
                </TooltipTrigger>
                <TooltipContent side='top' className='max-w-sm break-all'>
                  {session.user_agent}
                </TooltipContent>
              </Tooltip>
            )}
          </div>

          <div className='flex flex-wrap items-center gap-x-2.5 gap-y-1 text-xs text-muted-foreground'>
            <span className='rounded bg-muted px-1.5 py-0.5 font-mono text-[11px] text-foreground/80'>
              {ipLabel}
            </span>
            <span aria-hidden='true'>·</span>
            <span className='tabular-nums'>
              {t('settings.sessions.lastActiveAt')}:{' '}
              {formatDateTime(session.created_at)}
            </span>
            <span aria-hidden='true'>·</span>
            <span className='tabular-nums'>
              {t('settings.sessions.expiresAt')}:{' '}
              {formatDateTime(session.expires_at)}
            </span>
          </div>
        </div>
      </div>

      <Button
        size='sm'
        variant='outline'
        className='shrink-0 self-end hover:border-destructive/50 hover:bg-destructive/10 hover:text-destructive sm:self-center'
        disabled={isBusy}
        onClick={() => onRevoke(session)}
      >
        <LogOut className='mr-1.5 h-3.5 w-3.5' />
        {t('settings.sessions.revoke')}
      </Button>
    </div>
  )
}

export function SettingsSessions() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const resetAuth = useAuthStore((state) => state.auth.reset)
  const sessionTTLDisplay = useAuthStore(
    (state) => state.auth.user?.session_ttl_display
  )

  const [revokeTarget, setRevokeTarget] = useState<ActiveSessionItem | null>(
    null
  )
  const [confirmMode, setConfirmMode] = useState<'others' | 'all' | null>(null)

  const { data: sessions = [], isLoading } = useQuery({
    queryKey: ['auth-sessions'],
    queryFn: sessionsApi.list,
  })

  const signOutLocally = (message: string) => {
    resetAuth()
    toast.success(message)
    void navigate({ to: '/sign-in', replace: true })
  }

  const revokeOneMutation = useMutation({
    mutationFn: (session: ActiveSessionItem) => sessionsApi.revoke(session.id),
    onSuccess: (_data, session) => {
      setRevokeTarget(null)
      if (session.is_current) {
        signOutLocally(t('settings.sessions.revoked'))
        return
      }
      void queryClient.invalidateQueries({ queryKey: ['auth-sessions'] })
      toast.success(t('settings.sessions.revoked'))
    },
  })

  const revokeOthersMutation = useMutation({
    mutationFn: sessionsApi.revokeOthers,
    onSuccess: () => {
      setConfirmMode(null)
      void queryClient.invalidateQueries({ queryKey: ['auth-sessions'] })
      toast.success(t('settings.sessions.othersRevoked'))
    },
  })

  const revokeAllMutation = useMutation({
    mutationFn: sessionsApi.revokeAll,
    onSuccess: () => {
      setConfirmMode(null)
      signOutLocally(t('settings.sessions.allRevoked'))
    },
  })

  const currentSession = sessions.find((s) => s.is_current) ?? null
  const otherSessions = sessions.filter((s) => !s.is_current)
  const isBusy =
    revokeOneMutation.isPending ||
    revokeOthersMutation.isPending ||
    revokeAllMutation.isPending

  const targetDeviceLabel = revokeTarget
    ? parseUserAgent(revokeTarget.user_agent).label ||
      t('settings.sessions.unknownDevice')
    : ''

  return (
    <ContentSection
      title={t('settings.sessions.title')}
      desc={t('settings.sessions.description')}
      fullWidth
    >
      <div className='max-w-3xl space-y-6'>
        {isLoading ? (
          <SessionListSkeleton />
        ) : sessions.length === 0 ? (
          <div className='flex flex-col items-center justify-center gap-2 rounded-xl border border-dashed bg-muted/20 p-8 text-center'>
            <Globe className='h-7 w-7 text-muted-foreground/70' />
            <p className='text-sm text-muted-foreground'>
              {t('settings.sessions.empty')}
            </p>
          </div>
        ) : (
          <>
            {currentSession && (
              <section className='space-y-3'>
                <div className='flex items-center justify-between'>
                  <h4 className='text-xs font-semibold tracking-wider text-muted-foreground uppercase'>
                    {t('settings.sessions.currentSectionTitle')}
                  </h4>
                  <div className='flex items-center gap-2 text-xs text-muted-foreground'>
                    {sessionTTLDisplay && (
                      <span>
                        {t('settings.sessions.ttlLabel', {
                          ttl: sessionTTLDisplay,
                        })}
                      </span>
                    )}
                    {sessionTTLDisplay && <span aria-hidden='true'>·</span>}
                    <span>
                      {t('settings.sessions.activeCount', {
                        count: sessions.length,
                      })}
                    </span>
                  </div>
                </div>
                <SessionCard
                  session={currentSession}
                  isBusy={isBusy}
                  onRevoke={setRevokeTarget}
                />
              </section>
            )}

            <section className='space-y-3'>
              <div className='flex flex-wrap items-center justify-between gap-2'>
                <h4 className='text-xs font-semibold tracking-wider text-muted-foreground uppercase'>
                  {t('settings.sessions.otherSectionTitle')} (
                  {otherSessions.length})
                </h4>
                {otherSessions.length > 0 && (
                  <Button
                    size='sm'
                    variant='outline'
                    disabled={isBusy}
                    onClick={() => setConfirmMode('others')}
                  >
                    {t('settings.sessions.revokeOthers')}
                  </Button>
                )}
              </div>

              {otherSessions.length === 0 ? (
                <div className='flex items-center gap-3 rounded-xl border border-dashed bg-muted/20 p-4'>
                  <div className='flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-emerald-500/10 text-emerald-600 dark:text-emerald-400'>
                    <ShieldCheck className='h-5 w-5' />
                  </div>
                  <div className='space-y-0.5'>
                    <div className='text-sm font-medium'>
                      {t('settings.sessions.noOtherSessionsTitle')}
                    </div>
                    <p className='text-xs text-muted-foreground'>
                      {t('settings.sessions.noOtherSessionsDesc')}
                    </p>
                  </div>
                </div>
              ) : (
                <div className='space-y-3'>
                  {otherSessions.map((session) => (
                    <SessionCard
                      key={session.id}
                      session={session}
                      isBusy={isBusy}
                      onRevoke={setRevokeTarget}
                    />
                  ))}
                </div>
              )}
            </section>

            <section className='flex flex-col gap-3 rounded-xl border border-destructive/25 bg-destructive/[0.03] p-4 sm:flex-row sm:items-center sm:justify-between'>
              <div className='space-y-0.5'>
                <div className='text-sm font-semibold text-destructive'>
                  {t('settings.sessions.signOutAllTitle')}
                </div>
                <p className='text-xs text-muted-foreground'>
                  {t('settings.sessions.signOutAllDesc')}
                </p>
              </div>
              <Button
                size='sm'
                variant='destructive'
                className='shrink-0 self-end sm:self-center'
                disabled={isBusy}
                onClick={() => setConfirmMode('all')}
              >
                <LogOut className='mr-1.5 h-4 w-4' />
                {t('settings.sessions.revokeAll')}
              </Button>
            </section>
          </>
        )}

        <ConfirmDialog
          open={revokeTarget !== null}
          onOpenChange={(nextOpen) => {
            if (!nextOpen) setRevokeTarget(null)
          }}
          title={t('settings.sessions.revokeTitle')}
          desc={
            revokeTarget?.is_current
              ? t('settings.sessions.revokeCurrentConfirm')
              : t('settings.sessions.revokeConfirm', {
                  device: targetDeviceLabel,
                  ip:
                    revokeTarget?.ip_address ||
                    t('settings.sessions.unknownIp'),
                })
          }
          cancelBtnText={t('settings.sessions.cancel')}
          confirmText={t('settings.sessions.confirmBtn')}
          destructive
          isLoading={revokeOneMutation.isPending}
          handleConfirm={() => {
            if (revokeTarget) {
              revokeOneMutation.mutate(revokeTarget)
            }
          }}
        />

        <ConfirmDialog
          open={confirmMode !== null}
          onOpenChange={(nextOpen) => {
            if (!nextOpen) setConfirmMode(null)
          }}
          title={
            confirmMode === 'others'
              ? t('settings.sessions.revokeOthersTitle')
              : t('settings.sessions.revokeAllTitle')
          }
          desc={
            confirmMode === 'others'
              ? t('settings.sessions.revokeOthersConfirm')
              : t('settings.sessions.revokeAllConfirm')
          }
          cancelBtnText={t('settings.sessions.cancel')}
          confirmText={t('settings.sessions.confirmBtn')}
          destructive={confirmMode === 'all'}
          isLoading={
            confirmMode === 'others'
              ? revokeOthersMutation.isPending
              : revokeAllMutation.isPending
          }
          handleConfirm={() => {
            if (confirmMode === 'others') {
              revokeOthersMutation.mutate()
            } else if (confirmMode === 'all') {
              revokeAllMutation.mutate()
            }
          }}
        />
      </div>
    </ContentSection>
  )
}
