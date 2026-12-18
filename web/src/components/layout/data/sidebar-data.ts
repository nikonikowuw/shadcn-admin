import {
  Command,
  KeyRound,
  LayoutDashboard,
  Palette,
  Settings,
  UserCog,
} from 'lucide-react'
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
      logo: Command,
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
