import type { ReactNode } from 'react'
import { LanguageSwitch } from '@/components/language-switch'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { ThemeSwitch } from '@/components/theme-switch'
import { NotificationBell } from '@/features/notifications/components/notification-bell'

type HeaderActionsProps = {
  extra?: ReactNode
}

/**
 * Shared right-aligned header toolbar across all authenticated pages.
 */
export function HeaderActions({ extra }: HeaderActionsProps) {
  return (
    <div className='ms-auto flex items-center space-x-4'>
      <NotificationBell />
      <LanguageSwitch />
      <ThemeSwitch />
      {extra}
      <ProfileDropdown />
    </div>
  )
}
