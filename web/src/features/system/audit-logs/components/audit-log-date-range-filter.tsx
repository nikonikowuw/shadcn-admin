import { useId, useState } from 'react'
import { CalendarIcon } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { formatShortDate, formatTimeOfDay } from '@/lib/datetime'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import { Separator } from '@/components/ui/separator'
import { type AuditLogTimeRange } from '../audit-log-meta'

type PresetKey =
  | 'last15m'
  | 'last1h'
  | 'last24h'
  | 'today'
  | 'last7d'
  | 'last30d'

const DEFAULT_START_TIME = '00:00:00'
const DEFAULT_END_TIME = '23:59:59'

function pad2(n: number): string {
  return String(n).padStart(2, '0')
}

function toDateValue(date: Date): string {
  return `${date.getFullYear()}-${pad2(date.getMonth() + 1)}-${pad2(date.getDate())}`
}

function toTimeValue(date: Date): string {
  return `${pad2(date.getHours())}:${pad2(date.getMinutes())}:${pad2(date.getSeconds())}`
}

function combineLocal(dateStr: string, timeStr: string): Date | null {
  if (!dateStr || !timeStr) return null
  const d = new Date(`${dateStr}T${timeStr}`)
  return Number.isNaN(d.getTime()) ? null : d
}

function buildLocalDayPreset(days: number): AuditLogTimeRange {
  const today = new Date()
  const end = new Date(today.getFullYear(), today.getMonth(), today.getDate())
  const start = new Date(
    end.getFullYear(),
    end.getMonth(),
    end.getDate() - (days - 1)
  )
  return { from: start, to: end, exact: false }
}

function buildRelativePreset(minutes: number): AuditLogTimeRange {
  const end = new Date()
  end.setMilliseconds(0)
  return {
    from: new Date(end.getTime() - minutes * 60_000),
    to: end,
    exact: true,
  }
}

function formatRangeLabel(range: AuditLogTimeRange): string {
  if (!range.from) return ''
  const endDate = range.to ?? range.from
  const sameDay = range.from.toDateString() === endDate.toDateString()
  if (range.exact) {
    const startLabel = `${formatShortDate(range.from)} ${formatTimeOfDay(range.from)}`
    const endLabel = sameDay
      ? formatTimeOfDay(endDate)
      : `${formatShortDate(endDate)} ${formatTimeOfDay(endDate)}`
    return `${startLabel} - ${endLabel}`
  }
  const start = formatShortDate(range.from)
  return sameDay ? start : `${start} - ${formatShortDate(endDate)}`
}

