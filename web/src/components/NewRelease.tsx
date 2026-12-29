import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef } from 'react'
import { useLocation } from 'react-router'
import { useStaleBuild } from '../lib/release'
import { reloadForNewRelease } from '../lib/staleBuild'

const TOUCHES = ['pointerdown', 'keydown', 'input', 'change', 'wheel'] as const

/**
 * Loads the page again when the server runs a newer build (see lib/release), only when nothing can be lost: the
 * visitor has done nothing on this page since it opened. Otherwise it waits until they go to another page.
 */
export function NewRelease() {
  const stale = useStaleBuild()
  const { pathname } = useLocation()
  const qc = useQueryClient()
  const touched = useRef(false)

  useEffect(() => {
    const touch = () => {
      touched.current = true
    }
    TOUCHES.forEach((e) => window.addEventListener(e, touch, { capture: true, passive: true }))
    return () => TOUCHES.forEach((e) => window.removeEventListener(e, touch, { capture: true }))
  }, [])

  // The click that led here belongs to the page before.
  useEffect(() => {
    touched.current = false
  }, [pathname])

  useEffect(() => {
    // Something still being saved is not cut off; the next page will do.
    if (stale && !touched.current && qc.isMutating() === 0) reloadForNewRelease()
  }, [stale, pathname, qc])

  return null
}
