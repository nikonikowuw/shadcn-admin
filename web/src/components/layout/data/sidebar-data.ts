import {
  KeyRound,
  LayoutDashboard,
  MonitorSmartphone,
  Palette,
  Settings,
  UserCog,
} from 'lucide-react'
import { Logo } from '@/assets/logo'
import { type SidebarData } from '../types'

export const sidebarData: SidebarData = {
  user: {
    name: 'Tianshu User',
    email: 'user@tianshu.local',
    avatar: '/avatars/shadcn.jpg',
  },
  teams: [
    {
      name: 'Tianshu',
      logo: Logo,
      plan: 'Workspace',
    },
  ],
  navGroups: [
    {
      title: 'nav.general',
      items: [
        {
          title: 'nav.dashboard',
          url: '/',
          icon: LayoutDashboard,
        },
      ],
    },
    {
      title: 'nav.other',
      items: [
        {
          title: 'nav.settings',
          icon: Settings,
          items: [
            {
              title: 'nav.profile',
              url: '/settings',
              icon: UserCog,
            },
            {
              title: 'nav.appearance',
              url: '/settings/appearance',
              icon: Palette,
            },
            {
              title: 'settings.sessions.navTitle',
              url: '/settings/sessions',
              icon: MonitorSmartphone,
            },
            {
              title: 'settings.apiKeys.navTitle',
              url: '/settings/api-keys',
              icon: KeyRound,
            },
          ],
        },
      ],
    },
  ],
}
