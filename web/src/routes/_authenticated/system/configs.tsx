import { useCallback } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { SystemConfigsPage } from '@/features/system/configs'
import {
  type ConfigsTab,
  configsSearchSchema,
} from '@/features/system/configs/config-meta'

export const Route = createFileRoute('/_authenticated/system/configs')({
  validateSearch: configsSearchSchema,
  component: SystemConfigsRoute,
})

function SystemConfigsRoute() {
  const { tab } = Route.useSearch()
  const navigate = Route.useNavigate()

  const handleTabChange = useCallback(
    (nextTab: ConfigsTab) => {
      if (tab === nextTab) return
      void navigate({
        search: nextTab === 'parameters' ? {} : { tab: nextTab },
        replace: true,
      })
    },
    [navigate, tab]
  )

  return <SystemConfigsPage initialTab={tab} onTabChange={handleTabChange} />
}
