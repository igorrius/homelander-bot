import {
  IconAlertTriangle, IconBell, IconBolt, IconBox, IconBuilding, IconCalendar, IconCar, IconChartBar, IconCheck, IconCheckbox,
  IconClipboard, IconClock, IconCoin, IconDroplet, IconFileText, IconFlame, IconGavel, IconHeart, IconHome, IconInfoCircle,
  IconKey, IconList, IconMap, IconMessage, IconPuzzle, IconSettings, IconShield, IconStar, IconTool, IconUser, IconUsers,
  createReactComponent, type Icon, type IconNode,
} from '@tabler/icons-react'
import type { TFunction } from 'i18next'
import type { MyPage, Tone } from '../../api/modulePages'

/** The icons a module page may name (domain.PageIcons); an unknown or missing name gets the generic module icon. */
const pageIcons: Record<string, Icon> = {
  gavel: IconGavel, vote: IconCheckbox, file: IconFileText, list: IconList, calendar: IconCalendar, chart: IconChartBar,
  users: IconUsers, user: IconUser, home: IconHome, building: IconBuilding, key: IconKey, car: IconCar, tool: IconTool,
  bolt: IconBolt, droplet: IconDroplet, flame: IconFlame, bell: IconBell, message: IconMessage, clipboard: IconClipboard,
  check: IconCheck, alert: IconAlertTriangle, info: IconInfoCircle, settings: IconSettings, star: IconStar, heart: IconHeart,
  money: IconCoin, box: IconBox, map: IconMap, clock: IconClock, shield: IconShield,
}

const drawn = new Map<string, Icon>()

/**
 * The icon a page or a menu names. The server sends the drawing (SVG nodes) of any icon of the whole Tabler outline
 * set; without it, the few icons the app bundles are used, and an unknown name gets the generic module icon.
 */
export function pageIcon(name?: string, nodes?: unknown): Icon {
  if (name && Array.isArray(nodes) && nodes.length > 0) {
    let c = drawn.get(name)
    if (!c) {
      c = createReactComponent('outline', name, `Page${name}`, nodes as IconNode) as Icon
      drawn.set(name, c)
    }
    return c
  }
  return (name && pageIcons[name]) || IconPuzzle
}

/** The address of a module page on a surface. */
export function pagePath(base: 'admin' | 'cabinet', module: string, page: string, arg = ''): string {
  const root = base === 'admin' ? '/admin/m' : '/my/m'
  const q = arg ? `?arg=${encodeURIComponent(arg)}` : ''
  return `${root}/${encodeURIComponent(module)}/${encodeURIComponent(page)}${q}`
}

/** A tone as a Mantine colour; default and none are the theme's. */
export function toneColor(t?: Tone): string | undefined {
  switch (t) {
    case 'info': return 'blue'
    case 'success': return 'teal'
    case 'warning': return 'yellow'
    case 'danger': return 'red'
    case 'muted': return 'gray'
  }
  return undefined
}

/**
 * The errors of a form's answer by field: a core reason code is translated, a module's own words are kept. An error
 * of a list's row ("members.0.name") is shown at the list.
 */
export function formErrors(t: TFunction, errors: Record<string, string> | undefined): Record<string, string> {
  const out: Record<string, string> = {}
  for (const [k, v] of Object.entries(errors ?? {})) {
    const field = k.split('.')[0]
    if (out[field]) continue
    out[field] = /^[a-z_]+$/.test(v) ? t(`validation.${v}`, { defaultValue: t('validation.invalid') }) : v
  }
  return out
}


/**
 * The pages a menu of a surface lists: a sub-page is left out while its parent is listed there too (it opens from the
 * parent, and its crumbs lead back); one whose parent the person can't open stands on its own.
 */
export function menuPages(pages: readonly MyPage[], surface: 'admin' | 'cabinet'): MyPage[] {
  const on = pages.filter((p) => p.surfaces.includes(surface))
  return on.filter((p) => !p.parent || !on.some((q) => q.module === p.module && q.name === p.parent))
}
