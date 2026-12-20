import { useId, useState } from 'react'
import { CalendarIcon, ClockIcon } from 'lucide-react'
import { type DateRange } from 'react-day-picker'
import { useTranslation } from 'react-i18next'
import { formatShortDate, formatTimeOfDay } from '@/lib/datetime'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Calendar } from '@/components/ui/calendar'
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

function toTimeInputValue(date: Date): string {
  return `${pad2(date.getHours())}:${pad2(date.getMinutes())}:${pad2(date.getSeconds())}`
}

function parseTimeInput(
  raw: string
): { hours: number; minutes: number; seconds: number } | null {
  const match = /^(\d{1,2}):(\d{2})(?::(\d{2}))?$/.exec(raw.trim())
  if (!match) return null
  const hours = Number(match[1])
  const minutes = Number(match[2])
  const seconds = match[3] ? Number(match[3]) : 0
  if (hours > 23 || minutes > 59 || seconds > 59) return null
  return { hours, minutes, seconds }
}

function applyLocalTime(base: Date, timeStr: string): Date | null {
  const parsed = parseTimeInput(timeStr)
  if (!parsed) return null
  return new Date(
    base.getFullYear(),
    base.getMonth(),
    base.getDate(),
    parsed.hours,
    parsed.minutes,
    parsed.seconds
  )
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
  const start = new Date(end.getTime() - minutes * 60_000)
  return { from: start, to: end, exact: true }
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
  // Track whether times came from manual edits so selecting a new calendar day
  // after a relative preset resets cleanly to full local calendar days.
  const [hasManualTime, setHasManualTime] = useState(false)
  // Keep draft inputs only while editing an incomplete, invalid, or date-less time string;
  // otherwise derive values directly from the controlled `value` prop.
  const [draftTimes, setDraftTimes] = useState<{
    start: string
    end: string
  } | null>(null)
  const [rangeInvalid, setRangeInvalid] = useState(false)
  const [formatInvalid, setFormatInvalid] = useState<{
    start: boolean
    end: boolean
  }>({ start: false, end: false })
  const [needsDateHint, setNeedsDateHint] = useState(false)

  const derivedStartTime =
    value?.from && value.exact
      ? toTimeInputValue(value.from)
      : DEFAULT_START_TIME
  const derivedEndTime =
    value?.from && value.exact
      ? toTimeInputValue(value.to ?? value.from)
      : DEFAULT_END_TIME
  const startTimeInput = draftTimes?.start ?? derivedStartTime
  const endTimeInput = draftTimes?.end ?? derivedEndTime
  const currentPreset = value?.from ? activePreset : null

  const clearDraft = () => {
    setDraftTimes(null)
    setRangeInvalid(false)
    setFormatInvalid({ start: false, end: false })
    setNeedsDateHint(false)
  }

  const emitRange = (
    dateRange: DateRange | undefined,
    nextStartTime: string,
    nextEndTime: string,
    exact: boolean
  ) => {
    if (!dateRange?.from) {
      setActivePreset(null)
      setHasManualTime(false)
      clearDraft()
      onChange(undefined)
      return
    }
    const endDay = dateRange.to ?? dateRange.from
    if (!exact) {
      clearDraft()
      onChange({ from: dateRange.from, to: endDay, exact: false })
      return
    }
    const fromWithTime = applyLocalTime(dateRange.from, nextStartTime)
    const toWithTime = applyLocalTime(endDay, nextEndTime)
    if (!fromWithTime || !toWithTime) {
      setDraftTimes({ start: nextStartTime, end: nextEndTime })
      setRangeInvalid(false)
      setNeedsDateHint(false)
      setFormatInvalid({
        start: !fromWithTime,
        end: !toWithTime,
      })
      return
    }
    setFormatInvalid({ start: false, end: false })
    setNeedsDateHint(false)
    if (fromWithTime.getTime() > toWithTime.getTime()) {
      setDraftTimes({ start: nextStartTime, end: nextEndTime })
      setRangeInvalid(true)
      return
    }
    clearDraft()
    onChange({ from: fromWithTime, to: toWithTime, exact: true })
  }

  const handleCalendarSelect = (next: DateRange | undefined) => {
    setActivePreset(null)
    const keepManualTime =
      hasManualTime &&
      (startTimeInput !== DEFAULT_START_TIME ||
        endTimeInput !== DEFAULT_END_TIME)
    if (!keepManualTime) {
      setHasManualTime(false)
    }
    emitRange(next, startTimeInput, endTimeInput, keepManualTime)
  }

  const handleTimeChange = (which: 'start' | 'end', nextTime: string) => {
    setActivePreset(null)
    const updatedStart = which === 'start' ? nextTime : startTimeInput
    const updatedEnd = which === 'end' ? nextTime : endTimeInput
    const startValid = parseTimeInput(updatedStart) !== null
    const endValid = parseTimeInput(updatedEnd) !== null

    if (!value?.from) {
      setHasManualTime(true)
      setDraftTimes({ start: updatedStart, end: updatedEnd })
      setFormatInvalid({ start: !startValid, end: !endValid })
      setRangeInvalid(false)
      setNeedsDateHint(startValid && endValid)
      return
    }

    setHasManualTime(true)
    emitRange(
      { from: value.from, to: value.to ?? value.from },
      updatedStart,
      updatedEnd,
      true
    )
  }

  const handleTimeBlur = (which: 'start' | 'end') => {
    const raw = which === 'start' ? startTimeInput : endTimeInput
    const parsed = parseTimeInput(raw)
    if (!parsed) return
    const normalized = `${pad2(parsed.hours)}:${pad2(parsed.minutes)}:${pad2(parsed.seconds)}`
    if (normalized !== raw) {
      handleTimeChange(which, normalized)
    }
  }

  const applyPreset = (key: PresetKey, range: AuditLogTimeRange) => {
    setActivePreset(key)
    setHasManualTime(false)
    clearDraft()
    onChange(range)
    setOpen(false)
  }

  const hasFormatError = formatInvalid.start || formatInvalid.end
  const errorMessage = hasFormatError
    ? t('system.auditLogs.filters.invalidTimeFormat')
    : rangeInvalid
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

          <div className='flex flex-col'>
            <Calendar
              mode='range'
              showOutsideDays={false}
              selected={
                value?.from ? { from: value.from, to: value.to } : undefined
              }
              onSelect={handleCalendarSelect}
              defaultMonth={value?.to ?? value?.from}
              disabled={{ after: new Date() }}
            />
          </div>
        </div>

        <div className='space-y-2 border-t bg-muted/15 px-3 py-2.5'>
          <div className='flex flex-wrap items-end gap-2'>
            <label className='flex flex-col gap-1 text-xs text-muted-foreground'>
              <span>{t('system.auditLogs.filters.startTime')}</span>
              <div className='relative'>
                <Input
                  type='text'
                  inputMode='numeric'
                  maxLength={8}
                  placeholder={DEFAULT_START_TIME}
                  aria-label={t('system.auditLogs.filters.startTime')}
                  aria-invalid={rangeInvalid || formatInvalid.start}
                  aria-describedby={errorMessage ? errorId : undefined}
                  value={startTimeInput}
                  onChange={(e) => handleTimeChange('start', e.target.value)}
                  onBlur={() => handleTimeBlur('start')}
                  className='h-8 w-[112px] pe-7 font-mono text-xs tabular-nums'
                />
                <ClockIcon
                  aria-hidden='true'
                  className='pointer-events-none absolute end-2 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground/70'
                />
              </div>
            </label>

            <span className='pb-1.5 text-xs text-muted-foreground'>–</span>

            <label className='flex flex-col gap-1 text-xs text-muted-foreground'>
              <span>{t('system.auditLogs.filters.endTime')}</span>
              <div className='relative'>
                <Input
                  type='text'
                  inputMode='numeric'
                  maxLength={8}
                  placeholder={DEFAULT_END_TIME}
                  aria-label={t('system.auditLogs.filters.endTime')}
                  aria-invalid={rangeInvalid || formatInvalid.end}
                  aria-describedby={errorMessage ? errorId : undefined}
                  value={endTimeInput}
                  onChange={(e) => handleTimeChange('end', e.target.value)}
                  onBlur={() => handleTimeBlur('end')}
                  className='h-8 w-[112px] pe-7 font-mono text-xs tabular-nums'
                />
                <ClockIcon
                  aria-hidden='true'
                  className='pointer-events-none absolute end-2 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground/70'
                />
              </div>
            </label>

            {value?.from || draftTimes ? (
              <Button
                type='button'
                variant='ghost'
                size='sm'
                className='ms-auto h-8 px-2.5 text-xs text-muted-foreground hover:text-foreground'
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
            ) : null}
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
        </div>
      </PopoverContent>
    </Popover>
  )
}
