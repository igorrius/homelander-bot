import { IconBell, IconBellRinging, IconBuildingBank, IconBuildingCommunity, IconBuildingWarehouse, IconCar, IconPaw, IconChartBar, IconChartLine, IconDatabase, IconDatabaseExport, IconFileCertificate, IconFileText, IconFolders, IconGavel, IconHammer, IconHistory, IconInbox, IconKey, IconLanguage, IconLayoutDashboard, IconMessages, IconNews, IconPuzzle, IconRobot, IconShieldLock, IconSignature, IconTags, IconTicket, IconTool, IconUserShield, IconUsers, IconWorld, type Icon } from '@tabler/icons-react'
import { pickText } from '../../api/installedModules'
import type { MyPage } from '../../api/modulePages'
import type { Summary } from '../../api/types'
import { menuPages, pageIcon, pagePath } from '../../components/modulePage/pageKit'

/** A summary counter shown as a badge next to an item. */
type BadgeKey = keyof Pick<Summary, 'pendingApplications' | 'newChats' | 'pendingProperty' | 'pendingProposals' | 'agentSiteDrafts' | 'agentPageDrafts' | 'openAppeals' | 'pendingContributions' | 'pausedModules' | 'waitingRequests' | 'signaturesToConfirm'>

export interface AdminNavItem {
  to: string
  icon: Icon
  /** Locale key of the item's name. */
  label: string
  /** The name itself, for a module's page (its manifest's title): used instead of label. */
  text?: string
  /** Locale key of the one-line description on the Settings page. */
  description?: string
  badge?: BadgeKey
  /** Shown only while this built-in module is on. */
  module?: string
  /** Active only on this exact path, not on the paths below it. */
  exact?: boolean
  /** Another path prefix that belongs to this item (a version preview belongs to Site). */
  also?: string | string[]
  /** A page outside the app (the metrics dashboard), opened in a new tab. */
  external?: boolean
  /** The number a module set on its page's item (pages.badge). */
  count?: number
  /** The module a page comes from, for staff to tell it apart from the panel's own items. */
  fromModule?: { code: string; name: string; version?: string }
}

export interface AdminNavGroup {
  /** Locale key of the group's heading; none for the first, unnamed group. */
  label?: string
  /** Folded until opened: the system's own groups, which are opened rarely. */
  folded?: boolean
  items: AdminNavItem[]
}

/**
 * The side menu: first the day-to-day work, grouped by task, then the system's own groups, folded
 * by default. Each page needs its permission (lib/permissions.ts pagePermission). The order inside a group is fixed, so a module switched on takes its own
 * place instead of landing at the end.
 */
export const workGroups: AdminNavGroup[] = [
  { items: [{ to: '/admin', icon: IconLayoutDashboard, label: 'admin.nav.overview', exact: true }] },
  {
    label: 'admin.navGroup.residents',
    items: [
      { to: '/admin/applications', icon: IconInbox, label: 'admin.nav.applications', badge: 'pendingApplications' },
      { to: '/admin/users', icon: IconUsers, label: 'admin.nav.users' },
      { to: '/admin/guests', icon: IconTicket, label: 'admin.nav.guests', module: 'guestpasses' },
      { to: '/admin/roles', icon: IconUserShield, label: 'admin.nav.roles' },
      { to: '/admin/property', icon: IconFileCertificate, label: 'admin.nav.property', badge: 'pendingProperty', module: 'property' },
    ],
  },
  {
    label: 'admin.navGroup.buildings',
    items: [
      { to: '/admin/houses', icon: IconBuildingCommunity, label: 'admin.nav.houses' },
      { to: '/admin/stock', icon: IconBuildingWarehouse, label: 'admin.nav.stock', also: '/admin/premises' },
    ],
  },
  {
    label: 'admin.navGroup.communication',
    items: [
      { to: '/admin/chats', icon: IconMessages, label: 'admin.nav.chats', badge: 'newChats' },
      { to: '/admin/modules/feed', icon: IconNews, label: 'admin.nav.feed', module: 'feed' },
      { to: '/admin/modules/polls', icon: IconChartBar, label: 'admin.nav.polls', module: 'polls', also: '/admin/modules/questionnaires' },
      { to: '/admin/modules/pages', icon: IconFileText, label: 'admin.nav.simplePages', badge: 'agentPageDrafts', module: 'pages' },
    ],
  },
  {
    label: 'admin.navGroup.affairs',
    items: [
      { to: '/admin/requests', icon: IconTool, label: 'admin.nav.requests', badge: 'waitingRequests', module: 'requests' },
      { to: '/admin/modules/projects', icon: IconHammer, label: 'admin.nav.projects', badge: 'pendingContributions', module: 'projects' },
      { to: '/admin/modules/penalties', icon: IconGavel, label: 'admin.nav.penalties', badge: 'openAppeals', module: 'penalties' },
      { to: '/admin/modules/vehicles', icon: IconCar, label: 'admin.nav.vehicles', module: 'vehicles' },
      { to: '/admin/modules/pets', icon: IconPaw, label: 'admin.nav.pets', module: 'pets' },
      { to: '/admin/modules/doorbell', icon: IconBellRinging, label: 'admin.nav.doorbell', module: 'doorbell' },
      { to: '/admin/signatures', icon: IconSignature, label: 'admin.nav.signatures', badge: 'signaturesToConfirm', module: 'signatures' },
      { to: '/admin/meetings', icon: IconBuildingBank, label: 'admin.nav.meetings', module: 'meetings' },
      { to: '/admin/documents', icon: IconFolders, label: 'admin.nav.documents', module: 'documents' },
    ],
  },
]

