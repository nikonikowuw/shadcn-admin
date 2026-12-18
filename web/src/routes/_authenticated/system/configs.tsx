import { createFileRoute } from '@tanstack/react-router'
import { SystemConfigsPage } from '@/features/system/configs'

export const Route = createFileRoute('/_authenticated/system/configs')({
  component: SystemConfigsPage,
})
