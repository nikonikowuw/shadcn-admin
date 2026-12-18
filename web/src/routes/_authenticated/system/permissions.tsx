import { createFileRoute } from '@tanstack/react-router'
import { SystemPermissionsPage } from '@/features/system/permissions'

export const Route = createFileRoute('/_authenticated/system/permissions')({
  component: SystemPermissionsPage,
})
