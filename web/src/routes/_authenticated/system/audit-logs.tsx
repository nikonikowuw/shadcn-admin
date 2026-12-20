import { useCallback } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { SystemAuditLogsPage } from '@/features/system/audit-logs'
import {
  type AuditLogsSearchParams,
  auditLogsSearchSchema,
} from '@/features/system/audit-logs/audit-log-meta'

function stableSearchKey(params: AuditLogsSearchParams): string {
  const sorted = Object.keys(params)
    .sort()
    .reduce<Record<string, unknown>>((acc, key) => {
      const value = params[key as keyof AuditLogsSearchParams]
      if (value !== undefined) acc[key] = value
      return acc
    }, {})
  return JSON.stringify(sorted)
}

export const Route = createFileRoute('/_authenticated/system/audit-logs')({
  validateSearch: auditLogsSearchSchema,
  component: AuditLogsRoute,
})

// eslint-disable-next-line react-refresh/only-export-components -- TanStack Router binds this route-local component to the exported route.
function AuditLogsRoute() {
  const search = Route.useSearch()
  const navigate = Route.useNavigate()

  const handleSearchChange = useCallback(
    (next: AuditLogsSearchParams) => {
      if (stableSearchKey(search) === stableSearchKey(next)) return
      void navigate({
        search: next,
        replace: true,
      })
    },
    [navigate, search]
  )

  return (
    <SystemAuditLogsPage
      initialSearch={search}
      onSearchChange={handleSearchChange}
    />
  )
}
