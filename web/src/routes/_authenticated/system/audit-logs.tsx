import { createFileRoute } from '@tanstack/react-router'
import { SystemAuditLogsPage } from '@/features/system/audit-logs'

export const Route = createFileRoute('/_authenticated/system/audit-logs')({
  component: SystemAuditLogsPage,
})
