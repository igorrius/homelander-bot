import { useEffect, useRef } from 'react'
import { type NavigationType, useLocation } from 'react-router'
import { useMyModules } from '../api/modules'
import { useSite } from '../api/public'
import type { CabinetModule } from '../api/types'
import { isStandalone } from '../lib/pwa'
import { defaultMenu } from './bottomBar'
import { baseSections, moduleSections } from './sections'

/** The cabinet: where the app opens when the middle button is not a page. */
export const CABINET = '/my'

/** Navigation state of a fresh start (just signed in): the cabinet opens the middle button's page instead. */
export const START_STATE = { hlStart: true } as const

/**
 * The page the resident's app opens on: the one on the middle button of the bottom bar, as the
 * community laid it out. The cabinet when the middle is a module action (it is pressed, not opened)
 * or a module that is off. null while the module list it depends on loads.
 */
export function startPath(center: string, modules: readonly CabinetModule[] | undefined): string | null {
  if (center === 'site') return '/'
  if (center === 'cabinet' || center.startsWith('action:')) return CABINET
  if (!modules) return null
  const section = [...baseSections, ...moduleSections(modules)].find((s) => s.key === center)
  return section?.to ?? CABINET
}

/** startPath for this community and resident; null while the site settings load, the cabinet when they or the module list failed. A guest's is the site. */
export function useStartPath(signedIn = true): string | null {
  const site = useSite()
  const modules = useMyModules(signedIn)
  if (!signedIn) return '/'
  if (!site.data) return site.isError ? CABINET : null
  const center = site.data.mobileMenu?.center ?? defaultMenu.center
  if (modules.isError) return startPath(center, [])
  return startPath(center, modules.data)
}

let launched = false

/** Whether this page load came from a new opening of the app, not a reload or Android bringing the app back. */
function freshLoad(): boolean {
  const nav = performance.getEntriesByType('navigation')[0] as PerformanceNavigationTiming | undefined
  return nav === undefined || nav.type === 'navigate'
}

/**
 * Whether the cabinet is being opened as a start: by the installed app's icon (the very first page of
 * a fresh page load, in standalone mode) or right after signing in (START_STATE). Pure, so it can run
 * in a state initializer; useLaunchWatch ends the launch.
 */
export function isStart(state: unknown, navigationType: NavigationType): boolean {
  if (typeof state === 'object' && state !== null && (state as { hlStart?: unknown }).hlStart === true) return true
  // Moving inside the app is never a launch, whatever page it was opened on.
  return !launched && navigationType === 'POP' && isStandalone() && freshLoad()
}

/** Ends the launch at the first move inside the app: the cabinet opened later stays the cabinet. */
export function useLaunchWatch() {
  const { key } = useLocation()
  const first = useRef(key)
  useEffect(() => {
    if (key !== first.current) markLaunched()
  }, [key])
}

/** The app's launch is over: later visits to the cabinet stay in the cabinet. */
export function markLaunched() {
  launched = true
}

/** For tests: a new page load. */
export function resetStartForTests() {
  launched = false
}
