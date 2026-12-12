import type { MouseEvent } from 'react'
import { useLocation, useNavigate } from 'react-router'

/** The bar's default "home", the cabinet; a community's home is the page on its middle button (see startPage). */
export const TAB_HOME = '/my'

interface TabState {
  /** This entry was opened from the home page by a bar button: going home is a step back. */
  hlFromHome?: boolean
}

/** What a bar link gets: where to, whether it takes the current entry's place, and the entry's state. */
export interface TabLinkProps {
  to: string
  replace?: boolean
  state?: TabState
  onClick?: (e: MouseEvent) => void
}

function fromHome(state: unknown): boolean {
  return typeof state === 'object' && state !== null && (state as TabState).hlFromHome === true
}

/**
 * Links of the bottom bar behave like an app's tabs, not like links: moving between sections does
 * not pile up history, so the phone's back button goes from a section to the home page and then
 * leaves the app, instead of retracing every section opened on the way.
 *
 * - From the home page a section opens as a new step (back returns home).
 * - From any other page a section takes that page's place.
 * - Home from a section opened that way is a step back, so the history holds no second home.
 */
export function useTabLink(home = TAB_HOME) {
  const { pathname, state } = useLocation()
  const navigate = useNavigate()
  const atHome = pathname === home
  const cameFromHome = fromHome(state)
  return (to: string): TabLinkProps => {
    if (to === home) {
      if (atHome) return { to, replace: true }
      if (cameFromHome) {
        return {
          to,
          replace: true,
          onClick: (e: MouseEvent) => {
            if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
            e.preventDefault()
            void navigate(-1)
          },
        }
      }
      return { to, replace: true }
    }
    if (atHome) return { to, state: { hlFromHome: true } }
    return { to, replace: true, state: cameFromHome ? { hlFromHome: true } : undefined }
  }
}
