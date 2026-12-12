import { IconCar, IconChartBar, IconClipboardList, IconHammer, IconNews, IconPuzzle, IconUserCircle, type Icon } from '@tabler/icons-react'
import { useMyModules } from '../api/modules'
import type { CabinetModule } from '../api/types'

/** One entry of the cabinet navigation (sidebar on wide screens, bottom bar on phones). */
export interface CabinetSection {
  /** The item's id in the community's bottom bar layout: "cabinet", or the module's code. */
  key: string
  to: string
  icon: Icon
  /** Translation key of the label. */
  labelKey: string
  /** Active only on this exact path, not on the paths below it. */
  exact?: boolean
}

/** Sections every cabinet has, in order. */
export const baseSections: readonly CabinetSection[] = [
  { key: 'cabinet', to: '/my', icon: IconUserCircle, labelKey: 'cabinet.nav.home', exact: true },
]

/** Icons the API names for module sections; an unknown name gets the generic module icon. */
const moduleIcons: Record<string, Icon> = {
  news: IconNews,
  poll: IconChartBar,
  form: IconClipboardList,
  project: IconHammer,
  car: IconCar,
}

/**
 * The cabinet navigation for the signed-in user: the base sections, then the
 * sections of the modules an admin turned on (GET /api/v1/modules). While that
 * list loads or fails, only the base sections.
 */
export function useCabinetSections(): readonly CabinetSection[] {
  const modules = useMyModules()
  if (!modules.data) return baseSections
  return [...baseSections, ...moduleSections(modules.data)]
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
