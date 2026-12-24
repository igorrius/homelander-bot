import { useSyncExternalStore } from 'react'

/*
 * While the service is being updated it is away for a few seconds up to a minute, and the proxy in front of
 * it answers instead: 502 and the like, without our error code. That is how an open page learns about an
 * update; the service itself cannot tell, it is already gone. One look at /healthz makes sure, then
 * ServiceOutage covers the page and the checks go on until the service is back.
 *
 * A request that got no answer at all is the visitor's own connection and is not treated as an update.
 */

const CHECK_EVERY_MS = 2000
/** A proxy may hold a request to a service that is just starting; a fresh one gets through sooner. */
const CHECK_TIMEOUT_MS = 4000

/** Whether a status is a proxy's word that the service behind it does not answer (52x and 530: Cloudflare). */
export function isGatewayStatus(status: number): boolean {
  return (status >= 502 && status <= 504) || (status >= 520 && status <= 530)
}

type Health = 'up' | 'down' | 'unknown'

async function checkHealth(): Promise<Health> {
  const abort = new AbortController()
  const timer = setTimeout(() => abort.abort(), CHECK_TIMEOUT_MS)
  try {
    const res = await fetch('/healthz', { cache: 'no-store', signal: abort.signal })
    const body = (await res.json().catch(() => null)) as { status?: string } | null
    if (res.ok && body?.status === 'ok') return 'up'
    // "unavailable" is our own answer: the service runs, its database does not.
    return isGatewayStatus(res.status) && body?.status !== 'unavailable' ? 'down' : 'unknown'
  } catch {
    return 'unknown'
  } finally {
    clearTimeout(timer)
  }
}

/** When the service was found away; null while it answers. */
let downSince: number | null = null
let checking: Promise<void> | null = null
let timer: ReturnType<typeof setTimeout> | undefined
const subscribers = new Set<() => void>()

function setDownSince(at: number | null) {
  downSince = at
  subscribers.forEach((f) => f())
}

async function waitForService() {
  if ((await checkHealth()) === 'up') setDownSince(null)
  else timer = setTimeout(() => void waitForService(), CHECK_EVERY_MS)
}

/** Looks whether the service is away, after an answer that suggests it. */
export function suspectOutage(): Promise<void> {
  if (downSince !== null) return Promise.resolve()
  checking ??= checkHealth().then((health) => {
    checking = null
    if (health !== 'down') return
    setDownSince(Date.now())
    timer = setTimeout(() => void waitForService(), CHECK_EVERY_MS)
  })
  return checking
}

/** Resolves once the service answers; at once when it is not known to be away. */
export async function serviceBack(): Promise<void> {
  await suspectOutage()
  if (downSince === null) return
  await new Promise<void>((resolve) => {
    const unsubscribe = subscribe(() => {
      if (downSince !== null) return
      unsubscribe()
      resolve()
    })
  })
}

function subscribe(f: () => void) {
  subscribers.add(f)
  return () => {
    subscribers.delete(f)
  }
}

/** When the service was found away, null while it answers. */
export function useDownSince(): number | null {
  return useSyncExternalStore(subscribe, () => downSince)
}

let edited = false

/** Whether the visitor has entered something on this page, or has a dialog open under the update screen. */
export function hasUnsavedInput(): boolean {
  return edited || document.querySelectorAll('[aria-modal="true"]').length > 1
}

/** Another page: what was typed on the last one is gone or saved. */
export function forgetInput() {
  edited = false
}

/**
 * Remembers that something was entered, so that coming back never reloads it away, and keeps Escape (and
 * the phone's back button, see closeOnBack) from closing a dialog that is under the update screen.
 */
export function installOutageGuards(): () => void {
  const onInput = () => {
    edited = true
  }
  // Picking from a list of ours is a click, not an input event.
  const onClick = (e: Event) => {
    if (e.target instanceof Element && e.target.closest('[role="option"]')) edited = true
  }
  const onKey = (e: KeyboardEvent) => {
    if (downSince !== null && e.key === 'Escape') e.stopImmediatePropagation()
  }
  window.addEventListener('input', onInput, true)
  window.addEventListener('change', onInput, true)
  window.addEventListener('click', onClick, true)
  window.addEventListener('keydown', onKey, true)
  return () => {
    window.removeEventListener('input', onInput, true)
    window.removeEventListener('change', onInput, true)
    window.removeEventListener('click', onClick, true)
    window.removeEventListener('keydown', onKey, true)
  }
}

/** Test hook: the service answers, nothing was entered. */
export function resetOutage() {
  clearTimeout(timer)
  checking = null
  edited = false
  setDownSince(null)
}