/** The system's own groups, at the end of the menu (each page shown to whoever its permission opens it for). */
export const systemGroups: AdminNavGroup[] = [
  {
    label: 'admin.navGroup.community',
    folded: true,
    items: [
      { to: '/admin/site', icon: IconWorld, label: 'admin.nav.site', description: 'admin.navAbout.site', badge: 'agentSiteDrafts', also: '/admin/pages' },
      { to: '/admin/languages', icon: IconLanguage, label: 'admin.nav.languages', description: 'admin.navAbout.languages' },
      { to: '/admin/statuses', icon: IconTags, label: 'admin.nav.statuses', description: 'admin.navAbout.statuses' },
      { to: '/admin/notifications', icon: IconBell, label: 'admin.nav.notifications', description: 'admin.navAbout.notifications' },
    ],
  },
  {
    label: 'admin.navGroup.integrations',
    folded: true,
    items: [
      { to: '/admin/modules', icon: IconPuzzle, label: 'admin.nav.modules', description: 'admin.navAbout.modules', badge: 'pausedModules', exact: true, also: ['/admin/modules/installed', '/admin/modules/map', '/admin/modules/trace'] },
      { to: '/admin/proposals', icon: IconRobot, label: 'admin.nav.proposals', description: 'admin.navAbout.proposals', badge: 'pendingProposals' },
      { to: '/admin/service-accounts', icon: IconKey, label: 'admin.nav.serviceAccounts', description: 'admin.navAbout.serviceAccounts' },
      { to: '/admin/data', icon: IconDatabase, label: 'admin.nav.data', description: 'admin.navAbout.data' },
    ],
  },
  {
    label: 'admin.navGroup.maintenance',
    folded: true,
    items: [
      { to: '/admin/privacy', icon: IconShieldLock, label: 'admin.nav.privacy', description: 'admin.navAbout.privacy' },
      { to: '/admin/backups', icon: IconDatabaseExport, label: 'admin.nav.backups', description: 'admin.navAbout.backups' },
      { to: '/admin/audit', icon: IconHistory, label: 'admin.nav.audit', description: 'admin.navAbout.audit' },
      { to: '/api/v1/admin/metrics/', icon: IconChartLine, label: 'admin.nav.metrics', description: 'admin.navAbout.metrics', external: true },
    ],
  },
]

/** Whether an item is the current page. */
export function isActive(it: AdminNavItem, pathname: string): boolean {
  if (it.external) return false
  const under = (base: string) => pathname === base || pathname.startsWith(base + '/')
  if ([it.also ?? []].flat().some(under)) return true
  return it.exact ? pathname === it.to : under(it.to)
}

/** The counter of an item, 0 when nothing waits. */
export function badgeOf(it: AdminNavItem, summary: Summary | undefined): number {
  return it.count ?? ((it.badge && summary?.[it.badge]) || 0)
}

/**
 * The work groups with the module pages the person may open in the panel (GET /me/pages): each after the built-in
 * items of the group its manifest names. The server checked the permission; the page checks it again when opened.
 */
export function withModulePages(groups: AdminNavGroup[], pages: readonly MyPage[] | undefined, lang: string): AdminNavGroup[] {
  const admin = menuPages(pages ?? [], 'admin')
  if (admin.length === 0) return groups
  return groups.map((g) => {
    const mine = admin.filter((p) => g.label === `admin.navGroup.${p.adminGroup || 'affairs'}`)
    if (mine.length === 0) return g
    return {
      ...g,
      items: [...g.items, ...mine.map((p) => ({
        to: pagePath('admin', p.module, p.name), icon: pageIcon(p.icon, p.iconNodes), label: '', text: pickText(p.title, lang) || p.name,
        count: p.badge ?? 0,
        fromModule: { code: p.module, name: pickText(p.moduleName, lang) || p.module, version: p.moduleVersion },
      }))],
    }
  })
}
