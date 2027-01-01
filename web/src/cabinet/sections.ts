import { IconBell, IconBuildingBank, IconCar, IconChartBar, IconClipboardList, IconFolders, IconHammer, IconNews, IconPaw, IconPuzzle, IconSignature, IconTicket, IconTool, IconUserCircle, type Icon } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { pickText } from '../api/installedModules'
import { type MyPage, useMyPages } from '../api/modulePages'
import { useMyGuestPasses } from '../api/guestPasses'
import { useMyModules } from '../api/modules'
import { menuPages, pageIcon, pagePath } from '../components/modulePage/pageKit'
import type { CabinetModule } from '../api/types'

/** One entry of the cabinet navigation (sidebar on wide screens, bottom bar on phones). */
export interface CabinetSection {
  /** The item's id in the community's bottom bar layout: "cabinet", or the module's code. */
  key: string
  to: string
  icon: Icon
  /** Translation key of the label. */
  labelKey: string
  /** The label itself (a module page's title): used instead of labelKey. */
  label?: string
  /** Active only on this exact path, not on the paths below it. */
  exact?: boolean
}

/** Sections every cabinet has, in order. */
export const baseSections: readonly CabinetSection[] = [
  { key: 'cabinet', to: '/my', icon: IconUserCircle, labelKey: 'cabinet.nav.home', exact: true },
]

/** Guest passes: shown to whoever may issue one or has issued some (GET /me/guest-passes). */
const guestsSection: CabinetSection = { key: 'guests', to: '/my/guests', icon: IconTicket, labelKey: 'cabinet.nav.guests' }

/** Icons the API names for module sections; an unknown name gets the generic module icon. */
const moduleIcons: Record<string, Icon> = {
  news: IconNews,
  poll: IconChartBar,
  form: IconClipboardList,
  project: IconHammer,
  car: IconCar,
  paw: IconPaw,
  bell: IconBell,
  requests: IconTool,
  signatures: IconSignature,
  ballot: IconBuildingBank,
  documents: IconFolders,
}

/**
 * The cabinet navigation for the signed-in user: the base sections, then the
 * sections of the modules an admin turned on (GET /api/v1/modules) and guest passes. While that
 * list loads or fails, only the base sections.
 */
export function useCabinetSections(): readonly CabinetSection[] {
  const modules = useMyModules()
  const pages = useMyPages()
  const guests = useMyGuestPasses().data
  const { i18n } = useTranslation()
  if (!modules.data) return baseSections
  const mayIssue = !!guests && guests.types.length + guests.passes.length > 0
  return [...baseSections, ...moduleSections(modules.data), ...(mayIssue ? [guestsSection] : []), ...pageSections(pages.data ?? [], i18n.language)]
}

/**
 * The cabinet pages of model-built modules the person may open (GET /me/pages). Their key, page:<module>:<page>, is
 * the id the community may put in the phone bottom bar.
 */
export function pageSections(pages: readonly MyPage[], lang: string): CabinetSection[] {
  return menuPages(pages, 'cabinet').map((p) => ({
    key: `page:${p.module}:${p.name}`, to: pagePath('cabinet', p.module, p.name), icon: pageIcon(p.icon, p.iconNodes), labelKey: '',
    label: pickText(p.title, lang) || p.name,
  }))
}

/** The cabinet sections of the modules turned on. */
export function moduleSections(modules: readonly CabinetModule[]): CabinetSection[] {
  return modules.flatMap((m) =>
    // Only cabinet pages belong in the cabinet navigation.
    m.nav.filter((n) => n.path.startsWith('/my/')).map((n) => ({ key: n.key === m.code ? m.code : `${m.code}.${n.key}`, to: n.path, icon: moduleIcons[n.icon] ?? IconPuzzle, labelKey: n.labelKey })),
  )
}

/** Whether a section is the current page. */
export function isSectionActive(s: CabinetSection, pathname: string): boolean {
  return s.exact ? pathname === s.to || pathname === s.to + '/' : pathname === s.to || pathname.startsWith(s.to + '/')
}
