import { useSyncExternalStore } from 'react'

/*
 * A page left open across a release keeps running the old code against the new server, which may answer with
 * things the old code has no words for (a new built-in module showed as "modules.guestpasses.name"). An update
 * that ends while nobody uses the page leaves no 502 for lib/outage to see, so every API answer also names the
 * server's build; the first one heard is the build this page came with. components/NewRelease reloads the page.
 */

export const BUILD_HEADER = 'X-Homelander-Build'

let loaded: string | null = null
let stale = false
const subscribers = new Set<() => void>()

function setStale(v: boolean) {
  if (stale === v) return
  stale = v
  subscribers.forEach((f) => f())
}

/** Takes the build an API answer names; an answer without one (a proxy's, a development build's) says nothing. */
export function noteBuild(res: Response) {
  const build = res.headers.get(BUILD_HEADER)
  if (!build) return
  loaded ??= build
  setStale(build !== loaded)
}

function subscribe(f: () => void) {
  subscribers.add(f)
  return () => {
    subscribers.delete(f)
  }
}

/** Whether the server runs another build than the one this page was loaded from. */
export function useStaleBuild(): boolean {
  return useSyncExternalStore(subscribe, () => stale)
}

/** Test hook: no build heard of. */
export function resetRelease() {
  loaded = null
  setStale(false)
}
