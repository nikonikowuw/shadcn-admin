import { useTranslation } from 'react-i18next'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { LanguageSwitch } from '@/components/language-switch'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { Search } from '@/components/search'
import { ThemeSwitch } from '@/components/theme-switch'
import { LoginLogsTable } from './components/login-logs-table'
import { OperationLogsTable } from './components/operation-logs-table'

export function SystemAuditLogsPage() {
  const { t } = useTranslation()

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
        </div>

        <Tabs defaultValue='operations' className='flex flex-1 flex-col'>
          <TabsList className='w-fit'>
            <TabsTrigger value='operations'>
              {t('system.auditLogs.tabs.operations')}
            </TabsTrigger>
            <TabsTrigger value='logins'>
              {t('system.auditLogs.tabs.logins')}
            </TabsTrigger>
          </TabsList>

          <TabsContent value='operations' className='mt-4 flex flex-1 flex-col'>
            <OperationLogsTable />
          </TabsContent>

          <TabsContent value='logins' className='mt-4 flex flex-1 flex-col'>
            <LoginLogsTable />
          </TabsContent>
        </Tabs>
      </Main>
    </>
  )
}
