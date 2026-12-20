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

function renderJsonValue(value: unknown, depth = 0): React.ReactNode {
  if (value === null) {
    return <span className='text-purple-600 dark:text-purple-400'>null</span>
  }
  if (typeof value === 'boolean') {
    return (
      <span className='text-purple-600 dark:text-purple-400'>
        {String(value)}
      </span>
    )
  }
  if (typeof value === 'number') {
    return <span className='text-amber-600 dark:text-amber-400'>{value}</span>
  }
  if (typeof value === 'string') {
    if (value === '[REDACTED]') {
      return (
        <span className='rounded bg-amber-500/15 px-1.5 py-0.5 text-xs font-medium text-amber-700 dark:text-amber-300'>
          [REDACTED]
        </span>
      )
    }
    // Use JSON.stringify so embedded quotes, backslashes, and newlines match raw JSON output.
    return (
      <span className='text-emerald-600 dark:text-emerald-400'>
        {JSON.stringify(value)}
      </span>
    )
  }

  const indent = '  '.repeat(depth)
  const childIndent = '  '.repeat(depth + 1)

  if (Array.isArray(value)) {
    if (value.length === 0) {
      return <span className='text-muted-foreground'>[]</span>
    }
    return (
      <>
        <span className='text-muted-foreground'>[</span>
        {'\n'}
        {value.map((item, idx) => (
          <span key={idx}>
            {childIndent}
            {renderJsonValue(item, depth + 1)}
            {idx < value.length - 1 ? (
              <span className='text-muted-foreground'>,</span>
            ) : null}
            {'\n'}
          </span>
        ))}
        {indent}
        <span className='text-muted-foreground'>]</span>
      </>
    )
  }

  if (typeof value === 'object') {
    const entries = Object.entries(value as Record<string, unknown>)
    if (entries.length === 0) {
      return <span className='text-muted-foreground'>{'{}'}</span>
    }
    return (
      <>
        <span className='text-muted-foreground'>{'{'}</span>
        {'\n'}
        {entries.map(([k, v], idx) => (
          <span key={k}>
            {childIndent}
            <span className='text-sky-600 dark:text-sky-400'>
              {JSON.stringify(k)}
            </span>
            <span className='text-muted-foreground'>: </span>
            {renderJsonValue(v, depth + 1)}
            {idx < entries.length - 1 ? (
              <span className='text-muted-foreground'>,</span>
            ) : null}
            {'\n'}
          </span>
        ))}
        {indent}
        <span className='text-muted-foreground'>{'}'}</span>
      </>
    )
  }

  return <span>{String(value)}</span>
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

  const { trimmed, parsed, isJson, formatted, prettyNode } = useMemo(() => {
    const nextTrimmed = raw.trim()
    if (!nextTrimmed) {
      return {
        trimmed: '',
        parsed: undefined as unknown,
        isJson: false,
        formatted: '',
        prettyNode: null as React.ReactNode,
      }
    }
    try {
      const nextParsed: unknown = JSON.parse(nextTrimmed)
      return {
        trimmed: nextTrimmed,
        parsed: nextParsed,
        isJson: true,
        formatted: JSON.stringify(nextParsed, null, 2),
        prettyNode: renderJsonValue(nextParsed),
      }
    } catch {
      return {
        trimmed: nextTrimmed,
        parsed: undefined as unknown,
        isJson: false,
        formatted: nextTrimmed,
        prettyNode: null as React.ReactNode,
      }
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
          {isJson && mode === 'pretty' && parsed !== undefined
            ? prettyNode
            : trimmed}
        </pre>
      )}
    </div>
  )
}
