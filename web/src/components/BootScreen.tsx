import type { CSSProperties } from 'react'
import type { PageLoading } from '../api/types'

/**
 * The loading screen of index.html (class hl-boot, styled there): the whole window, no text, a spinner
 * that fades in late. It stands where a site page is about to show, so that nothing of ours (the built-in
 * home, our header) shows first and then gets swapped for it. colors: the site's own (its homelander.json).
 */
export function BootScreen({ colors, testId }: { colors?: PageLoading | null; testId?: string }) {
  const style = {
    ...(colors?.background ? { '--hl-boot-bg': colors.background } : {}),
    ...(colors?.color ? { '--hl-boot-color': colors.color } : {}),
  } as CSSProperties
  return <div className="hl-boot" role="status" aria-busy="true" style={style} data-testid={testId ?? 'boot-screen'} />
}