export function AuditLogDateRangeFilter({
  value,
  onChange,
}: {
  value: AuditLogTimeRange | undefined
  onChange: (range: AuditLogTimeRange | undefined) => void
}) {
  const { t } = useTranslation()
  const errorId = useId()
  const [open, setOpen] = useState(false)
  const [activePreset, setActivePreset] = useState<PresetKey | null>(null)
  const [hasManualTime, setHasManualTime] = useState(false)
  const [draft, setDraft] = useState<{
    startDate: string
    endDate: string
    startTime: string
    endTime: string
  } | null>(null)
  const [rangeInvalid, setRangeInvalid] = useState(false)
  const [needsDateHint, setNeedsDateHint] = useState(false)

  const startDate =
    draft?.startDate ?? (value?.from ? toDateValue(value.from) : '')
  const endDate =
    draft?.endDate ?? (value?.from ? toDateValue(value.to ?? value.from) : '')
  const startTime =
    draft?.startTime ??
    (value?.from && value.exact ? toTimeValue(value.from) : DEFAULT_START_TIME)
  const endTime =
    draft?.endTime ??
    (value?.from && value.exact
      ? toTimeValue(value.to ?? value.from)
      : DEFAULT_END_TIME)
  const currentPreset = value?.from ? activePreset : null
  const todayStr = toDateValue(new Date())

  const clearDraft = () => {
    setDraft(null)
    setRangeInvalid(false)
    setNeedsDateHint(false)
  }

  const applyRange = (
    nextStartDate: string,
    nextEndDate: string,
    nextStartTime: string,
    nextEndTime: string,
    exact: boolean
  ) => {
    if (!nextStartDate) {
      setHasManualTime(false)
      if (!exact) {
        clearDraft()
        onChange(undefined)
      } else {
        setDraft({
          startDate: nextStartDate,
          endDate: nextEndDate,
          startTime: nextStartTime,
          endTime: nextEndTime,
        })
        setRangeInvalid(false)
        setNeedsDateHint(true)
      }
      return
    }
    const resolvedEndDate = nextEndDate || nextStartDate
    const from = combineLocal(
      nextStartDate,
      exact ? nextStartTime : DEFAULT_START_TIME
    )
    const to = combineLocal(
      resolvedEndDate,
      exact ? nextEndTime : DEFAULT_END_TIME
    )
    if (!from || !to) return
    if (from.getTime() > to.getTime()) {
      setDraft({
        startDate: nextStartDate,
        endDate: resolvedEndDate,
        startTime: nextStartTime,
        endTime: nextEndTime,
      })
      setRangeInvalid(true)
      setNeedsDateHint(false)
      return
    }
    clearDraft()
    onChange({ from, to, exact })
  }

  const handleChange = (
    field: 'startDate' | 'endDate' | 'startTime' | 'endTime',
    nextVal: string
  ) => {
    setActivePreset(null)
    const nextStartDate = field === 'startDate' ? nextVal : startDate
    const nextEndDate =
      field === 'endDate'
        ? nextVal
        : field === 'startDate' && !endDate
          ? nextVal
          : endDate
    const nextStartTime = field === 'startTime' ? nextVal : startTime
    const nextEndTime = field === 'endTime' ? nextVal : endTime
    const isTimeEdit = field === 'startTime' || field === 'endTime'
    const keepExact =
      isTimeEdit ||
      (hasManualTime &&
        (nextStartTime !== DEFAULT_START_TIME ||
          nextEndTime !== DEFAULT_END_TIME))

    if (isTimeEdit) {
      setHasManualTime(true)
    } else if (!keepExact) {
      setHasManualTime(false)
    }
    applyRange(
      nextStartDate,
      nextEndDate,
      nextStartTime,
      nextEndTime,
      keepExact
    )
  }

  const applyPreset = (key: PresetKey, range: AuditLogTimeRange) => {
    setActivePreset(key)
    setHasManualTime(false)
    clearDraft()
    onChange(range)
    setOpen(false)
  }

  const errorMessage = rangeInvalid
    ? t('system.auditLogs.filters.invalidTimeRange')
    : needsDateHint
      ? t('system.auditLogs.filters.selectDateFirst')
      : null

  const relativePresets: { key: PresetKey; label: string; minutes: number }[] =
    [
      {
        key: 'last15m',
        label: t('system.auditLogs.filters.presetLast15m'),
        minutes: 15,
      },
      {
        key: 'last1h',
        label: t('system.auditLogs.filters.presetLast1h'),
        minutes: 60,
      },
      {
        key: 'last24h',
        label: t('system.auditLogs.filters.presetLast24h'),
        minutes: 24 * 60,
      },
    ]

  const dayPresets: { key: PresetKey; label: string; days: number }[] = [
    {
      key: 'today',
      label: t('system.auditLogs.filters.presetToday'),
      days: 1,
    },
    {
      key: 'last7d',
      label: t('system.auditLogs.filters.presetLast7Days'),
      days: 7,
    },
    {
      key: 'last30d',
      label: t('system.auditLogs.filters.presetLast30Days'),
      days: 30,
    },
  ]

  return (
    <Popover
      open={open}
      onOpenChange={(nextOpen) => {
        setOpen(nextOpen)
        if (!nextOpen && value?.from) {
          clearDraft()
        }
      }}
    >
      <PopoverTrigger asChild>
        <Button variant='outline' size='sm' className='h-8 border-dashed'>
          <CalendarIcon className='size-4' />
          {t('system.auditLogs.filters.timeRange')}
          {value?.from ? (
            <>
              <Separator orientation='vertical' className='mx-2 h-4' />
              <Badge
                variant='secondary'
                className='rounded-sm px-1.5 font-normal tabular-nums'
              >
                {formatRangeLabel(value)}
              </Badge>
            </>
          ) : null}
        </Button>
      </PopoverTrigger>
      <PopoverContent className='w-auto p-0 shadow-lg' align='start'>
        <div className='flex flex-col sm:flex-row'>
          <div className='flex flex-row flex-wrap gap-1 border-b bg-muted/20 p-2 sm:w-28 sm:shrink-0 sm:flex-col sm:flex-nowrap sm:border-e sm:border-b-0'>
            {relativePresets.map((preset) => (
              <Button
                key={preset.key}
                type='button'
                variant='ghost'
                size='sm'
                className={cn(
                  'h-7 justify-start px-2.5 text-xs font-normal',
                  currentPreset === preset.key &&
                    'bg-accent font-medium text-accent-foreground'
                )}
                onClick={() =>
                  applyPreset(preset.key, buildRelativePreset(preset.minutes))
                }
              >
                {preset.label}
              </Button>
            ))}
            <Separator className='my-1 hidden sm:block' />
            {dayPresets.map((preset) => (
              <Button
                key={preset.key}
                type='button'
                variant='ghost'
                size='sm'
                className={cn(
                  'h-7 justify-start px-2.5 text-xs font-normal',
                  currentPreset === preset.key &&
                    'bg-accent font-medium text-accent-foreground'
                )}
                onClick={() =>
                  applyPreset(preset.key, buildLocalDayPreset(preset.days))
                }
              >
                {preset.label}
              </Button>
            ))}
          </div>

          <div className='space-y-3 p-3'>
            <div className='grid grid-cols-2 gap-2'>
              <label className='flex flex-col gap-1 text-xs text-muted-foreground'>
                <span>{t('system.auditLogs.filters.startDate')}</span>
                <Input
                  type='date'
                  max={todayStr}
                  aria-label={t('system.auditLogs.filters.startDate')}
                  aria-invalid={rangeInvalid}
                  aria-describedby={errorMessage ? errorId : undefined}
                  value={startDate}
                  onChange={(e) => handleChange('startDate', e.target.value)}
                  className='h-8 w-[144px] font-mono text-xs tabular-nums'
                />
              </label>

              <label className='flex flex-col gap-1 text-xs text-muted-foreground'>
                <span>{t('system.auditLogs.filters.endDate')}</span>
                <Input
                  type='date'
                  max={todayStr}
                  aria-label={t('system.auditLogs.filters.endDate')}
                  aria-invalid={rangeInvalid}
                  aria-describedby={errorMessage ? errorId : undefined}
                  value={endDate}
                  onChange={(e) => handleChange('endDate', e.target.value)}
                  className='h-8 w-[144px] font-mono text-xs tabular-nums'
                />
              </label>

              <label className='flex flex-col gap-1 text-xs text-muted-foreground'>
                <span>{t('system.auditLogs.filters.startTime')}</span>
                <Input
                  type='time'
                  step='1'
                  aria-label={t('system.auditLogs.filters.startTime')}
                  aria-invalid={rangeInvalid}
                  aria-describedby={errorMessage ? errorId : undefined}
                  value={startTime}
                  onChange={(e) => handleChange('startTime', e.target.value)}
                  className='h-8 w-[144px] font-mono text-xs tabular-nums'
                />
              </label>

              <label className='flex flex-col gap-1 text-xs text-muted-foreground'>
                <span>{t('system.auditLogs.filters.endTime')}</span>
                <Input
                  type='time'
                  step='1'
                  aria-label={t('system.auditLogs.filters.endTime')}
                  aria-invalid={rangeInvalid}
                  aria-describedby={errorMessage ? errorId : undefined}
                  value={endTime}
                  onChange={(e) => handleChange('endTime', e.target.value)}
                  className='h-8 w-[144px] font-mono text-xs tabular-nums'
                />
              </label>
            </div>

            {errorMessage ? (
              <p
                id={errorId}
                role={needsDateHint ? 'status' : 'alert'}
                className={cn(
                  'text-xs',
                  needsDateHint ? 'text-muted-foreground' : 'text-destructive'
                )}
              >
                {errorMessage}
              </p>
            ) : null}

            {value?.from || draft ? (
              <div className='flex justify-end'>
                <Button
                  type='button'
                  variant='ghost'
                  size='sm'
                  className='h-7 px-2.5 text-xs text-muted-foreground hover:text-foreground'
                  onClick={() => {
                    setActivePreset(null)
                    setHasManualTime(false)
                    clearDraft()
                    onChange(undefined)
                    setOpen(false)
                  }}
                >
                  {t('system.auditLogs.filters.clearTimeRange')}
                </Button>
              </div>
            ) : null}
          </div>
        </div>
      </PopoverContent>
    </Popover>
  )
}
