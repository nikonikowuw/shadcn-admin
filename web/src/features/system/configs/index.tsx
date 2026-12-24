import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Header } from '@/components/layout/header'
import { HeaderActions } from '@/components/layout/header-actions'
import { Main } from '@/components/layout/main'
import { Search } from '@/components/search'
import { usePermission } from '@/components/use-permission'
import { ForbiddenError } from '@/features/errors/forbidden'
import { type SysConfigItem, sysconfigApi } from '../sysconfig-api'
import { AuthOAuthSettings } from './components/auth-oauth-settings'
import { BrandingSettings } from './components/branding-settings'
import { PolicySettings } from './components/policy-settings'
import { type ConfigsTab } from './config-meta'

const EMPTY_CONFIGS: SysConfigItem[] = []

interface SystemConfigsPageProps {
  initialTab?: ConfigsTab
  onTabChange?: (tab: ConfigsTab) => void
}

export function SystemConfigsPage({
  initialTab,
  onTabChange,
}: SystemConfigsPageProps = {}) {
  const { t } = useTranslation()
  const canRead = usePermission('config:read')

  const [localTab, setLocalTab] = useState<ConfigsTab>(initialTab ?? 'branding')
  const activeTab = initialTab ?? localTab

  const [visitedTabs, setVisitedTabs] = useState<Set<ConfigsTab>>(
    () => new Set([initialTab ?? 'branding'])
  )

  const handleTabChange = (val: string) => {
    const next = val as ConfigsTab
    setLocalTab(next)
    setVisitedTabs((prev) => {
      if (prev.has(next)) return prev
      const copy = new Set(prev)
      copy.add(next)
      return copy
    })
    onTabChange?.(next)
  }

  const isTabMounted = (tab: ConfigsTab) =>
    activeTab === tab || visitedTabs.has(tab)

  const configsQuery = useQuery({
    queryKey: ['system-configs', 'list'],
    queryFn: () => sysconfigApi.listConfigs(),
    enabled: canRead,
  })

  const items = configsQuery.data ?? EMPTY_CONFIGS
  const retryConfigs = () => {
    void configsQuery.refetch()
  }

  if (!canRead) {
    return <ForbiddenError />
  }

  return (
    <>
      <Header fixed>
        <Search />
        <HeaderActions />
      </Header>

      <Main className='flex flex-1 flex-col gap-4 sm:gap-6'>
        <div>
          <h2 className='text-2xl font-bold tracking-tight'>
            {t('system.configs.title')}
          </h2>
          <p className='text-muted-foreground'>
            {t('system.configs.description')}
          </p>
        </div>

        <Tabs
          value={activeTab}
          onValueChange={handleTabChange}
          className='flex flex-1 flex-col gap-4'
        >
          <TabsList className='max-w-full justify-start overflow-x-auto'>
            <TabsTrigger value='branding'>
              {t('system.configs.tabs.branding')}
            </TabsTrigger>
            <TabsTrigger value='policies'>
              {t('system.configs.tabs.policies')}
            </TabsTrigger>
            <TabsTrigger value='auth'>
              {t('system.configs.tabs.auth')}
            </TabsTrigger>
          </TabsList>

          {/* 首次访问后保留挂载以维持未保存草稿状态；未访问标签页延迟挂载避免无谓请求与隐藏弹窗节点 */}
          <TabsContent
            value='branding'
            forceMount
            hidden={activeTab !== 'branding'}
            className='data-[state=inactive]:hidden'
          >
            {isTabMounted('branding') && (
              <BrandingSettings
                configs={items}
                configsLoading={configsQuery.isLoading}
                configsError={configsQuery.isError}
                onRetryConfigs={retryConfigs}
              />
            )}
          </TabsContent>

          <TabsContent
            value='policies'
            forceMount
            hidden={activeTab !== 'policies'}
            className='data-[state=inactive]:hidden'
          >
            {isTabMounted('policies') && (
              <PolicySettings
                configs={items}
                configsLoading={configsQuery.isLoading}
                configsError={configsQuery.isError}
                onRetryConfigs={retryConfigs}
              />
            )}
          </TabsContent>

          <TabsContent
            value='auth'
            forceMount
            hidden={activeTab !== 'auth'}
            className='data-[state=inactive]:hidden'
          >
            {isTabMounted('auth') && (
              <AuthOAuthSettings
                configs={items}
                configsLoading={configsQuery.isLoading}
                configsError={configsQuery.isError}
                onRetryConfigs={retryConfigs}
                queryEnabled={activeTab === 'auth'}
              />
            )}
          </TabsContent>
        </Tabs>
      </Main>
    </>
  )
}
