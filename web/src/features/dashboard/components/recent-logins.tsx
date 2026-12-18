import { useTranslation } from 'react-i18next'
import { formatDateTime } from '@/lib/datetime'
import { Badge } from '@/components/ui/badge'
import { type LoginStats, type RecentLoginItem } from '../api'

export function RecentLogins({
  todayLogins,
  items,
}: {
  todayLogins: LoginStats
  items: RecentLoginItem[]
}) {
  const { t } = useTranslation()
  const totalToday = todayLogins.total
  const successPct =
    totalToday > 0 ? Math.round((todayLogins.success / totalToday) * 100) : 0
  const failedPct = totalToday > 0 ? 100 - successPct : 0

  return (
    <div className='space-y-4'>
      <div className='space-y-2 rounded-md border bg-muted/30 p-3'>
        <div className='flex items-center justify-between text-xs'>
          <span className='flex items-center gap-1.5 font-medium'>
            <span className='h-2 w-2 rounded-full bg-emerald-500' />
            {t('dashboard.logins.successLabel')} {todayLogins.success}
            {totalToday > 0 ? ` (${successPct}%)` : ''}
          </span>
          <span className='flex items-center gap-1.5 font-medium'>
            {t('dashboard.logins.failedLabel')} {todayLogins.failed}
            {totalToday > 0 ? ` (${failedPct}%)` : ''}
            <span className='h-2 w-2 rounded-full bg-destructive' />
          </span>
        </div>
        <div className='flex h-2 w-full overflow-hidden rounded-full bg-muted'>
          {totalToday > 0 && (
            <>
              <div
                className='h-full bg-emerald-500 transition-all'
                style={{ width: `${successPct}%` }}
              />
              <div
                className='h-full bg-destructive transition-all'
                style={{ width: `${failedPct}%` }}
              />
            </>
          )}
        </div>
      </div>

      {items.length === 0 ? (
        <div className='flex h-[180px] items-center justify-center rounded-md border border-dashed text-sm text-muted-foreground'>
          {t('dashboard.logins.empty')}
        </div>
      ) : (
        <ul className='divide-y'>
          {items.map((item) => {
            const isFailed = item.status === 'failed'
            return (
              <li
                key={item.id}
                className='flex items-start justify-between gap-3 py-2.5 first:pt-0 last:pb-0'
              >
                <div className='min-w-0 flex-1 space-y-0.5'>
                  <div className='flex items-center gap-2'>
                    <span className='truncate text-sm font-medium'>
                      {item.email || t('dashboard.logins.unknownEmail')}
                    </span>
                    <Badge
                      variant={isFailed ? 'destructive' : 'secondary'}
                      className='shrink-0 px-1.5 py-0 text-[10px]'
                    >
                      {t(`dashboard.logins.events.${item.event}`)}
                    </Badge>
                  </div>
                  <div className='truncate text-xs text-muted-foreground'>
                    <span>{item.client_ip || '-'}</span>
                    {isFailed && item.fail_reason ? (
                      <span> · {item.fail_reason}</span>
                    ) : null}
                  </div>
                </div>
                <div className='shrink-0 text-end'>
                  <div
                    className={
                      isFailed
                        ? 'text-xs font-medium text-destructive'
                        : 'text-xs font-medium text-emerald-600 dark:text-emerald-400'
                    }
                  >
                    {t(`dashboard.logins.status.${item.status}`)}
                  </div>
                  <div className='text-[11px] text-muted-foreground tabular-nums'>
                    {formatDateTime(item.created_at)}
                  </div>
                </div>
              </li>
            )
          })}
        </ul>
      )}
    </div>
  )
}
