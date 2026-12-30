import { Box, Button, Center, Loader, Progress, Stack, Text, useComputedColorScheme } from '@mantine/core'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMe } from '../api/public'
import { useMyData, type PublicItem } from '../api/publicData'
import { setLocale, type Locale } from '../i18n'
import { useLanguageName, useLanguages } from '../lib/languages'
import { oneWindow } from '../lib/oneWindow'
import { isOurPageUrl } from '../lib/pageUrl'
import type { PageLoading } from '../api/types'
import { frameHomes, type FrameHome } from '../lib/frameHomes'
import { BootScreen } from './BootScreen'
import { can, canAll } from '../lib/permissions'

/** The frame may run scripts and open links, never share our origin (no allow-same-origin). */
export const PAGE_SANDBOX =
  'allow-scripts allow-popups allow-popups-to-escape-sandbox allow-top-navigation-by-user-activation'

const MIN_HEIGHT = 100
const MAX_HEIGHT = 20000

/** How long a page may take to load at all, and how long after its load event its bridge may take to say ready. */
export const LOAD_TIMEOUT_MS = 30_000
export const READY_TIMEOUT_MS = 3_000

/** How long a page going to another one waits after the next said ready (to draw itself), and after how
 * long a switch that is still going shows a bar. */
export const SWAP_DELAY_MS = 250
const SWITCH_BAR_DELAY_MS = 400

/** Whether the framed page is still loading, showed up, or never did (an error answer, a page that hangs). */
type Status = 'loading' | 'ready' | 'failed'

/**
 * The frame's window name where the page's links to the app's own pages (the cabinet, the panel, signing
 * in) go through homelander:navigate, so they open without loading the app again; frame_nav.js looks for it.
 */
const APP_LINKS = 'homelander:app'
/** In the frame's name where the app has one window: links to our own files open in it (see lib/oneWindow). */
const ONE_WINDOW = 'homelander:one-window'

