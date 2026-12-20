import { createFileRoute } from '@tanstack/react-router'
import { SystemDictsPage } from '@/features/system/dicts'

export const Route = createFileRoute('/_authenticated/system/dicts/')({
  component: SystemDictsPage,
})
