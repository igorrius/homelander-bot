import { serviceBack } from './outage'

/**
 * A release replaces the app's files: their names carry a hash of their content, and the old ones are
 * gone from the server. A page that is still open with the old code (an installed app the phone kept in
 * the background, say) then fails to load the part it has not loaded yet: a page, the texts of a
 * language. Without care that leaves an empty screen. Here such a failure reloads the page once, which
 * brings the new release; a second failure soon after is a real error and is left to the error screen.
 */

const reloadKey = 'homelander.staleReload'
/** A reload this soon after the last one would loop: the files are really missing. */
const reloadGapMs = 30_000

let reloading = false
/** While the service is being updated a reload would land on the proxy's error page, so it waits. */
const reloadPage = () => void serviceBack().then(() => window.location.reload())
let reload: () => void = reloadPage

/** Whether err is a failure to load one of the app's own files (not an error inside it). */
export function isChunkLoadError(err: unknown): boolean {
  if (!(err instanceof Error)) return false
  if (err.name === 'ChunkLoadError') return true
  return /Failed to fetch dynamically imported module|error loading dynamically imported module|Importing a module script failed|Unable to preload CSS|Failed to load module script/i.test(
    err.message,
  )
}

function lastReload(): number {
  try {
    return Number(sessionStorage.getItem(reloadKey)) || 0
  } catch {
    return 0
  }
}

/**
 * Reloads the page to pick up a new release, unless it did so a moment ago. True when a reload is on
 * its way (the caller then waits for it rather than showing an error).
 */
export function reloadForNewRelease(now: () => number = Date.now): boolean {
  if (reloading) return true
  const t = now()
  if (t - lastReload() < reloadGapMs) return false
  try {
    sessionStorage.setItem(reloadKey, String(t))
  } catch {
    // Private mode: no guard against a loop across reloads, so do not reload at all.
    return false
  }
  reloading = true
  reload()
  return true
}

/** A promise that never settles: what a loader returns while the page reloads. */
const never = <T,>() => new Promise<T>(() => {})

/**
 * Runs load; when it fails because the release changed, reloads the page and waits for it instead of
 * failing. Other errors pass through.
 */
export function loadFresh<T>(load: () => Promise<T>): Promise<T> {
  return load().then(
    // Vite gives nothing for a file whose preload error we took (installStaleReleaseHandler).
    (loaded) => (loaded === undefined && reloading ? never<T>() : loaded),
    (err: unknown) => {
      if (isChunkLoadError(err) && reloadForNewRelease()) return never<T>()
      throw err
    },
  )
}

/** Vite's own signal that a file a dynamic import needs did not load. */
export function installStaleReleaseHandler() {
  window.addEventListener('vite:preloadError', (event) => {
    if (reloadForNewRelease()) event.preventDefault()
  })
}

/** Test hook: forgets earlier reloads; doReload stands in for the page reload. */
export function resetStaleReload(doReload: () => void = reloadPage) {
  reloading = false
  reload = doReload
  try {
    sessionStorage.removeItem(reloadKey)
  } catch {
    // nothing kept
  }
}
