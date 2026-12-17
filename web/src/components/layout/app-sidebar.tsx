import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/stores/auth-store'
import { useLayout } from '@/context/layout-provider'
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

export function AppSidebar() {
  const { t } = useTranslation()
  const { collapsible, variant } = useLayout()
  const user = useAuthStore((state) => state.auth.user)

  const currentUser = {
    name: user?.display_name || user?.email || sidebarData.user.name,
    email: user?.email || sidebarData.user.email,
    avatar: '',
  }

  const localizedTeams = sidebarData.teams.map((team, idx) =>
    idx === 0
      ? { ...team, name: t('app.name'), plan: t('app.workspace') }
      : team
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
      </SidebarContent>
      <SidebarFooter>
        <SidebarSponsors />
        <NavUser user={currentUser} />
      </SidebarFooter>
      <SidebarRail />
    </Sidebar>
  )
}
