import { createFileRoute } from '@tanstack/react-router'
import { SystemAnnouncementsPage } from '@/features/system/announcements'

export const Route = createFileRoute('/_authenticated/system/announcements')({
  component: SystemAnnouncementsPage,
})
