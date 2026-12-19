import { createFileRoute } from '@tanstack/react-router'
import { SystemFilesPage } from '@/features/system/files'

export const Route = createFileRoute('/_authenticated/system/files')({
  component: SystemFilesPage,
})
