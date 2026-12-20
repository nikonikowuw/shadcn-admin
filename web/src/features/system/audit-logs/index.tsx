import { useCallback, useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { Download } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Header } from '@/components/layout/header'
import { HeaderActions } from '@/components/layout/header-actions'
import { Main } from '@/components/layout/main'
import { usePermission } from '@/components/permission-guard'
import { Search } from '@/components/search'
import { ForbiddenError } from '@/features/errors/forbidden'
import { createAuditLogExport } from '../tasks/api'
import type { AuditLogsSearchParams, AuditTab } from './audit-log-meta'
import { LoginLogsTable } from './components/login-logs-table'
import {
  OperationLogsTable,
  type OperationLogExportFilters,
} from './components/operation-logs-table'

function buildCleanSearchParams(
  state: AuditLogsSearchParams
): AuditLogsSearchParams {
  const next: AuditLogsSearchParams = {}
  if (state.tab === 'logins') next.tab = 'logins'
  if (state.search) next.search = state.search
  if (state.module) next.module = state.module
  if (state.method) next.method = state.method
  if (state.event) next.event = state.event
  if (state.status) next.status = state.status
  if (state.start_at) next.start_at = state.start_at
  if (state.end_at) next.end_at = state.end_at
  if (state.sort_by) next.sort_by = state.sort_by
  if (state.sort_order) next.sort_order = state.sort_order
  if (state.page && state.page > 1) next.page = state.page
  if (state.limit && state.limit !== 20) next.limit = state.limit
  return next
}

export function SystemAuditLogsPage({
  initialSearch,
  onSearchChange,
}: {
  initialSearch?: AuditLogsSearchParams
  onSearchChange?: (search: AuditLogsSearchParams) => void
} = {}) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const canReadAuditLogs = usePermission('audit_log:read')
  const [activeTab, setActiveTab] = useState<AuditTab>(
    initialSearch?.tab === 'logins' ? 'logins' : 'operations'
  )
  const [exportFilters, setExportFilters] = useState<OperationLogExportFilters>(
    {}
  )

  const handleStateChange = useCallback(
    (state: AuditLogsSearchParams) => {
      onSearchChange?.(buildCleanSearchParams(state))
    },
    [onSearchChange]
  )

  const exportMutation = useMutation({
    mutationFn: () => createAuditLogExport(exportFilters),
    onSuccess: () => {
      toast.success(t('system.auditLogs.exportQueued'), {
        action: {
          label: t('system.auditLogs.viewTasks'),
          onClick: () => void navigate({ to: '/system/tasks' }),
        },
      })
    },
  })

  if (!canReadAuditLogs) {
    return <ForbiddenError />
  }

  return (
    <>
      <Header fixed>
        <Search />
        <HeaderActions />
      </Header>

      <Main className='flex flex-1 flex-col gap-4 sm:gap-6'>
        <div className='flex flex-wrap items-end justify-between gap-2'>
          <div>
            <h2 className='text-2xl font-bold tracking-tight'>
              {t('system.auditLogs.title')}
            </h2>
            <p className='text-muted-foreground'>
              {t('system.auditLogs.description')}
            </p>
          </div>
          {activeTab === 'operations' ? (
            <Button
              variant='outline'
              size='sm'
              onClick={() => exportMutation.mutate()}
              disabled={exportMutation.isPending}
            >
              <Download className='me-2 h-4 w-4' aria-hidden='true' />
              {t('system.auditLogs.exportCsv')}
            </Button>
          ) : null}
        </div>

        <Tabs
          value={activeTab}
          onValueChange={(value) => setActiveTab(value as AuditTab)}
          className='flex flex-1 flex-col'
        >
          <TabsList className='w-fit'>
            <TabsTrigger value='operations'>
              {t('system.auditLogs.tabs.operations')}
            </TabsTrigger>
            <TabsTrigger value='logins'>
              {t('system.auditLogs.tabs.logins')}
            </TabsTrigger>
          </TabsList>

          {/* 保留双标签页挂载以维持筛选与分页状态，仅对激活页开启数据查询 */}
          <TabsContent
            value='operations'
            forceMount
            hidden={activeTab !== 'operations'}
            className='mt-4 flex flex-1 flex-col data-[state=inactive]:hidden'
          >
            <OperationLogsTable
              enabled={activeTab === 'operations'}
              initialSearch={
                initialSearch?.tab !== 'logins' ? initialSearch : undefined
              }
              onFiltersChange={setExportFilters}
              onStateChange={handleStateChange}
            />
          </TabsContent>

          <TabsContent
            value='logins'
            forceMount
            hidden={activeTab !== 'logins'}
            className='mt-4 flex flex-1 flex-col data-[state=inactive]:hidden'
          >
            <LoginLogsTable
              enabled={activeTab === 'logins'}
              initialSearch={
                initialSearch?.tab === 'logins' ? initialSearch : undefined
              }
              onStateChange={handleStateChange}
            />
          </TabsContent>
        </Tabs>
      </Main>
    </>
  )
}
