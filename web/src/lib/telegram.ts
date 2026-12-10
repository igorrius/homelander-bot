/**
 * The page opened as a Telegram Mini App (the bot's "Apply" button). Telegram
 * passes its launch data in the address's fragment; it is kept for the tab
 * because pages take the fragment out of the address bar.
 */
export interface TelegramLaunch {
  /** Telegram.WebApp.initData: signed by Telegram, checked by the server. */
  initData: string
  /** The chat's colours are dark. */
  dark: boolean
}

const key = 'homelander.telegram'

/** Reads Telegram's launch data from the address, once at start; null outside Telegram. */
export function captureTelegramLaunch(hash = window.location.hash): void {
  const p = new URLSearchParams(hash.replace(/^#/, ''))
  const initData = p.get('tgWebAppData')
  if (!initData) return
  let dark = false
  try {
    const theme = JSON.parse(p.get('tgWebAppThemeParams') ?? '{}') as { bg_color?: string }
    dark = isDark(theme.bg_color)
  } catch {
    // no colours: keep the light scheme
  }
  try {
    sessionStorage.setItem(key, JSON.stringify({ initData, dark } satisfies TelegramLaunch))
  } catch {
    // storage off: the page still works as a plain form
  }
}

/** The launch data of this tab, or null when it was not opened from Telegram. */
export function telegramLaunch(): TelegramLaunch | null {
  try {
    const v = sessionStorage.getItem(key)
    return v ? (JSON.parse(v) as TelegramLaunch) : null
  } catch {
    return null
  }
}

function isDark(hex?: string): boolean {
  const m = /^#?([0-9a-f]{6})$/i.exec(hex ?? '')
  if (!m) return false
  const n = parseInt(m[1], 16)
  const [r, g, b] = [(n >> 16) & 255, (n >> 8) & 255, n & 255]
  return 0.299 * r + 0.587 * g + 0.114 * b < 128
}

interface TelegramHost {
  TelegramWebviewProxy?: { postEvent: (name: string, data: string) => void }
  external?: { notify?: (data: string) => void }
}

/**
 * Calls a Mini App method of the Telegram app (web_app_ready, web_app_close…):
 * the mobile and desktop apps through their web view, Telegram Web through the
 * frame's parent. Does nothing outside Telegram.
 */
export function telegramPost(name: string, data: object = {}): void {
  const w = window as unknown as TelegramHost
  const json = JSON.stringify(data)
  try {
    if (window.parent !== window) {
      window.parent.postMessage(JSON.stringify({ eventType: name, eventData: data }), 'https://web.telegram.org')
    } else if (w.TelegramWebviewProxy) {
      w.TelegramWebviewProxy.postEvent(name, json)
    } else if (typeof w.external?.notify === 'function') {
      w.external.notify(JSON.stringify({ eventType: name, eventData: data }))
    }
  } catch {
    // not in Telegram after all
  }
}

type Receive = (name: string, data: unknown) => void
interface TelegramReceiver {
  Telegram?: { WebView?: { receiveEvent?: Receive } }
}

const listeners = new Set<Receive>()

function deliver(name: string, data: unknown) {
  for (const l of listeners) l(name, data)
}

// Another script (Telegram's own SDK) may have set receiveEvent first: it keeps getting every event.
let prior: Receive | null = null
function deliverChained(name: string, data: unknown) {
  prior?.(name, data)
  deliver(name, data)
}

/**
 * Hears events the Telegram app sends to the Mini App (phone_requested…). The
 * apps call window.Telegram.WebView.receiveEvent(name, data)
 * (core.telegram.org/api/web-events); Telegram Web posts the same pair to the
 * frame as a message. Returns the function that stops listening.
 */
export function onTelegramEvent(name: string, handler: (data: unknown) => void): () => void {
  const w = window as unknown as TelegramReceiver
  w.Telegram ??= {}
  w.Telegram.WebView ??= {}
  const before = w.Telegram.WebView.receiveEvent
  if (before !== deliverChained) {
    prior = before ?? null
    w.Telegram.WebView.receiveEvent = deliverChained
  }
  const own: Receive = (n, d) => {
    if (n === name) handler(d)
  }
  const fromWeb = (e: MessageEvent) => {
    if (e.origin !== 'https://web.telegram.org' || typeof e.data !== 'string') return
    try {
      const m = JSON.parse(e.data) as { eventType?: string; eventData?: unknown }
      if (m.eventType === name) handler(m.eventData)
    } catch {
      // not Telegram's message
    }
  }
  listeners.add(own)
  window.addEventListener('message', fromWeb)
  return () => {
    listeners.delete(own)
    window.removeEventListener('message', fromWeb)
  }
}
