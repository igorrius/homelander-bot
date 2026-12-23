import type { MouseEvent } from 'react'
import { type NavigateFunction, useLocation, useNavigate } from 'react-router'
import { isStandalone } from './pwa'

/*
 * The phone's back button in the app, one rule for the site, the cabinet and the admin panel:
 *
 *   a page inside a section → its section → the area's main page → (for the panel) where it was
 *   opened from → the community's main page → out of the app.
 *
 * A link of a menu (the bottom bar, the panel's side menu, "Cabinet" and "Site" in the account menu)
 * is a tab, not a step: it never piles up on what was open before. Links inside pages stay ordinary
 * steps. To keep to the rule wherever the person has wandered, a tab looks at the browser's own list
 * of entries (the Navigation API) and goes back to the place it belongs to, instead of guessing from
 * the last step. That list survives a reload and Android restoring the app.
 */

/** What opening a tab does to the history. at: the index of the entry to go back to first. */
export type Step = { kind: 'push' } | { kind: 'replace'; at: number } | { kind: 'back'; at: number }

/** The part of the app an address belongs to. */
function area(path: string): 'admin' | 'cabinet' | 'site' {
  if (path === '/admin' || path.startsWith('/admin/')) return 'admin'
  if (path === '/my' || path.startsWith('/my/')) return 'cabinet'
  return 'site'
}

/** The first entry of the unbroken run of entries of current's area that ends at current. */
function runStart(paths: readonly string[], current: number): number {
  let i = current
  while (i > 0 && area(paths[i - 1]) === area(paths[current])) i--
  return i
}

/**
 * How to open the tab `to` whose main page is `home`: the entries end up as [… home, to], or [… home]
 * for the main page itself. paths are the pathnames of the entries, current the index of the one on
 * screen. The panel's main page counts only within the current visit to the panel.
 */
export function planTab(paths: readonly string[], current: number, to: string, home: string): Step {
  const start = runStart(paths, current)
  const from = area(home) === 'admin' ? start : 0
  const at = paths.lastIndexOf(home, current)
  const base = at >= from ? at : -1
  if (to === home) {
    if (base < 0) return { kind: 'replace', at: start }
    return base === current ? { kind: 'replace', at: current } : { kind: 'back', at: base }
  }
  if (base === current) return { kind: 'push' }
  // Without the main page underneath (the app was opened on a deep link) the tab takes the place of
  // the whole visit to this area.
  const place = base >= 0 ? base + 1 : start
  return place < current && paths[place] === to ? { kind: 'back', at: place } : { kind: 'replace', at: place }
}

const pathOf = (to: string) => to.replace(/[?#].*$/, '')

/** The browser's entries; null in a browser without the Navigation API. */
function entries(): { list: NavigationHistoryEntry[]; current: number } | null {
  const nav = typeof window === 'undefined' ? undefined : (window.navigation as Navigation | undefined)
  const current = nav?.currentEntry?.index ?? -1
  return nav && current >= 0 ? { list: nav.entries(), current } : null
}

const pathnames = (list: NavigationHistoryEntry[]) => list.map((e) => (e.url ? new URL(e.url).pathname : ''))

function traverse(entry: NavigationHistoryEntry, failed: () => void) {
  const { committed, finished } = window.navigation.traverseTo(entry.key)
  committed?.catch(failed)
  finished?.catch(() => {})
}

/** Opens `to` as a tab whose main page is `home` (see planTab). */
export function openTab(navigate: NavigateFunction, here: string, to: string, home: string) {
  const e = entries()
  if (!e) {
    // No list to look at: a section from the main page is a step, anything else takes the page's place.
    void navigate(to, { replace: here !== home || pathOf(to) === here })
    return
  }
  const step = planTab(pathnames(e.list), e.current, pathOf(to), home)
  if (step.kind === 'push') {
    void navigate(to)
    return
  }
  const target = e.list[step.at]
  if (step.kind === 'back') {
    // The same page asked for with its own query (a tab of a section) still gets it.
    if (to === pathOf(to)) {
      traverse(target, () => void navigate(to, { replace: true }))
      return
    }
  }
  // An entry of an earlier page load cannot be changed from here.
  if (step.at === e.current || !target.sameDocument) {
    void navigate(to, { replace: true })
    return
  }
  // Within the browser's popstate, after the router's own listener: the page gone back to and the one
  // opened in its place are one update, so the first is never seen.
  const put = () => void navigate(to, { replace: true })
  window.addEventListener('popstate', put, { once: true })
  traverse(target, () => {
    window.removeEventListener('popstate', put)
    put()
  })
}

/** Mantine's "sm" breakpoint: narrower is a phone. */
const WIDE = '(min-width: 48em)'

/** Whether links of the menus are tabs: in the installed app and on phones. A desktop browser keeps every step. */
function tabsOn(): boolean {
  return isStandalone() || !window.matchMedia(WIDE).matches
}

function plainClick(e: MouseEvent): boolean {
  return !e.defaultPrevented && e.button === 0 && !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey
}

/** What a menu's link gets, for a router Link. */
export interface TabLinkProps {
  to: string
  onClick: (e: MouseEvent) => void
}

/** Tabs with the main page `home`: go opens one, link makes the props of a Link to one. */
export function useTabs(home: string) {
  const navigate = useNavigate()
  const { pathname } = useLocation()
  const go = (to: string) => (tabsOn() ? openTab(navigate, pathname, to, home) : void navigate(to, { replace: to === pathname }))
  const link = (to: string): TabLinkProps => ({
    to,
    onClick: (e) => {
      if (!plainClick(e) || !tabsOn()) return
      e.preventDefault()
      openTab(navigate, pathname, to, home)
    },
  })
  return { go, link }
}

/**
 * A link up to the page the person came from ("Residents" above a resident's card) is a step back, not
 * one more step forward, so the back button after it does not return into the card.
 */
export function useUpLink(to: string): TabLinkProps {
  return {
    to,
    onClick: (e) => {
      if (!plainClick(e) || !tabsOn()) return
      const h = entries()
      const before = h?.list[h.current - 1]
      if (!before?.url) return
      const { pathname, search } = new URL(before.url)
      if (pathname !== pathOf(to) || (to.includes('?') && pathname + search !== to)) return
      e.preventDefault()
      traverse(before, () => {})
    },
  }
}
