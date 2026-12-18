import { useEffect, useRef, useState } from 'react'
import { AlertTriangle, Check, Copy } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { formatDateTime } from '@/lib/datetime'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import type { LoginLogItem, OperationLogItem } from '../../api'
import { JsonViewer } from './json-viewer'

function methodBadgeClass(method: string): string {
  switch (method.toUpperCase()) {
    case 'POST':
      return 'bg-emerald-500/12 text-emerald-700 border-emerald-500/25 dark:text-emerald-300'
    case 'PUT':
    case 'PATCH':
      return 'bg-amber-500/12 text-amber-700 border-amber-500/25 dark:text-amber-300'
    case 'DELETE':
      return 'bg-rose-500/12 text-rose-700 border-rose-500/25 dark:text-rose-300'
    default:
      return 'bg-sky-500/12 text-sky-700 border-sky-500/25 dark:text-sky-300'
  }
}

function StatusPill({ ok, label }: { ok: boolean; label: string | number }) {
  return (
    <span
      className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 font-mono text-xs font-medium ${
        ok
          ? 'border-emerald-500/25 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
          : 'border-rose-500/25 bg-rose-500/10 text-rose-700 dark:text-rose-300'
      }`}
    >
      <span
        className={`h-2 w-2 rounded-full ${
          ok ? 'bg-emerald-500' : 'bg-rose-500'
        }`}
      />
      {label}
    </span>
  )
}

function InlineCopy({ value, label }: { value: string; label: string }) {
  const { t } = useTranslation()
  const [copied, setCopied] = useState(false)
  const timerRef = useRef<number | null>(null)

  useEffect(() => {
    return () => {
      if (timerRef.current !== null) {
        window.clearTimeout(timerRef.current)
      }
    }
  }, [])

  if (!value) return null

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(value)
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

  return (
    <button
      type='button'
      onClick={() => void handleCopy()}
      className='inline-flex h-6 w-6 shrink-0 items-center justify-center rounded text-muted-foreground transition-colors hover:bg-muted hover:text-foreground'
      aria-label={label}
    >
      {copied ? (
        <Check className='h-3.5 w-3.5 text-emerald-500' />
      ) : (
        <Copy className='h-3.5 w-3.5' />
      )}
    </button>
  )
}

function InfoRow({
  label,
  value,
  mono = false,
  copyable,
  copyLabel,
}: {
  label: string
  value: React.ReactNode
  mono?: boolean
  copyable?: string
  copyLabel?: string
}) {
  const { t } = useTranslation()
  return (
    <div className='grid grid-cols-[112px_1fr] items-baseline gap-4 py-2 text-sm'>
      <dt className='text-muted-foreground'>{label}</dt>
      <dd className='flex min-w-0 items-center justify-between gap-2'>
        <span
          className={
            mono
              ? 'font-mono text-[13px] leading-6 break-all'
              : 'leading-6 break-all'
          }
        >
          {value || '-'}
        </span>
        {copyable ? (
          <InlineCopy
            value={copyable}
            label={copyLabel ?? t('system.auditLogs.copy')}
          />
        ) : null}
      </dd>
    </div>
  )
}

interface OperationLogDetailSheetProps {
  log: OperationLogItem | null
  onClose: () => void
}

export function OperationLogDetailSheet({
  log,
  onClose,
}: OperationLogDetailSheetProps) {
  const { t } = useTranslation()
  const fullPath = log ? `${log.path}${log.query ? `?${log.query}` : ''}` : ''

  return (
    <Sheet
      open={log !== null}
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <SheetContent className='flex flex-col gap-0 p-0 sm:max-w-2xl'>
        <SheetHeader className='shrink-0 space-y-2 border-b px-6 py-5'>
          <div className='flex items-center gap-3 pr-8'>
            <SheetTitle className='text-lg font-semibold'>
              {t('system.auditLogs.detail.operationTitle')}
            </SheetTitle>
            {log && (
              <StatusPill ok={log.status_code < 400} label={log.status_code} />
            )}
          </div>
          {log && (
            <SheetDescription className='text-sm'>
              {formatDateTime(log.created_at)} · {log.latency_ms} ms
            </SheetDescription>
          )}
        </SheetHeader>

        {log && (
          <div className='flex-1 space-y-6 overflow-y-auto px-6 py-6'>
            {/* Request line */}
            <div className='flex items-center justify-between gap-3 rounded-lg bg-muted/50 px-4 py-3'>
              <div className='flex min-w-0 items-center gap-2.5'>
                <span
                  className={`inline-flex shrink-0 items-center rounded border px-2 py-0.5 font-mono text-xs font-semibold ${methodBadgeClass(log.method)}`}
                >
                  {log.method}
                </span>
                <code className='font-mono text-sm break-all text-foreground'>
                  {fullPath}
                </code>
              </div>
              <InlineCopy
                value={`${log.method} ${fullPath}`}
                label={t('system.auditLogs.copy')}
              />
            </div>

            {log.error_message && (
              <div className='flex items-start gap-3 rounded-lg bg-rose-500/8 px-4 py-3.5 text-sm text-rose-700 dark:text-rose-300'>
                <AlertTriangle className='mt-0.5 h-4 w-4 shrink-0' />
                <div className='space-y-1'>
                  <div className='font-semibold'>
                    {t('system.auditLogs.detail.errorMessage')}
                  </div>
                  <div className='break-all opacity-90'>
                    {log.error_message}
                  </div>
                </div>
              </div>
            )}

            {/* Borderless clean definition list */}
            <dl className='space-y-1'>
              <InfoRow
                label={t('system.auditLogs.columns.module')}
                value={log.module || '-'}
                mono
              />
              <InfoRow
                label={t('system.auditLogs.detail.requestId')}
                value={log.request_id || '-'}
                mono
                copyable={log.request_id}
                copyLabel={t('system.auditLogs.copy')}
              />
              <InfoRow
                label={t('system.auditLogs.detail.userId')}
                value={log.user_id || '-'}
                mono
                copyable={log.user_id ?? undefined}
                copyLabel={t('system.auditLogs.copy')}
              />
              <InfoRow
                label={t('system.auditLogs.detail.userRole')}
                value={log.user_role || '-'}
              />
              <InfoRow
                label={t('system.auditLogs.columns.clientIp')}
                value={log.client_ip || '-'}
                mono
                copyable={log.client_ip}
                copyLabel={t('system.auditLogs.copy')}
              />
              <InfoRow
                label={t('system.auditLogs.detail.userAgent')}
                value={log.user_agent || '-'}
              />
            </dl>

            <JsonViewer
              raw={log.request_body}
              title={t('system.auditLogs.detail.requestBody')}
              emptyText={t('system.auditLogs.detail.empty')}
            />
          </div>
        )}
      </SheetContent>
    </Sheet>
  )
}

interface LoginLogDetailSheetProps {
  log: LoginLogItem | null
  onClose: () => void
}

export function LoginLogDetailSheet({
  log,
  onClose,
}: LoginLogDetailSheetProps) {
  const { t } = useTranslation()

  return (
    <Sheet
      open={log !== null}
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <SheetContent className='flex flex-col gap-0 p-0 sm:max-w-xl'>
        <SheetHeader className='shrink-0 space-y-2 border-b px-6 py-5'>
          <div className='flex items-center gap-3 pr-8'>
            <SheetTitle className='text-lg font-semibold'>
              {t('system.auditLogs.detail.loginTitle')}
            </SheetTitle>
            {log && (
              <StatusPill
                ok={log.status === 'success'}
                label={t(`system.auditLogs.statuses.${log.status}`, {
                  defaultValue: log.status,
                })}
              />
            )}
          </div>
          {log && (
            <SheetDescription className='text-sm'>
              {formatDateTime(log.created_at)}
            </SheetDescription>
          )}
        </SheetHeader>

        {log && (
          <div className='flex-1 space-y-6 overflow-y-auto px-6 py-6'>
            {log.fail_reason && (
              <div className='flex items-start gap-3 rounded-lg bg-rose-500/8 px-4 py-3.5 text-sm text-rose-700 dark:text-rose-300'>
                <AlertTriangle className='mt-0.5 h-4 w-4 shrink-0' />
                <div className='space-y-1'>
                  <div className='font-semibold'>
                    {t('system.auditLogs.columns.failReason')}
                  </div>
                  <div className='break-all opacity-90'>{log.fail_reason}</div>
                </div>
              </div>
            )}

            <dl className='space-y-1'>
              <InfoRow
                label={t('system.auditLogs.columns.event')}
                value={t(`system.auditLogs.events.${log.event}`, {
                  defaultValue: log.event,
                })}
                mono
              />
              <InfoRow
                label={t('system.auditLogs.columns.email')}
                value={log.email || '-'}
                copyable={log.email}
                copyLabel={t('system.auditLogs.copy')}
              />
              <InfoRow
                label={t('system.auditLogs.detail.requestId')}
                value={log.request_id || '-'}
                mono
                copyable={log.request_id}
                copyLabel={t('system.auditLogs.copy')}
              />
              <InfoRow
                label={t('system.auditLogs.detail.userId')}
                value={log.user_id || '-'}
                mono
                copyable={log.user_id ?? undefined}
                copyLabel={t('system.auditLogs.copy')}
              />
              <InfoRow
                label={t('system.auditLogs.columns.clientIp')}
                value={log.client_ip || '-'}
                mono
                copyable={log.client_ip}
                copyLabel={t('system.auditLogs.copy')}
              />
              <InfoRow
                label={t('system.auditLogs.detail.userAgent')}
                value={log.user_agent || '-'}
              />
            </dl>
          </div>
        )}
      </SheetContent>
    </Sheet>
  )
}
