import {
  Command,
  LayoutDashboard,
  Package,
  Palette,
  Settings,
  UserCog,
  Wrench,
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
        {
          title: 'nav.items',
          url: '/items',
          icon: Package,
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
              title: 'nav.account',
              url: '/settings/account',
              icon: Wrench,
            },
            {
              title: 'nav.appearance',
              url: '/settings/appearance',
              icon: Palette,
            },
          ],
        },
      ],
    },
  ],
}
