import { IconClick, IconWorld, type Icon } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { useLocation } from 'react-router'
import { pickText } from '../api/installedModules'
import { type MyAction, useMyActions } from '../api/moduleActions'
import { useSite } from '../api/public'
import { defaultMenu, orderItems, parseActionItem } from './bottomBar'
import { isSectionActive, useCabinetSections } from './sections'

/** Mantine's "sm" breakpoint: a sidebar from here up, a bottom bar below. */
export const WIDE = '(min-width: 48em)'
/** The bar's height without the phone's safe area. */
export const BOTTOM_BAR_HEIGHT = 64
/** One item of the resident navigation: a page, or a module action on the middle button. */
export interface NavItem {
  id: string
  icon: Icon
  label: string
  active: boolean
  to?: string
  action?: MyAction
}

/**
 * The resident navigation in the community's order: the cabinet's sections and the site, and the
 * module action the community put in the middle when this resident may use it. onSite: the site is
 * the current page.
 */
export function useResidentNav(onSite = false): { items: NavItem[]; centerId: string } {
  const { t, i18n } = useTranslation()
  const { pathname } = useLocation()
  const sections = useCabinetSections()
  const site = useSite()
  const menu = site.data?.mobileMenu ?? defaultMenu
  const wanted = parseActionItem(menu.center)
  const actions = useMyActions(wanted !== null)
  const items: NavItem[] = [
    ...sections.map((s) => ({ id: s.key, to: s.to, icon: s.icon, label: s.label ?? t(s.labelKey), active: !onSite && isSectionActive(s, pathname) })),
    { id: 'site', to: '/', icon: IconWorld, label: t('cabinet.nav.site'), active: onSite },
  ]
  const action = wanted && actions.data?.find((a) => a.module === wanted.module && a.name === wanted.name)
  if (action) items.push({ id: menu.center, icon: IconClick, label: pickText(action.label, i18n.language) || action.name, active: false, action })
  return { items: orderItems(items, [menu.center, ...menu.order]), centerId: menu.center }
}
