import { useSyncExternalStore } from 'react'

/** Chromium's install offer; not in the DOM typings. */
interface BeforeInstallPromptEvent extends Event {
  prompt(): Promise<void>
}

const dismissedKey = 'homelander.installDismissed'

// The offer can come before the cabinet is open (on the site, say), so it is
// caught as soon as the app loads and kept until used.
let offer: BeforeInstallPromptEvent | null = null
const subscribers = new Set<() => void>()

function subscribe(f: () => void) {
  subscribers.add(f)
  return () => {
    subscribers.delete(f)
  }
}

function setOffer(e: BeforeInstallPromptEvent | null) {
  offer = e
  subscribers.forEach((f) => f())
}

if (typeof window !== 'undefined') {
  window.addEventListener('beforeinstallprompt', (e) => {
    // Keep the browser's own banner away: the cabinet shows its own card.
    e.preventDefault()
    setOffer(e as BeforeInstallPromptEvent)
  })
  window.addEventListener('appinstalled', () => setOffer(null))
}

/** Registers the service worker; only in production builds, where /sw.js exists. */
export function registerServiceWorker() {
  if (!import.meta.env.PROD || !('serviceWorker' in navigator)) return
  window.addEventListener('load', () => {
    navigator.serviceWorker.register('/sw.js').catch(() => {
      // No offline page then; the app works as before.
    })
  })
}

/** Whether the page runs as the installed app (home-screen icon), not in a browser tab. */
export function isStandalone(): boolean {
  return window.matchMedia('(display-mode: standalone)').matches || (navigator as { standalone?: boolean }).standalone === true
}

/** iPhone, iPod or iPad (which says "Macintosh" but has a touch screen). */
export function isIOS(): boolean {
  const ua = navigator.userAgent
  return /iPhone|iPad|iPod/.test(ua) || (ua.includes('Macintosh') && navigator.maxTouchPoints > 1)
}

function readDismissed(): boolean {
  try {
    return localStorage.getItem(dismissedKey) === '1'
  } catch {
    return false
  }
}

// Shared by the home card and the sidebar entry, so closing one shows the other at once.
let dismissed = typeof window !== 'undefined' && readDismissed()

function setDismissed(on: boolean) {
  dismissed = on
  try {
    if (on) localStorage.setItem(dismissedKey, '1')
    else localStorage.removeItem(dismissedKey)
  } catch {
    // Private mode: remembered until the next visit.
  }
  subscribers.forEach((f) => f())
}

/** How the app can be installed here: the browser's prompt, the iOS share sheet, or not at all (null). */
export type InstallMode = 'prompt' | 'ios' | null

export interface Install {
  /** How the app can be installed, whether or not the card was dismissed. */
  mode: InstallMode
  /** The resident closed the card; the cabinet then offers a quieter way back. */
  dismissed: boolean
  install(): Promise<void>
  dismiss(): void
  /** Brings the card back. */
  restore(): void
}

export function useInstall(): Install {
  const current = useSyncExternalStore(subscribe, () => offer)
  const isDismissed = useSyncExternalStore(subscribe, () => dismissed)
  let mode: InstallMode = null
  if (!isStandalone()) mode = current ? 'prompt' : isIOS() ? 'ios' : null
  return {
    mode,
    dismissed: isDismissed,
    async install() {
      const e = offer
      if (!e) return
      setOffer(null) // a prompt can be shown only once
      await e.prompt()
    },
    dismiss: () => setDismissed(true),
    restore: () => setDismissed(false),
  }
}

/** Test hook: forgets a dismissal made by an earlier test. */
export function resetInstallDismissed() {
  dismissed = readDismissed()
}
