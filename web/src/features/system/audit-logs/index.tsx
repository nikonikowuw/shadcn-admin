import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { Download } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { isApiError } from '@/lib/api-client'
import { Button } from '@/components/ui/button'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { LanguageSwitch } from '@/components/language-switch'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { usePermission } from '@/components/permission-guard'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { Search } from '@/components/search'
import { ThemeSwitch } from '@/components/theme-switch'
import { ForbiddenError } from '@/features/errors/forbidden'
import { createAuditLogExport } from '../tasks/api'
import { LoginLogsTable } from './components/login-logs-table'
import {
  OperationLogsTable,
  type OperationLogExportFilters,
} from './components/operation-logs-table'

type AuditTab = 'operations' | 'logins'

export function SystemAuditLogsPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const canReadAuditLogs = usePermission('audit_log:read')
  const [activeTab, setActiveTab] = useState<AuditTab>('operations')
  const [exportFilters, setExportFilters] = useState<OperationLogExportFilters>(
    {}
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
    onError: (err) => {
      toast.error(
        isApiError(err) ? err.message : t('system.auditLogs.exportFailed')
      )
    },
  })

  if (!canReadAuditLogs) {
    return <ForbiddenError />
  }

  return (
    <>
      <Header fixed>
        <Search />
        <div className='ms-auto flex items-center space-x-4'>
          <LanguageSwitch />
          <ThemeSwitch />
          <ProfileDropdown />
        </div>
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
              <Download className='me-2 h-4 w-4' />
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
              onFiltersChange={setExportFilters}
            />
          </TabsContent>

          <TabsContent
            value='logins'
            forceMount
            hidden={activeTab !== 'logins'}
            className='mt-4 flex flex-1 flex-col data-[state=inactive]:hidden'
          >
            <LoginLogsTable enabled={activeTab === 'logins'} />
          </TabsContent>
        </Tabs>
      </Main>
    </>
  )
}