/** Our own pages a link on the site may open, with whatever follows them. */
const APP_PATH = /^\/(my|admin|login|register|p|projects)(?=[/?#]|$)/

/** A page may leave for the app only on the person's tap, as the sandbox has it for links that load a page. */
function tapped(): boolean {
  return (navigator as { userActivation?: UserActivation }).userActivation?.isActive ?? true
}

/** The frame URL: the page, its first language and, for our pages, the nonce of this load. */
function frameUrl(src: string, lang: string, nonce: string | null) {
  const url = `${src}${src.includes('?') ? '&' : '?'}lang=${encodeURIComponent(lang)}`
  return nonce ? `${url}&hl=${nonce}` : url
}

function newNonce(): string {
  const b = new Uint8Array(16)
  crypto.getRandomValues(b)
  return Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('')
}

/** The end of the MessageChannel the page's bridge script hands over with homelander:ready. */
type Port = Pick<MessagePort, 'postMessage' | 'close'> & { onmessage: MessagePort['onmessage'] }

/**
 * What the bridge needs to fill in <homelander-account>: whether someone is signed in (never who), the
 * links' texts in the visitor's language, and the languages to switch between.
 */
export type AccountData = {
  type: 'homelander:account'
  signedIn: boolean
  admin: boolean
  lang: string
  languages: { code: string; name: string }[]
  labels: { login: string; register: string; cabinet: string; admin: string; language: string }
}

/** The homelander:account message for the current viewer and language; null while the viewer is not known. */
function useAccountData(enabled: boolean, lang: string): AccountData | null {
  const { t } = useTranslation()
  const me = useMe()
  const languages = useLanguages()
  const languageName = useLanguageName()
  const names = languages.map((code) => ({ code, name: languageName(code) }))
  const key = JSON.stringify(names)
  return useMemo(() => {
    if (!enabled || me.isPending) return null
    return {
      type: 'homelander:account',
      signedIn: Boolean(me.data),
      // The panel link: whoever holds a role.
      admin: can(me.data, 'staff'),
      lang,
      languages: JSON.parse(key) as AccountData['languages'],
      labels: { login: t('home.login'), register: t('home.register'), cabinet: t('home.cabinet'), admin: t('home.admin'),
        language: t('language.label') },
    }
  }, [enabled, me.isPending, me.data, lang, key, t])
}

/** What the page learns about the viewer: residents data reaches it only through this message. */
export type FrameData =
  | { type: 'homelander:data'; viewer: { signedIn: false }; items: null }
  | { type: 'homelander:data'; viewer: { signedIn: true; resident: boolean; admin: boolean; homes: FrameHome[]; permissions: string[] }; items: Record<string, PublicItem> | null }

/**
 * The module permissions of the viewer, for a page that shows a block only to their holders ("*" for an
 * Administrator, who holds them all). Only module permissions: the core's are the panel's business. Hiding a block
 * protects nothing by itself: data only holders may read reaches the page only for them (an item's readers).
 */
function framePermissions(perms: readonly string[] | undefined): string[] {
  return (perms ?? []).filter((p) => p === '*' || p.startsWith('module:'))
}

/** The homelander:data message for the current viewer; null while it is not known yet. */
function useFrameData(enabled: boolean): FrameData | null {
  const me = useMe()
  const user = enabled ? me.data : undefined
  const mine = useMyData(user ? user.id : undefined)
  return useMemo(() => {
    if (!enabled || me.isPending) return null
    if (!me.data) return { type: 'homelander:data', viewer: { signedIn: false }, items: null }
    if (mine.isPending) return null
    // A failed load still tells the page who is looking, so it shows the public view instead of waiting.
    return {
      type: 'homelander:data',
      viewer: { signedIn: true, resident: me.data.resident, admin: canAll(me.data), homes: frameHomes(me.data), permissions: framePermissions(me.data.permissions) },
      items: mine.data ?? null,
    }
  }, [enabled, me.isPending, me.data, mine.isPending, mine.data])
}


/**
 * A published (or preview) site page in a sandboxed frame. The page reports its height with
 * { type: 'homelander:height', height }; language changes are posted to it as
 * { type: 'homelander:lang', lang } so the frame does not reload. In a draft preview the server injects a
 * script that posts { type: 'homelander:navigate', path } for links to the draft's pages; onNavigate gets
 * such a path only from this frame and only when it is one of pages or, with appLinks, one of the app's own
 * pages (APP_PATH) the person has just tapped a link to.
 *
 * Viewer data (FrameData: who is looking and, when signed in, the items of /api/v1/me/data) goes only to
 * our own page URLs. Each frame load gets a random nonce in its URL (hl=…). The server injects a bridge
 * script into every page that posts { type: 'homelander:ready', nonce } with a MessagePort; the data is
 * posted only through the port of a ready that came from this frame with the current nonce, and again on
 * a language change or a re-fetch. A port belongs to the document that made it, so a frame that navigated
 * elsewhere cannot receive data; besides, every load event of the frame drops the port, and only a ready
 * that comes after the latest load is taken.
 * When the viewer changes (logout, login, another user) the frame is reloaded with a new nonce.
 *
 * The frame stays hidden behind a loader until its page shows up: for our pages, until the bridge says
 * ready (an error answer such as a 404 or 500 has no bridge, so it never does); for any other page, until
 * its load event. A page that does not show up in time has failed: onFail is called (the home page then
 * falls back to the built-in one), or without onFail the frame offers a reload.
 *
 * The bridge also fills in the page's <homelander-account> elements from a homelander:account message
 * (AccountData) posted through the same port, and asks for a language with { type: 'homelander:set-lang',
 * lang } through it; only a language the community uses is taken.
 *
 * fill: the frame takes the whole height of its parent and the page scrolls inside it (the full layout);
 * height messages are then ignored, and while the page loads the window shows the loading screen of
 * index.html (BootScreen) in the site's colours (loading), so the screen does not change until the page
 * is there.
 */
export function PageFrame({ src, lang, title, pages, onNavigate, onFail, loading: colors, fill = false, appLinks = false }: {
  src: string
  lang: string
  title: string
  pages?: string[]
  onNavigate?: (path: string) => void
  onFail?: () => void
  loading?: PageLoading | null
  fill?: boolean
  appLinks?: boolean
}) {
  const { t } = useTranslation()
  const ref = useRef<HTMLIFrameElement>(null)
  const [height, setHeight] = useState(600)
  // The page's prefers-color-scheme is the frame element's color-scheme: the viewer's light or dark from
  // our menu (or their system), and it follows a switch live.
  const scheme = useComputedColorScheme('light')
  // The language goes into the URL only when the frame (re)loads; later switches are posted.
  // A different viewer (logout, login, another user) gets a freshly loaded page: a page may keep what an
  // earlier homelander:data gave it, so the old viewer's residents data must not stay on screen.
  const me = useMe()
  const viewer = me.isPending ? undefined : me.data ? `user:${me.data.id}` : 'guest'
  // Going to another page of the site while the current one is on screen (prev: its frame URL and height)
  // loads the next page in a new frame out of sight, under the current one, and swaps them only once the
  // next is ready and has had a moment to draw itself: the window goes from one finished page to the next.
  // gen keys the frame element, and every new URL gets a new one: a frame sent to another URL adds an entry
  // to the window's history, and the phone's back button would only turn the frame back.
  const [loaded, setLoaded] = useState(() => ({ src, lang, nonce: newNonce(), viewer, gen: 0,
    prev: null as { url: string; height: number } | null }))
  // Shown once is shown for good: a reload for another viewer keeps the page on screen.
  const [status, setStatus] = useState<{ src: string; attempt: number; value: Status }>({ src, attempt: 0, value: 'loading' })
  if (loaded.src !== src) {
    const shown = status.src === loaded.src && status.value === 'ready'
    const prevUrl = frameUrl(loaded.src, loaded.lang, isOurPageUrl(loaded.src) ? loaded.nonce : null)
    setLoaded(shown
      ? { src, lang, nonce: newNonce(), viewer, gen: loaded.gen + 1, prev: { url: prevUrl, height } }
      : { ...loaded, src, lang, nonce: newNonce(), viewer, gen: loaded.gen + 1, prev: null })
  }
  else if (viewer !== undefined && loaded.viewer !== viewer) {
    // Learning who is looking for the first time is not a change.
    setLoaded(loaded.viewer === undefined ? { ...loaded, viewer } : { ...loaded, nonce: newNonce(), viewer, gen: loaded.gen + 1, prev: null })
  }
  const ours = isOurPageUrl(loaded.src)
  const nonce = ours ? loaded.nonce : null
  const url = frameUrl(loaded.src, loaded.lang, nonce)
  // The frame URL of the page swapped onto the screen last.
  const [swapped, setSwapped] = useState<string | null>(null)
  const posted = useRef(lang)
  const nav = useRef({ pages, onNavigate, onFail })
  useEffect(() => {
    nav.current = { pages, onNavigate, onFail }
  })

  const current: Status = status.src === loaded.src ? status.value : 'loading'
  const statusRef = useRef(current)
  useEffect(() => {
    statusRef.current = current
  }, [current])
  const readyTimer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)
  const settle = useCallback((value: Status) => {
    if (statusRef.current !== 'loading') return
    clearTimeout(readyTimer.current)
    statusRef.current = value
    setStatus((s) => ({ ...s, src: loaded.src, value }))
  }, [loaded.src])
  useEffect(() => {
    if (current !== 'loading') return
    const timer = setTimeout(() => settle('failed'), LOAD_TIMEOUT_MS)
    return () => {
      clearTimeout(timer)
      clearTimeout(readyTimer.current)
    }
  }, [current, settle, status.attempt])
  useEffect(() => {
    if (current === 'failed') nav.current.onFail?.()
  }, [current])
  // The next page said ready: it gets its data now and a moment to draw it, then it takes the screen.
  useEffect(() => {
    if (current !== 'ready' || !loaded.prev || swapped === url) return
    const timer = setTimeout(() => setSwapped(url), SWAP_DELAY_MS)
    return () => clearTimeout(timer)
  }, [current, loaded.prev, swapped, url])

  const data = useFrameData(ours)
  const dataRef = useRef(data)
  const account = useAccountData(ours, lang)
  const accountRef = useRef(account)
  const languages = useLanguages()
  const languagesRef = useRef(languages)
  useEffect(() => {
    languagesRef.current = languages
  })
  // awaiting: the frame has loaded a document and no ready was taken since; only then is a ready taken.
  const link = useRef<{ port: Port | null; awaiting: boolean }>({ port: null, awaiting: false })
  const postData = useCallback(() => {
    const message = dataRef.current
    if (message) link.current.port?.postMessage(message)
  }, [])
  const postAccount = useCallback(() => {
    const message = accountRef.current
    if (message) link.current.port?.postMessage(message)
  }, [])
  const dropPort = useCallback(() => {
    link.current.port?.close()
    link.current.port = null
  }, [])
  // A new frame URL is a new load: nothing is ready until its page says so.
  useEffect(() => {
    link.current = { port: null, awaiting: false }
    return dropPort
  }, [url, dropPort])
  useEffect(() => {
    dataRef.current = data
    postData()
  }, [data, postData])
  useEffect(() => {
    accountRef.current = account
    postAccount()
  }, [account, postAccount])

  useEffect(() => {
    const onMessage = (e: MessageEvent) => {
      const win = ref.current?.contentWindow
      if (!win || e.source !== win) return
      const msg = e.data as { type?: unknown; height?: unknown; path?: unknown; nonce?: unknown } | null
      if (msg?.type === 'homelander:ready') {
        const port = e.ports?.[0] as Port | undefined
        if (!nonce || msg.nonce !== nonce || !port || !link.current.awaiting) return
        link.current.port = port
        link.current.awaiting = false
        // The page's account widget asks for a language through its own port; nothing else is taken from it.
        port.onmessage = (ev: MessageEvent) => {
          const m = ev.data as { type?: unknown; lang?: unknown } | null
          if (m?.type !== 'homelander:set-lang' || typeof m.lang !== 'string') return
          if (languagesRef.current.includes(m.lang as Locale)) void setLocale(m.lang as Locale)
        }
        settle('ready')
        postAccount()
        postData()
        return
      }
      if (msg?.type === 'homelander:navigate') {
        const { pages: list, onNavigate: go } = nav.current
        if (typeof msg.path !== 'string' || !go) return
        if (list?.includes(msg.path) || (appLinks && APP_PATH.test(msg.path) && tapped())) go(msg.path)
        return
      }
      if (fill || msg?.type !== 'homelander:height' || typeof msg.height !== 'number' || !Number.isFinite(msg.height)) return
      setHeight(Math.round(Math.min(MAX_HEIGHT, Math.max(MIN_HEIGHT, msg.height))))
    }
    window.addEventListener('message', onMessage)
    return () => window.removeEventListener('message', onMessage)
  }, [nonce, postData, postAccount, dropPort, settle, fill, appLinks])

  // Every load is a new document in the frame (ours, a reload, or wherever a link took it): the old port
  // goes, and only a ready that comes after this load is taken. The bridge posts ready a task after its
  // own load event, so it always comes after this one.
  // Our page says ready a moment after its load; a load without a ready is an error answer. Any other page
  // has no bridge, so its load is all there is.
  const onLoad = () => {
    dropPort()
    link.current.awaiting = true
    if (statusRef.current !== 'loading') return
    if (!nonce) {
      settle('ready')
      return
    }
    clearTimeout(readyTimer.current)
    readyTimer.current = setTimeout(() => settle('failed'), READY_TIMEOUT_MS)
  }

  const retry = () => {
    setStatus({ src: loaded.src, attempt: status.attempt + 1, value: 'loading' })
    setLoaded((l) => ({ ...l, nonce: newNonce(), gen: l.gen + 1, prev: null }))
  }

  useEffect(() => {
    if (posted.current === lang) return
    posted.current = lang
    // The sandboxed page has an opaque origin, so '*' is the only target that reaches it; no data here.
    ref.current?.contentWindow?.postMessage({ type: 'homelander:lang', lang }, '*')
    postData()
  }, [lang, postData])

  if (current === 'failed') {
    if (onFail) return null
    return (
      <Center py="xl" h={fill ? '100%' : undefined}>
        <Stack align="center" gap="sm">
          <Text c="dimmed">{t('home.pageFailed')}</Text>
          <Button variant="light" onClick={retry}>
            {t('home.pageReload')}
          </Button>
        </Stack>
      </Center>
    )
  }
  // A first load hides the frame behind a loader. Going to another page keeps the current one on screen
  // until the next is swapped in; a thin bar shows up on top only when that takes a while.
  const prev = loaded.prev && swapped !== url ? loaded.prev : null
  const loading = current === 'loading' && !prev
  const frameName = [appLinks && APP_LINKS, oneWindow() && ONE_WINDOW].filter(Boolean).join(' ') || undefined
  const frameStyle = { width: '100%', border: 0, display: 'block', colorScheme: scheme }
  return (
    <Box pos="relative" h={fill ? '100%' : undefined}>
      {prev && (
        <Progress value={100} animated size={3} radius={0} pos="absolute" top={0} left={0} right={0}
          style={{ zIndex: 2, opacity: 0, animation: `hl-boot-in 0.2s ${SWITCH_BAR_DELAY_MS}ms forwards` }}
          data-testid="page-switching" aria-hidden />
      )}
      {loading && fill && <BootScreen colors={colors} testId="page-loading" />}
      {loading && !fill && (
        <Center pos="absolute" top={0} left={0} right={0} py="xl" data-testid="page-loading">
          <Loader />
        </Center>
      )}
      {prev && (
        // The page on screen until the next one is swapped in: nothing more reaches it.
        <iframe key={loaded.gen - 1} src={prev.url} title={title} sandbox={PAGE_SANDBOX} data-testid="page-leaving"
          style={{ ...frameStyle, height: fill ? '100%' : prev.height }} />
      )}
      <iframe
        key={loaded.gen}
        ref={ref}
        src={url}
        title={title}
        name={frameName}
        sandbox={PAGE_SANDBOX}
        onLoad={onLoad}
        style={{ ...frameStyle, height: fill ? '100%' : height, visibility: loading || prev ? 'hidden' : 'visible',
          ...(prev ? { position: 'absolute', top: 0, left: 0 } : {}) }}
      />
    </Box>
  )
}
