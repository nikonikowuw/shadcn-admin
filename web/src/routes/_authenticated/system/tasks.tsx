import { createFileRoute } from '@tanstack/react-router'
import { SystemTasksPage } from '@/features/system/tasks'

export const Route = createFileRoute('/_authenticated/system/tasks')({
  component: SystemTasksPage,
})
