import { useEffect, useMemo, useRef, useState } from 'react'
import { Check, Copy } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'

interface JsonViewerProps {
  raw: string
  emptyText: string
  title: string
}

export function JsonViewer({ raw, emptyText, title }: JsonViewerProps) {
  const { t } = useTranslation()
  const [mode, setMode] = useState<'pretty' | 'raw'>('pretty')
  const [copied, setCopied] = useState(false)
  const [prevRaw, setPrevRaw] = useState(raw)
  const timerRef = useRef<number | null>(null)

  if (raw !== prevRaw) {
    setPrevRaw(raw)
    setCopied(false)
  }

  useEffect(() => {
    return () => {
      if (timerRef.current !== null) {
        window.clearTimeout(timerRef.current)
      }
    }
  }, [])

  const { trimmed, isJson, formatted } = useMemo(() => {
    const nextTrimmed = raw.trim()
    if (!nextTrimmed) {
      return { trimmed: '', isJson: false, formatted: '' }
    }
    try {
      const parsed: unknown = JSON.parse(nextTrimmed)
      return {
        trimmed: nextTrimmed,
        isJson: true,
        formatted: JSON.stringify(parsed, null, 2),
      }
    } catch {
      return { trimmed: nextTrimmed, isJson: false, formatted: nextTrimmed }
    }
  }, [raw])

  const handleCopy = async () => {
    if (!trimmed) return
    try {
      await navigator.clipboard.writeText(
        mode === 'pretty' ? formatted : trimmed
      )
      setCopied(true)
      if (timerRef.current !== null) {
        window.clearTimeout(timerRef.current)
      }
      timerRef.current = window.setTimeout(() => {
        setCopied(false)
        timerRef.current = null
      }, 1500)
    } catch {
      toast.error(t('system.auditLogs.copyFailed'))
    }
  }

  const copyLabel = copied
    ? t('system.auditLogs.copied')
    : t('system.auditLogs.copy')

  return (
    <div className='space-y-2.5 pt-2'>
      <div className='flex items-center justify-between'>
        <span className='text-sm font-medium text-muted-foreground'>
          {title}
        </span>
        <div className='flex items-center gap-2'>
          {isJson && (
            <div
              role='group'
              aria-label={title}
              className='flex items-center rounded-md bg-muted/60 p-0.5 text-xs'
            >
              <button
                type='button'
                aria-pressed={mode === 'pretty'}
                onClick={() => setMode('pretty')}
                className={`rounded px-2 py-0.5 font-medium transition-colors ${
                  mode === 'pretty'
                    ? 'bg-background text-foreground shadow-xs'
                    : 'text-muted-foreground hover:text-foreground'
                }`}
              >
                {t('system.auditLogs.pretty')}
              </button>
              <button
                type='button'
                aria-pressed={mode === 'raw'}
                onClick={() => setMode('raw')}
                className={`rounded px-2 py-0.5 font-medium transition-colors ${
                  mode === 'raw'
                    ? 'bg-background text-foreground shadow-xs'
                    : 'text-muted-foreground hover:text-foreground'
                }`}
              >
                {t('system.auditLogs.raw')}
              </button>
            </div>
          )}
          {trimmed && (
            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  type='button'
                  variant='ghost'
                  size='icon'
                  className='h-8 w-8 text-muted-foreground hover:text-foreground'
                  onClick={() => void handleCopy()}
                  aria-label={copyLabel}
                >
                  {copied ? (
                    <Check className='h-4 w-4 text-emerald-500' />
                  ) : (
                    <Copy className='h-4 w-4' />
                  )}
                </Button>
              </TooltipTrigger>
              <TooltipContent>{copyLabel}</TooltipContent>
            </Tooltip>
          )}
        </div>
      </div>

      <span className='sr-only' aria-live='polite'>
        {copied ? t('system.auditLogs.copied') : ''}
      </span>

      {!trimmed ? (
        <div className='rounded-lg bg-muted/40 px-4 py-6 text-center text-sm text-muted-foreground'>
          {emptyText}
        </div>
      ) : (
        <pre className='max-h-96 overflow-auto rounded-lg bg-muted/40 p-4 font-mono text-[13px] leading-6 break-all whitespace-pre-wrap'>
          {isJson && mode === 'pretty' ? formatted : trimmed}
        </pre>
      )}
    </div>
  )
}
