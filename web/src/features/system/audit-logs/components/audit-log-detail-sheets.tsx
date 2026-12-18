import { useTranslation } from 'react-i18next'
import { formatDateTime } from '@/lib/datetime'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import type { LoginLogItem, OperationLogItem } from '../../api'

interface OperationLogDetailSheetProps {
  log: OperationLogItem | null
  onClose: () => void
}

export function OperationLogDetailSheet({
  log,
  onClose,
}: OperationLogDetailSheetProps) {
  const { t } = useTranslation()

  return (
    <Sheet
      open={log !== null}
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <SheetContent className='overflow-y-auto sm:max-w-lg'>
        <SheetHeader className='px-6 pt-6'>
          <SheetTitle>{t('system.auditLogs.detail.operationTitle')}</SheetTitle>
          <SheetDescription>
            {log ? formatDateTime(log.created_at) : ''}
          </SheetDescription>
        </SheetHeader>
        {log && (
          <div className='space-y-3 px-6 pb-6 text-sm'>
            <div>
              <div className='text-xs text-muted-foreground'>
                {t('system.auditLogs.detail.requestId')}
              </div>
              <div className='font-mono text-xs'>{log.request_id || '-'}</div>
            </div>
            <div className='grid grid-cols-2 gap-2'>
              <div>
                <div className='text-xs text-muted-foreground'>
                  {t('system.auditLogs.detail.userId')}
                </div>
                <div className='font-mono text-xs break-all'>
                  {log.user_id || '-'}
                </div>
              </div>
              <div>
                <div className='text-xs text-muted-foreground'>
                  {t('system.auditLogs.detail.userRole')}
                </div>
                <div>{log.user_role || '-'}</div>
              </div>
            </div>
            <div>
              <div className='text-xs text-muted-foreground'>
                {t('system.auditLogs.columns.path')}
              </div>
              <div className='font-mono text-xs break-all'>
                {log.method} {log.path}
                {log.query ? `?${log.query}` : ''}
              </div>
            </div>
            <div>
              <div className='text-xs text-muted-foreground'>
                {t('system.auditLogs.detail.userAgent')}
              </div>
              <div className='text-xs break-all'>{log.user_agent || '-'}</div>
            </div>
            <div>
              <div className='text-xs text-muted-foreground'>
                {t('system.auditLogs.detail.requestBody')}
              </div>
              <pre className='mt-1 max-h-60 overflow-auto rounded bg-muted p-2 font-mono text-xs break-all whitespace-pre-wrap'>
                {log.request_body || t('system.auditLogs.detail.empty')}
              </pre>
            </div>
            {log.error_message && (
              <div>
                <div className='text-xs text-muted-foreground'>
                  {t('system.auditLogs.detail.errorMessage')}
                </div>
                <div className='text-xs text-destructive'>
                  {log.error_message}
                </div>
              </div>
            )}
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
      <SheetContent className='overflow-y-auto sm:max-w-lg'>
        <SheetHeader className='px-6 pt-6'>
          <SheetTitle>{t('system.auditLogs.detail.loginTitle')}</SheetTitle>
          <SheetDescription>
            {log ? formatDateTime(log.created_at) : ''}
          </SheetDescription>
        </SheetHeader>
        {log && (
          <div className='space-y-3 px-6 pb-6 text-sm'>
            <div>
              <div className='text-xs text-muted-foreground'>
                {t('system.auditLogs.detail.requestId')}
              </div>
              <div className='font-mono text-xs'>{log.request_id || '-'}</div>
            </div>
            <div>
              <div className='text-xs text-muted-foreground'>
                {t('system.auditLogs.columns.email')}
              </div>
              <div>{log.email || '-'}</div>
            </div>
            <div>
              <div className='text-xs text-muted-foreground'>
                {t('system.auditLogs.detail.userId')}
              </div>
              <div className='font-mono text-xs break-all'>
                {log.user_id || '-'}
              </div>
            </div>
            <div>
              <div className='text-xs text-muted-foreground'>
                {t('system.auditLogs.columns.clientIp')}
              </div>
              <div className='font-mono text-xs'>{log.client_ip || '-'}</div>
            </div>
            <div>
              <div className='text-xs text-muted-foreground'>
                {t('system.auditLogs.detail.userAgent')}
              </div>
              <div className='text-xs break-all'>{log.user_agent || '-'}</div>
            </div>
            {log.fail_reason && (
              <div>
                <div className='text-xs text-muted-foreground'>
                  {t('system.auditLogs.columns.failReason')}
                </div>
                <div className='text-xs text-destructive'>
                  {log.fail_reason}
                </div>
              </div>
            )}
          </div>
        )}
      </SheetContent>
    </Sheet>
  )
}
