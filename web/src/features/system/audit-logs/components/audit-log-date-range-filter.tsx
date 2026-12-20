import { useState } from 'react'
import { CalendarIcon } from 'lucide-react'
import { type DateRange } from 'react-day-picker'
import { useTranslation } from 'react-i18next'
import { formatShortDate } from '@/lib/datetime'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Calendar } from '@/components/ui/calendar'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import { Separator } from '@/components/ui/separator'

function buildLocalPresetRange(days: number): DateRange {
  const today = new Date()
  const end = new Date(today.getFullYear(), today.getMonth(), today.getDate())
  const start = new Date(
    end.getFullYear(),
    end.getMonth(),
    end.getDate() - (days - 1)
  )
  return { from: start, to: end }
}

function formatRangeLabel(range: DateRange): string {
  if (!range.from) return ''
  const start = formatShortDate(range.from)
  if (!range.to || range.from.toDateString() === range.to.toDateString()) {
    return start
  }
  return `${start} - ${formatShortDate(range.to)}`
}

export function AuditLogDateRangeFilter({
  value,
  onChange,
}: {
  value: DateRange | undefined
  onChange: (range: DateRange | undefined) => void
}) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)

  const applyPreset = (days: number) => {
    onChange(buildLocalPresetRange(days))
    setOpen(false)
  }

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button variant='outline' size='sm' className='h-8 border-dashed'>
          <CalendarIcon className='size-4' />
          {t('system.auditLogs.filters.timeRange')}
          {value?.from ? (
            <>
              <Separator orientation='vertical' className='mx-2 h-4' />
              <Badge
                variant='secondary'
                className='rounded-sm px-1 font-normal'
              >
                {formatRangeLabel(value)}
              </Badge>
            </>
          ) : null}
        </Button>
      </PopoverTrigger>
      <PopoverContent className='w-auto p-0' align='start'>
        <div className='flex flex-wrap items-center gap-1 border-b p-2'>
          <Button
            type='button'
            variant='ghost'
            size='sm'
            className='h-7 px-2 text-xs'
            onClick={() => applyPreset(1)}
          >
            {t('system.auditLogs.filters.presetToday')}
          </Button>
          <Button
            type='button'
            variant='ghost'
            size='sm'
            className='h-7 px-2 text-xs'
            onClick={() => applyPreset(7)}
          >
            {t('system.auditLogs.filters.presetLast7Days')}
          </Button>
          <Button
            type='button'
            variant='ghost'
            size='sm'
            className='h-7 px-2 text-xs'
            onClick={() => applyPreset(30)}
          >
            {t('system.auditLogs.filters.presetLast30Days')}
          </Button>
          {value?.from ? (
            <Button
              type='button'
              variant='ghost'
              size='sm'
              className='ms-auto h-7 px-2 text-xs'
              onClick={() => {
                onChange(undefined)
                setOpen(false)
              }}
            >
              {t('system.auditLogs.filters.clearTimeRange')}
            </Button>
          ) : null}
        </div>
        <Calendar
          mode='range'
          selected={value}
          onSelect={onChange}
          defaultMonth={value?.to ?? value?.from}
          disabled={{ after: new Date() }}
        />
      </PopoverContent>
    </Popover>
  )
}
