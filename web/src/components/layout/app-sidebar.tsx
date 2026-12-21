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
import { TeamSwitcher } from './team-switcher'
import type { NavItem } from './types'

function menuNodeTitle(
  node: Pick<MenuNode, 'code' | 'name'>,
  t: (key: string, opts: { defaultValue: string }) => string
): string {
  return t(`system.menu.${node.code.replace(/:/g, '_')}`, {
    defaultValue: node.name,
  })
}

function mapMenuNodes(
  nodes: MenuNode[],
  t: (key: string, opts: { defaultValue: string }) => string
): NavItem[] {
  return nodes.map((node) => {
    const icon = MENU_ICON_MAP[node.icon] ?? Settings
    const title = menuNodeTitle(node, t)
    if (node.children && node.children.length > 0) {
      return {
        title,
        icon,
        items: node.children.map((child) => ({
          title: menuNodeTitle(child, t),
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

  // Personal settings already live in NavUser and ProfileDropdown (plus CommandMenu).
  const staticGroups = sidebarData.navGroups.filter(
    (group) => group.title !== 'nav.other'
  )
  const menus = user?.menus ?? []
  // Flatten a lone parent menu node so users do not click through a redundant wrapper.
  // Each root menu node from the RBAC permission tree renders as its own collapsible group
  // so renaming, sorting, and reparenting in /system/permissions is the single source of truth.
  const branchRoots = menus.filter(
    (node) => node.children && node.children.length > 0
  )
  const leafRoots = menus.filter(
    (node) => !node.children || node.children.length === 0
  )

  return (
    <Sidebar collapsible={collapsible} variant={variant}>
      <SidebarHeader>
        <TeamSwitcher name={siteName} />
      </SidebarHeader>
      <SidebarContent>
        {staticGroups.map((props) => (
          <NavGroup key={props.title} {...props} />
        ))}
        {branchRoots.map((root) => (
          <NavGroup
            key={root.id}
            title={menuNodeTitle(root, t)}
            items={mapMenuNodes(root.children, t)}
            collapsible
            storageKey={`tianshu.sidebar.group.${root.code}`}
          />
        ))}
        {leafRoots.length > 0 && (
          <NavGroup
            title={t('system.menu.group')}
            items={mapMenuNodes(leafRoots, t)}
            collapsible
            storageKey='tianshu.sidebar.group.default'
          />
        )}
      </SidebarContent>
      <SidebarFooter>
        <NavUser user={currentUser} />
      </SidebarFooter>
      <SidebarRail />
    </Sidebar>
  )
}
