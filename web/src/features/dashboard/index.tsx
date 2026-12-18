import { useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import {
  AlertCircle,
  ArrowRight,
  KeyRound,
  Palette,
  RefreshCw,
  ScrollText,
  ShieldAlert,
  ShieldCheck,
  UserCog,
  Users,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/stores/auth-store'
import { isApiError } from '@/lib/api-client'
import { formatDateTime, getBrowserTimeZone } from '@/lib/datetime'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { LanguageSwitch } from '@/components/language-switch'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { usePermission } from '@/components/permission-guard'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { Search } from '@/components/search'
import { ThemeSwitch } from '@/components/theme-switch'
import { apiKeysApi } from '@/features/settings/api-keys/api'
import { type TrendDays, dashboardApi } from './api'
import { OperationTrendChart } from './components/operation-trend-chart'
import { RecentLogins } from './components/recent-logins'

const RANGE_OPTIONS: TrendDays[] = [7, 14, 30]

function calcPercent(part: number, total: number): number {
  if (total <= 0) return 0
  return Math.round((part / total) * 100)
}

function DashboardLoadingSkeleton() {
  return (
    <div className='space-y-4'>
      <div className='grid gap-4 sm:grid-cols-2 lg:grid-cols-4'>
        {Array.from({ length: 4 }).map((_, i) => (
          <Card key={i}>
            <CardHeader className='pb-2'>
              <Skeleton className='h-4 w-24' />
            </CardHeader>
            <CardContent className='space-y-2'>
              <Skeleton className='h-8 w-16' />
              <Skeleton className='h-3 w-36' />
            </CardContent>
          </Card>
        ))}
      </div>
      <div className='grid grid-cols-1 gap-4 lg:grid-cols-7'>
        <Card className='col-span-1 lg:col-span-4'>
          <CardHeader>
            <Skeleton className='h-5 w-36' />
            <Skeleton className='h-3 w-64' />
          </CardHeader>
          <CardContent>
            <Skeleton className='h-[280px] w-full' />
          </CardContent>
        </Card>
        <Card className='col-span-1 lg:col-span-3'>
          <CardHeader>
            <Skeleton className='h-5 w-44' />
            <Skeleton className='h-3 w-48' />
          </CardHeader>
          <CardContent className='space-y-3'>
            <Skeleton className='h-12 w-full' />
            {Array.from({ length: 4 }).map((_, i) => (
              <Skeleton key={i} className='h-10 w-full' />
            ))}
          </CardContent>
        </Card>
      </div>
    </div>
  )
}

function PersonalWorkspaceOverview() {
  const { t } = useTranslation()
  const user = useAuthStore((state) => state.auth.user)
  const { data: myKeys, isLoading } = useQuery({
    queryKey: ['api-keys'],
    queryFn: apiKeysApi.list,
  })

  return (
    <div className='space-y-4'>
      <Card>
        <CardHeader>
          <CardTitle className='text-xl'>
            {t('dashboard.personal.welcome', {
              name: user?.display_name || user?.email || '',
            })}
          </CardTitle>
          <CardDescription>
            {t('dashboard.personal.description')}
          </CardDescription>
        </CardHeader>
      </Card>

      <div className='grid gap-4 sm:grid-cols-2 lg:grid-cols-4'>
        <Card>
          <CardHeader className='flex flex-row items-center justify-between space-y-0 pb-2'>
            <CardTitle className='text-sm font-medium'>
              {t('dashboard.personal.myApiKeys')}
            </CardTitle>
            <KeyRound className='h-4 w-4 text-muted-foreground' />
          </CardHeader>
          <CardContent>
            {isLoading ? (
              <Skeleton className='h-8 w-12' />
            ) : (
              <div className='text-2xl font-bold tabular-nums'>
                {myKeys?.length ?? 0}
              </div>
            )}
            <p className='text-xs text-muted-foreground'>
              {t('dashboard.personal.myApiKeysDesc')}
            </p>
          </CardContent>
        </Card>

        <QuickLinkCard
          to='/settings'
          title={t('dashboard.quickLinks.profile')}
          description={t('dashboard.quickLinks.profileDesc')}
          icon={<UserCog className='h-4 w-4 text-muted-foreground' />}
        />
        <QuickLinkCard
          to='/settings/appearance'
          title={t('dashboard.quickLinks.appearance')}
          description={t('dashboard.quickLinks.appearanceDesc')}
          icon={<Palette className='h-4 w-4 text-muted-foreground' />}
        />
        <QuickLinkCard
          to='/settings/api-keys'
          title={t('dashboard.quickLinks.apiKeys')}
          description={t('dashboard.quickLinks.apiKeysDesc')}
          icon={<KeyRound className='h-4 w-4 text-muted-foreground' />}
        />
      </div>
    </div>
  )
}

function QuickLinkCard({
  to,
  title,
  description,
  icon,
}: {
  to:
    | '/settings'
    | '/settings/appearance'
    | '/settings/api-keys'
    | '/system/users'
    | '/system/audit-logs'
  title: string
  description: string
  icon: React.ReactNode
}) {
  return (
    <Link to={to} className='group block'>
      <Card className='h-full transition-colors group-hover:border-primary/50'>
        <CardHeader className='flex flex-row items-center justify-between space-y-0 pb-2'>
          <CardTitle className='text-sm font-medium'>{title}</CardTitle>
          {icon}
        </CardHeader>
        <CardContent className='flex items-end justify-between gap-2'>
          <p className='text-xs text-muted-foreground'>{description}</p>
          <ArrowRight className='h-4 w-4 shrink-0 text-muted-foreground transition-transform group-hover:translate-x-0.5' />
        </CardContent>
      </Card>
    </Link>
  )
}

export function Dashboard() {
  const { t } = useTranslation()
  const canReadUsers = usePermission('user:read')
  const canReadAuditLogs = usePermission('audit_log:read')
  const canViewOverview = canReadUsers || canReadAuditLogs
  const [days, setDays] = useState<TrendDays>(7)
  const timeZone = useMemo(() => getBrowserTimeZone(), [])

  const { data, isLoading, isFetching, isError, error, refetch } = useQuery({
    queryKey: ['dashboard-overview', days, timeZone],
    queryFn: () => dashboardApi.getOverview({ days, tz: timeZone }),
    enabled: canViewOverview,
  })

  const trendSummary = useMemo(() => {
    const points = data?.operation_trend ?? []
    return points.reduce(
      (acc, point) => ({
        total: acc.total + point.total,
        success: acc.success + point.success,
        failed: acc.failed + point.failed,
      }),
      { total: 0, success: 0, failed: 0 }
    )
  }, [data?.operation_trend])

  const requestId = isApiError(error) ? error.requestId : undefined

  return (
    <>
      <Header fixed>
        <Search />
        <div className='ms-auto flex items-center space-x-4'>
          <LanguageSwitch />
          <ThemeSwitch />
          <ProfileDropdown />
        </div>
      </Header>

      <Main className='flex flex-1 flex-col gap-4 sm:gap-6'>
        <div className='flex flex-wrap items-end justify-between gap-3'>
          <div>
            <h1 className='text-2xl font-bold tracking-tight'>
              {t('dashboard.title')}
            </h1>
            <p className='text-muted-foreground'>
              {t('dashboard.description')}
            </p>
          </div>
          {canViewOverview && (
            <div className='flex flex-wrap items-center gap-2'>
              {canReadAuditLogs && (
                <Tabs
                  value={String(days)}
                  onValueChange={(value) => setDays(Number(value) as TrendDays)}
                >
                  <TabsList>
                    {RANGE_OPTIONS.map((option) => (
                      <TabsTrigger key={option} value={String(option)}>
                        {t(`dashboard.range.${option}`)}
                      </TabsTrigger>
                    ))}
                  </TabsList>
                </Tabs>
              )}
              <Button
                variant='outline'
                size='sm'
                onClick={() => void refetch()}
                disabled={isFetching}
              >
                <RefreshCw
                  className={
                    isFetching
                      ? 'me-1.5 h-3.5 w-3.5 animate-spin'
                      : 'me-1.5 h-3.5 w-3.5'
                  }
                />
                {t('dashboard.refresh')}
              </Button>
            </div>
          )}
        </div>

        {!canViewOverview ? (
          <PersonalWorkspaceOverview />
        ) : isLoading ? (
          <DashboardLoadingSkeleton />
        ) : isError || !data ? (
          <Card>
            <CardContent className='flex flex-col items-center justify-center gap-3 py-12 text-center'>
              <AlertCircle className='h-8 w-8 text-destructive' />
              <div className='space-y-1'>
                <p className='font-medium'>{t('dashboard.error.title')}</p>
                <p className='text-sm text-muted-foreground'>
                  {error instanceof Error
                    ? error.message
                    : t('errors.somethingWentWrong')}
                </p>
                {requestId && (
                  <p className='text-xs text-muted-foreground'>
                    {t('errors.requestId', { id: requestId })}
                  </p>
                )}
              </div>
              <Button
                variant='outline'
                size='sm'
                onClick={() => void refetch()}
              >
                {t('dashboard.error.retry')}
              </Button>
            </CardContent>
          </Card>
        ) : (
          <div className='space-y-4'>
            <div className='grid gap-4 sm:grid-cols-2 lg:grid-cols-4'>
              {data.users && (
                <Card>
                  <CardHeader className='flex flex-row items-center justify-between space-y-0 pb-2'>
                    <CardTitle className='text-sm font-medium'>
                      {t('dashboard.metrics.totalUsers')}
                    </CardTitle>
                    <Users className='h-4 w-4 text-muted-foreground' />
                  </CardHeader>
                  <CardContent>
                    <div className='text-2xl font-bold tabular-nums'>
                      {data.users.total.toLocaleString()}
                    </div>
                    <p className='text-xs text-muted-foreground'>
                      {t('dashboard.metrics.usersDetail', {
                        active: data.users.active,
                        disabled: data.users.disabled,
                      })}
                    </p>
                  </CardContent>
                </Card>
              )}

              {data.today_logins && (
                <>
                  <Card>
                    <CardHeader className='flex flex-row items-center justify-between space-y-0 pb-2'>
                      <CardTitle className='text-sm font-medium'>
                        {t('dashboard.metrics.todayLoginSuccess')}
                      </CardTitle>
                      <ShieldCheck className='h-4 w-4 text-emerald-600 dark:text-emerald-400' />
                    </CardHeader>
                    <CardContent>
                      <div className='text-2xl font-bold tabular-nums'>
                        {data.today_logins.success.toLocaleString()}
                      </div>
                      <p className='text-xs text-muted-foreground'>
                        {data.today_logins.total > 0
                          ? t('dashboard.metrics.todayLoginSuccessRate', {
                              rate: calcPercent(
                                data.today_logins.success,
                                data.today_logins.total
                              ),
                              total: data.today_logins.total,
                            })
                          : t('dashboard.metrics.todayNoLogins')}
                      </p>
                    </CardContent>
                  </Card>

                  <Card>
                    <CardHeader className='flex flex-row items-center justify-between space-y-0 pb-2'>
                      <CardTitle className='text-sm font-medium'>
                        {t('dashboard.metrics.todayLoginFailed')}
                      </CardTitle>
                      <ShieldAlert
                        className={
                          data.today_logins.failed > 0
                            ? 'h-4 w-4 text-destructive'
                            : 'h-4 w-4 text-muted-foreground'
                        }
                      />
                    </CardHeader>
                    <CardContent>
                      <div
                        className={
                          data.today_logins.failed > 0
                            ? 'text-2xl font-bold text-destructive tabular-nums'
                            : 'text-2xl font-bold tabular-nums'
                        }
                      >
                        {data.today_logins.failed.toLocaleString()}
                      </div>
                      <p className='text-xs text-muted-foreground'>
                        {data.today_logins.total > 0
                          ? t('dashboard.metrics.todayLoginFailedRate', {
                              rate: calcPercent(
                                data.today_logins.failed,
                                data.today_logins.total
                              ),
                            })
                          : t('dashboard.metrics.todayNoLogins')}
                      </p>
                    </CardContent>
                  </Card>
                </>
              )}

              {typeof data.active_api_keys === 'number' && (
                <Card>
                  <CardHeader className='flex flex-row items-center justify-between space-y-0 pb-2'>
                    <CardTitle className='text-sm font-medium'>
                      {t('dashboard.metrics.activeApiKeys')}
                    </CardTitle>
                    <KeyRound className='h-4 w-4 text-muted-foreground' />
                  </CardHeader>
                  <CardContent>
                    <div className='text-2xl font-bold tabular-nums'>
                      {data.active_api_keys.toLocaleString()}
                    </div>
                    <p className='text-xs text-muted-foreground'>
                      {t('dashboard.metrics.activeApiKeysDesc')}
                    </p>
                  </CardContent>
                </Card>
              )}
            </div>

            {data.operation_trend && data.today_logins && (
              <div className='grid grid-cols-1 gap-4 lg:grid-cols-7'>
                <Card className='col-span-1 lg:col-span-4'>
                  <CardHeader>
                    <CardTitle>{t('dashboard.trend.title')}</CardTitle>
                    <CardDescription>
                      {t('dashboard.trend.description', {
                        days: data.days,
                        total: trendSummary.total,
                        success: trendSummary.success,
                        failed: trendSummary.failed,
                      })}
                    </CardDescription>
                  </CardHeader>
                  <CardContent className='ps-2'>
                    <OperationTrendChart data={data.operation_trend} />
                  </CardContent>
                </Card>

                <Card className='col-span-1 lg:col-span-3'>
                  <CardHeader className='flex flex-row items-start justify-between gap-2 space-y-0'>
                    <div className='space-y-1'>
                      <CardTitle>{t('dashboard.logins.title')}</CardTitle>
                      <CardDescription>
                        {t('dashboard.logins.description', {
                          success: data.today_logins.success,
                          failed: data.today_logins.failed,
                        })}
                      </CardDescription>
                    </div>
                    <Button variant='ghost' size='sm' asChild>
                      <Link to='/system/audit-logs'>
                        {t('dashboard.logins.viewAll')}
                      </Link>
                    </Button>
                  </CardHeader>
                  <CardContent>
                    <RecentLogins
                      todayLogins={data.today_logins}
                      items={data.recent_logins ?? []}
                    />
                  </CardContent>
                </Card>
              </div>
            )}

            <div className='space-y-2'>
              <h2 className='text-sm font-medium text-muted-foreground'>
                {t('dashboard.quickLinks.title')}
              </h2>
              <div className='grid gap-4 sm:grid-cols-2 lg:grid-cols-3'>
                {canReadUsers && (
                  <QuickLinkCard
                    to='/system/users'
                    title={t('dashboard.quickLinks.users')}
                    description={t('dashboard.quickLinks.usersDesc')}
                    icon={<Users className='h-4 w-4 text-muted-foreground' />}
                  />
                )}
                {canReadAuditLogs && (
                  <QuickLinkCard
                    to='/system/audit-logs'
                    title={t('dashboard.quickLinks.auditLogs')}
                    description={t('dashboard.quickLinks.auditLogsDesc')}
                    icon={
                      <ScrollText className='h-4 w-4 text-muted-foreground' />
                    }
                  />
                )}
                <QuickLinkCard
                  to='/settings/api-keys'
                  title={t('dashboard.quickLinks.apiKeys')}
                  description={t('dashboard.quickLinks.apiKeysDesc')}
                  icon={<KeyRound className='h-4 w-4 text-muted-foreground' />}
                />
              </div>
            </div>

            <p className='text-xs text-muted-foreground'>
              {t('dashboard.updatedAt', {
                time: formatDateTime(data.generated_at),
                tz: data.time_zone,
              })}
            </p>
          </div>
        )}
      </Main>
    </>
  )
}
