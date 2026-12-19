import { Settings } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/stores/auth-store'
import type { MenuNode } from '@/lib/api-client'
import { MENU_ICON_MAP } from '@/lib/menu-icons'
import { useLayout } from '@/context/layout-provider'
import { usePublicConfigs } from '@/hooks/use-public-configs'
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarHeader,
  SidebarRail,
} from '@/components/ui/sidebar'
import { sidebarData } from './data/sidebar-data'
import { NavGroup } from './nav-group'
import { NavUser } from './nav-user'
import { SidebarSponsors } from './sidebar-sponsors'
import { TeamSwitcher } from './team-switcher'
import type { NavItem } from './types'

function mapMenuNodes(
  nodes: MenuNode[],
  t: (key: string, opts: { defaultValue: string }) => string
): NavItem[] {
  return nodes.map((node) => {
    const icon = MENU_ICON_MAP[node.icon] ?? Settings
    const codeKey = node.code.replace(/:/g, '_')
    const title = t(`system.menu.${codeKey}`, { defaultValue: node.name })
    if (node.children && node.children.length > 0) {
      return {
        title,
        icon,
        items: node.children.map((child) => ({
          title: t(`system.menu.${child.code.replace(/:/g, '_')}`, {
            defaultValue: child.name,
          }),
          url: child.path as NavItem['url'],
          icon: MENU_ICON_MAP[child.icon] ?? Settings,
        })),
      }
    }
    return {
      title,
      url: node.path as NavItem['url'],
      icon,
    }
  })
}

export function AppSidebar() {
  const { t } = useTranslation()
  const { collapsible, variant } = useLayout()
  const user = useAuthStore((state) => state.auth.user)
  const { siteName } = usePublicConfigs()

  const currentUser = {
    name: user?.display_name || user?.email || sidebarData.user.name,
    email: user?.email || sidebarData.user.email,
    avatar: user?.avatar_url || '',
  }

  const localizedTeams = sidebarData.teams.map((team, idx) =>
    idx === 0 ? { ...team, name: siteName, plan: t('app.workspace') } : team
  )

  return (
    <Sidebar collapsible={collapsible} variant={variant}>
      <SidebarHeader>
        <TeamSwitcher teams={localizedTeams} />
      </SidebarHeader>
      <SidebarContent>
        {sidebarData.navGroups.map((props) => (
          <NavGroup key={props.title} {...props} />
        ))}
        {user?.menus && user.menus.length > 0 && (
          <NavGroup
            title={t('system.menu.group')}
            items={mapMenuNodes(user.menus, t)}
          />
        )}
      </SidebarContent>
      <SidebarFooter>
        <SidebarSponsors />
        <NavUser user={currentUser} />
      </SidebarFooter>
      <SidebarRail />
    </Sidebar>
  )
}
