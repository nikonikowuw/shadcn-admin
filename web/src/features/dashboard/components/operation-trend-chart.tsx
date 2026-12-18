import { useTranslation } from 'react-i18next'
import {
  Bar,
  BarChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts'
import { type OperationTrendPoint } from '../api'

interface TooltipPayloadEntry {
  dataKey?: string
  value?: number
  payload?: OperationTrendPoint
}

function TrendTooltip({
  active,
  payload,
}: {
  active?: boolean
  payload?: TooltipPayloadEntry[]
}) {
  const { t } = useTranslation()
  if (!active || !payload || payload.length === 0) return null
  const point = payload[0]?.payload
  if (!point) return null

  return (
    <div className='rounded-md border bg-popover px-3 py-2 text-xs text-popover-foreground shadow-sm'>
      <div className='mb-1.5 font-medium tabular-nums'>{point.date}</div>
      <div className='space-y-1'>
        <div className='flex items-center justify-between gap-4'>
          <span className='flex items-center gap-1.5 text-muted-foreground'>
            <span className='h-2 w-2 rounded-full bg-emerald-500' />
            {t('dashboard.trend.seriesSuccess')}
          </span>
          <span className='font-medium tabular-nums'>{point.success}</span>
        </div>
        <div className='flex items-center justify-between gap-4'>
          <span className='flex items-center gap-1.5 text-muted-foreground'>
            <span className='h-2 w-2 rounded-full bg-destructive' />
            {t('dashboard.trend.seriesFailed')}
          </span>
          <span className='font-medium tabular-nums'>{point.failed}</span>
        </div>
        <div className='flex items-center justify-between gap-4 border-t pt-1'>
          <span className='text-muted-foreground'>
            {t('dashboard.trend.totalLabel')}
          </span>
          <span className='font-semibold tabular-nums'>{point.total}</span>
        </div>
      </div>
    </div>
  )
}

function formatShortDate(date: string): string {
  // Expected ISO date YYYY-MM-DD from the backend.
  return date.length >= 10 ? date.slice(5) : date
}

export function OperationTrendChart({ data }: { data: OperationTrendPoint[] }) {
  const { t } = useTranslation()
  const hasActivity = data.some((point) => point.total > 0)

  if (!hasActivity) {
    return (
      <div className='flex h-[280px] items-center justify-center rounded-md border border-dashed text-sm text-muted-foreground'>
        {t('dashboard.trend.empty')}
      </div>
    )
  }

  return (
    <div className='space-y-3'>
      <ResponsiveContainer width='100%' height={280}>
        <BarChart
          data={data}
          margin={{ top: 8, right: 8, left: -12, bottom: 0 }}
        >
          <CartesianGrid
            strokeDasharray='3 3'
            vertical={false}
            className='stroke-border'
          />
          <XAxis
            dataKey='date'
            tickFormatter={formatShortDate}
            fontSize={12}
            tickLine={false}
            axisLine={false}
            className='fill-muted-foreground'
            minTickGap={16}
          />
          <YAxis
            allowDecimals={false}
            fontSize={12}
            tickLine={false}
            axisLine={false}
            className='fill-muted-foreground'
          />
          <Tooltip
            cursor={{ className: 'fill-muted/50' }}
            content={<TrendTooltip />}
          />
          <Bar
            dataKey='success'
            stackId='ops'
            className='fill-emerald-500/85 dark:fill-emerald-400/85'
            radius={[0, 0, 0, 0]}
          />
          <Bar
            dataKey='failed'
            stackId='ops'
            className='fill-destructive/85'
            radius={[4, 4, 0, 0]}
          />
        </BarChart>
      </ResponsiveContainer>
      <div className='flex items-center justify-center gap-4 text-xs text-muted-foreground'>
        <span className='flex items-center gap-1.5'>
          <span className='h-2.5 w-2.5 rounded-sm bg-emerald-500/85 dark:bg-emerald-400/85' />
          {t('dashboard.trend.seriesSuccess')}
        </span>
        <span className='flex items-center gap-1.5'>
          <span className='h-2.5 w-2.5 rounded-sm bg-destructive/85' />
          {t('dashboard.trend.seriesFailed')}
        </span>
      </div>
    </div>
  )
}
