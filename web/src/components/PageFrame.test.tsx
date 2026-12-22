import { act, fireEvent, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { callsTo, mockApi } from '../test/api'
import { admin, publicRoutes, resident } from '../test/fixtures'
import { renderWithProviders } from '../test/render'
import { i18n } from '../i18n'
import { useLogout } from '../api/public'
import { isOurPageUrl } from '../lib/pageUrl'
import { framedPage } from '../test/frame'
import { LOAD_TIMEOUT_MS, PAGE_SANDBOX, PageFrame, READY_TIMEOUT_MS } from './PageFrame'
import { frameHomes } from '../lib/frameHomes'

const SANDBOX = 'allow-scripts allow-popups allow-popups-to-escape-sandbox allow-top-navigation-by-user-activation'

function frame() {
  return screen.getByTitle('Page') as HTMLIFrameElement
}

function send(source: MessageEventSource | null, data: unknown, ports: unknown[] = []) {
  act(() => {
    const ev = new MessageEvent('message', { data, source })
    // jsdom has no MessagePort; the frame only calls postMessage and close on it.
    Object.defineProperty(ev, 'ports', { value: ports })
    window.dispatchEvent(ev)
  })
}

/** A stand-in for the MessagePort the page's bridge script transfers with homelander:ready. */
function fakePort() {
  // data and account record the homelander:data and homelander:account messages apart.
  const data = vi.fn()
  const account = vi.fn()
  const postMessage = vi.fn((m: { type?: string }) => (m.type === 'homelander:account' ? account(m) : data(m)))
  return { postMessage, close: vi.fn(), data, account, onmessage: null as ((e: MessageEvent) => void) | null }
}

/** The nonce of the current frame load, from its URL. */
function nonce() {
  return new URL(frame().getAttribute('src') ?? '', 'http://localhost').searchParams.get('hl')
}

/**
 * A document finished loading in the frame and its bridge says ready, with the current nonce and a fresh
 * port. The bridge posts ready a task after its load event, so it comes after the frame's load (load: false
 * sends a ready alone, for the other order).
 */
function ready(over: { nonce?: string | null; load?: boolean } = {}) {
  if (over.load !== false) fireEvent.load(frame())
  const port = fakePort()
  send(frame().contentWindow, { type: 'homelander:ready', nonce: 'nonce' in over ? over.nonce : nonce() }, [port])
  return port
}

const items = { 'dues.paid': { kind: 'value', type: 'text', value: 'apartment 3' } }
const residentData = { type: 'homelander:data', viewer: { signedIn: true, resident: true, admin: false,
  homes: [{ house: 'House A', entrance: null, entranceName: '', floor: 3, type: 'apartment' }], permissions: [] }, items }

/** Lets pending queries and effects settle. */
async function settle() {
  await act(async () => {
    await new Promise((r) => setTimeout(r, 20))
  })
}

describe('PageFrame', () => {
  beforeEach(() => {
    mockApi(publicRoutes)
  })

  it('is sandboxed without same-origin and carries the language and a per-load nonce', () => {
    renderWithProviders(<PageFrame src="/site/index.html" lang="uk" title="Page" />)
    expect(PAGE_SANDBOX).toBe(SANDBOX)
    expect(frame().getAttribute('sandbox')).toBe(SANDBOX)
    expect(frame().getAttribute('sandbox')).not.toContain('allow-same-origin')
    expect(frame().getAttribute('src')).toMatch(/^\/site\/index\.html\?lang=uk&hl=[0-9a-f]{32}$/)
    expect(frame().style.height).toBe('600px')
  })

  it("gives the page the viewer's light or dark as its prefers-color-scheme", () => {
    renderWithProviders(<PageFrame src="/site/index.html" lang="uk" title="Page" />)
    expect(frame().style.colorScheme).toBe('light')
  })

  it('takes the height only from its own frame and clamps it', () => {
    renderWithProviders(<PageFrame src="/site/index.html" lang="uk" title="Page" />)
    const win = frame().contentWindow
    send(win, { type: 'homelander:height', height: 900 })
    expect(frame().style.height).toBe('900px')
    send(window, { type: 'homelander:height', height: 700 })
    expect(frame().style.height).toBe('900px')
    send(win, { type: 'homelander:height', height: 999999 })
    expect(frame().style.height).toBe('20000px')
    send(win, { type: 'homelander:height', height: 3 })
    expect(frame().style.height).toBe('100px')
    send(win, { type: 'homelander:height', height: 'big' })
    send(win, { type: 'other', height: 500 })
    expect(frame().style.height).toBe('100px')
  })

  it('posts the new language into the frame without reloading it', () => {
    const { rerender } = renderWithProviders(<PageFrame src="/site/index.html" lang="uk" title="Page" />)
    const src = frame().getAttribute('src')
    const spy = vi.spyOn(frame().contentWindow as Window, 'postMessage')
    rerender(<PageFrame src="/site/index.html" lang="en" title="Page" />)
    expect(spy).toHaveBeenCalledWith({ type: 'homelander:lang', lang: 'en' }, '*')
    expect(frame().getAttribute('src')).toBe(src)
  })

  it('gets a new nonce for a new page', () => {
    const { rerender } = renderWithProviders(<PageFrame src="/site/index.html" lang="uk" title="Page" />)
    const first = nonce()
    rerender(<PageFrame src="/site/contacts.html" lang="uk" title="Page" />)
    expect(frame().getAttribute('src')).toMatch(/^\/site\/contacts\.html\?lang=uk&hl=/)
    expect(nonce()).not.toBe(first)
  })
})

describe('PageFrame navigation', () => {
  it('passes on navigation only from its own frame and only to listed pages', () => {
    mockApi(publicRoutes)
    const onNavigate = vi.fn()
    renderWithProviders(<PageFrame src="/site/index.html" lang="uk" title="Page" pages={['/', '/contacts']} onNavigate={onNavigate} />)
    const win = frame().contentWindow
    send(window, { type: 'homelander:navigate', path: '/contacts' })
    send(win, { type: 'homelander:navigate', path: '/admin' })
    send(win, { type: 'homelander:navigate', path: '/rules' })
    send(win, { type: 'homelander:navigate', path: 5 })
    expect(onNavigate).not.toHaveBeenCalled()
    send(win, { type: 'homelander:navigate', path: '/contacts' })
    expect(onNavigate).toHaveBeenCalledExactlyOnceWith('/contacts')
  })
})

describe('PageFrame links to the app', () => {
  const activation = (isActive: boolean) => vi.stubGlobal('navigator', Object.create(navigator, { userActivation: { value: { isActive } } }))

  it('opens our own pages inside the app, only on a tap', () => {
    mockApi(publicRoutes)
    const onNavigate = vi.fn()
    renderWithProviders(<PageFrame src="/site/index.html" lang="uk" title="Page" pages={['/']} onNavigate={onNavigate} appLinks />)
    const win = frame().contentWindow
    activation(false)
    send(win, { type: 'homelander:navigate', path: '/my' })
    activation(true)
    for (const path of ['/api/v1/me/export', '/mything', '//evil.example/my', 'https://evil.example/my']) send(win, { type: 'homelander:navigate', path })
    expect(onNavigate).not.toHaveBeenCalled()
    for (const path of ['/my', '/my/feed/7', '/login?next=%2Fmy']) send(win, { type: 'homelander:navigate', path })
    expect(onNavigate.mock.calls).toEqual([['/my'], ['/my/feed/7'], ['/login?next=%2Fmy']])
  })
})

describe('PageFrame switching pages', () => {
  it('loads the next page out of sight and swaps it in only once it is ready and drawn', async () => {
    mockApi(publicRoutes)
    const { rerender } = renderWithProviders(<PageFrame src="/site/index.html" lang="uk" title="Page" fill />)
    await settle()
    const first = ready()
    const old = frame()
    const oldSrc = old.getAttribute('src')
    rerender(<PageFrame src="/site/contacts.html" lang="uk" title="Page" fill />)
    // The current page stays as it is, on screen; the next loads in a new frame, hidden.
    const frames = () => screen.getAllByTitle('Page') as HTMLIFrameElement[]
    expect(frames()).toHaveLength(2)
    expect(screen.getByTestId('page-leaving')).toBe(old)
    expect(old.getAttribute('src')).toBe(oldSrc)
    expect(old.style.visibility).not.toBe('hidden')
    const next = frames()[1]
    expect(next.getAttribute('src')).toMatch(/^\/site\/contacts\.html\?lang=uk&hl=[0-9a-f]{32}$/)
    expect(next.style.visibility).toBe('hidden')
    expect(screen.queryByTestId('page-loading')).not.toBeInTheDocument()
    expect(screen.getByTestId('page-switching')).toBeInTheDocument()
    expect(first.close).toHaveBeenCalled()
    const hl = new URL(next.getAttribute('src') ?? '', 'http://localhost').searchParams.get('hl')
    // Only the next frame's ready with its own nonce counts; the old one is out of the loop.
    send(old.contentWindow, { type: 'homelander:ready', nonce: hl }, [fakePort()])
    fireEvent.load(next)
    const port = fakePort()
    send(next.contentWindow, { type: 'homelander:ready', nonce: hl }, [port])
    await waitFor(() => expect(port.data).toHaveBeenCalled())
    // Ready, then a moment to draw: then it takes the screen and the old page goes.
    expect(frames()).toHaveLength(2)
    await waitFor(() => expect(frames()).toHaveLength(1))
    expect(frames()[0]).toBe(next)
    expect(next.style.visibility).toBe('visible')
    expect(screen.queryByTestId('page-switching')).not.toBeInTheDocument()
  })

  it('loads a page in full when the current one never showed up', () => {
    mockApi(publicRoutes)
    const { rerender } = renderWithProviders(<PageFrame src="/site/index.html" lang="uk" title="Page" fill />)
    rerender(<PageFrame src="/site/contacts.html" lang="uk" title="Page" fill />)
    expect(frame().getAttribute('src')).toMatch(/^\/site\/contacts\.html\?lang=uk&hl=/)
    expect(screen.getByTestId('page-loading')).toBeInTheDocument()
  })
})

describe('PageFrame data', () => {
  it('answers a guest page through its port and never through the window', async () => {
    const { calls } = mockApi(publicRoutes)
    renderWithProviders(<PageFrame src="/site/index.html" lang="uk" title="Page" />)
    const spy = vi.spyOn(frame().contentWindow as Window, 'postMessage')
    await settle()
    const port = ready()
    await waitFor(() => expect(port.data).toHaveBeenCalledExactlyOnceWith({ type: 'homelander:data', viewer: { signedIn: false }, items: null }))
    expect(spy).not.toHaveBeenCalled()
    expect(callsTo(calls, 'GET /me/data')).toHaveLength(0)
  })

  it('posts nothing to a ready without the nonce of this load, without a port, or from another window', async () => {
    mockApi({ ...publicRoutes, 'GET /me': { body: resident }, 'GET /me/data': { body: items } })
    renderWithProviders(<PageFrame src="/site/index.html" lang="uk" title="Page" />)
    await settle()
    const ports = [ready({ nonce: null }), ready({ nonce: 'f'.repeat(32) }), ready({ nonce: 42 as unknown as string })]
    send(frame().contentWindow, { type: 'homelander:ready', nonce: nonce() })
    const other = fakePort()
    send(window, { type: 'homelander:ready', nonce: nonce() }, [other])
    send(null, { type: 'homelander:ready', nonce: nonce() }, [other])
    await settle()
    for (const p of [...ports, other]) expect(p.postMessage).not.toHaveBeenCalled()
  })

  it('posts residents data once loaded, and again after a language change', async () => {
    mockApi({ ...publicRoutes, 'GET /me': { body: resident }, 'GET /me/data': { body: items } })
    const { rerender } = renderWithProviders(<PageFrame src="/site/index.html" lang="uk" title="Page" />)
    // Ready before the data is loaded: the message follows when it is.
    const port = ready()
    await waitFor(() => expect(port.data).toHaveBeenCalledWith(residentData))
    expect(port.data).toHaveBeenCalledTimes(1)
    rerender(<PageFrame src="/site/index.html" lang="en" title="Page" />)
    expect(port.data).toHaveBeenCalledTimes(2)
  })

  it('stops posting after the frame navigates, until a new ready with the nonce', async () => {
    mockApi({ ...publicRoutes, 'GET /me': { body: resident }, 'GET /me/data': { body: items } })
    const { rerender } = renderWithProviders(<PageFrame src="/site/index.html" lang="uk" title="Page" />)
    await settle()
    const first = ready() // load, then ready: the order the bridge keeps
    await waitFor(() => expect(first.data).toHaveBeenCalledTimes(1))
    rerender(<PageFrame src="/site/index.html" lang="en" title="Page" />)
    expect(first.data).toHaveBeenCalledTimes(2)
    fireEvent.load(frame()) // another load: the frame went to another document
    expect(first.close).toHaveBeenCalled()
    rerender(<PageFrame src="/site/index.html" lang="uk" title="Page" />)
    expect(first.data).toHaveBeenCalledTimes(2)
    // A foreign document cannot answer: it does not know the nonce.
    const foreign = ready({ nonce: null })
    rerender(<PageFrame src="/site/index.html" lang="en" title="Page" />)
    expect(foreign.postMessage).not.toHaveBeenCalled()
    // Our page loaded again (a reload) answers after its load and gets data again.
    const again = ready()
    expect(again.data).toHaveBeenCalledTimes(1)
    rerender(<PageFrame src="/site/index.html" lang="uk" title="Page" />)
    expect(again.data).toHaveBeenCalledTimes(2)
    expect(first.data).toHaveBeenCalledTimes(2)
  })

  it('takes no ready that comes before the frame loads, and one ready per load', async () => {
    mockApi({ ...publicRoutes, 'GET /me': { body: resident }, 'GET /me/data': { body: items } })
    const { rerender } = renderWithProviders(<PageFrame src="/site/index.html" lang="uk" title="Page" />)
    await settle()
    // Ready first, load after: the load may be another document, so that ready is not taken.
    const early = ready({ load: false })
    fireEvent.load(frame())
    rerender(<PageFrame src="/site/index.html" lang="en" title="Page" />)
    await settle()
    expect(early.postMessage).not.toHaveBeenCalled()
    // A ready after the latest load is taken.
    const late = ready({ load: false })
    await waitFor(() => expect(late.data).toHaveBeenCalledTimes(1))
    // A second ready without a new load is not.
    const extra = ready({ load: false })
    rerender(<PageFrame src="/site/index.html" lang="uk" title="Page" />)
    expect(extra.postMessage).not.toHaveBeenCalled()
    expect(late.data).toHaveBeenCalledTimes(2)
  })

  it('tells an admin preview who is looking', async () => {
    mockApi({ ...publicRoutes, 'GET /me': { body: admin }, 'GET /me/data': { body: items } })
    renderWithProviders(<PageFrame src="/site/preview/tok/index.html" lang="uk" title="Page" />)
    await settle()
    const port = ready()
    await waitFor(() => expect(port.data).toHaveBeenCalledWith({ type: 'homelander:data', viewer: { signedIn: true, resident: false, admin: true, homes: [], permissions: ['*'] }, items }))
  })

  it('never loads or posts data for a frame that is not one of our pages', async () => {
    const { calls } = mockApi({ ...publicRoutes, 'GET /me': { body: resident }, 'GET /me/data': { body: items } })
    renderWithProviders(<PageFrame src="https://other.test/index.html" lang="uk" title="Page" />)
    expect(nonce()).toBeNull()
    await settle()
    const port = ready({ nonce: 'x' })
    await settle()
    expect(port.postMessage).not.toHaveBeenCalled()
    expect(callsTo(calls, 'GET /me/data')).toHaveLength(0)
  })

  it('reloads the frame with a new nonce when the viewer logs out', async () => {
    const { calls } = mockApi({ ...publicRoutes, 'GET /me': { body: resident }, 'GET /me/data': { body: items }, 'POST /auth/logout': { status: 204 } })
    function LogoutButton() {
      const logout = useLogout()
      return <button onClick={() => logout.mutate()}>out</button>
    }
    renderWithProviders(<><PageFrame src="/site/index.html" lang="uk" title="Page" /><LogoutButton /></>)
    const first = nonce()
    const port = ready()
    await waitFor(() => expect(port.data).toHaveBeenCalledWith(residentData))
    // Learning who is looking on the first load is not a change: no reload.
    expect(nonce()).toBe(first)
    fireEvent.click(screen.getByRole('button', { name: 'out' }))
    await waitFor(() => expect(nonce()).not.toBe(first))
    expect(framedPage(frame())).toBe('/site/index.html?lang=uk')
    expect(port.close).toHaveBeenCalled()
    expect(callsTo(calls, 'POST /auth/logout')).toHaveLength(1)
    // The fresh page learns it is a guest now.
    const next = ready()
    await waitFor(() => expect(next.data).toHaveBeenCalledWith({ type: 'homelander:data', viewer: { signedIn: false }, items: null }))
    expect(port.data).toHaveBeenCalledTimes(1)
  })

  it('tells the account widget of a guest what to show, in the visitor language', async () => {
    mockApi(publicRoutes)
    const { rerender } = renderWithProviders(<PageFrame src="/site/index.html" lang="uk" title="Page" />)
    await settle()
    const port = ready()
    await waitFor(() => expect(port.account).toHaveBeenCalledOnce())
    const sent = port.account.mock.calls[0][0]
    expect(sent).toMatchObject({ type: 'homelander:account', signedIn: false, admin: false, lang: 'uk',
      labels: { login: 'Увійти', register: 'Зареєструватися' } })
    expect(sent.languages.map((l: { code: string }) => l.code)).toEqual(['uk', 'en'])
    // Nothing names the viewer.
    expect(JSON.stringify(sent)).not.toMatch(/firstName|lastName|phone|"id"/)
    rerender(<PageFrame src="/site/index.html" lang="en" title="Page" />)
    expect(port.account).toHaveBeenCalledTimes(2)
    expect(port.account.mock.calls[1][0].lang).toBe('en')
  })

  it('tells the account widget an admin is signed in, without who', async () => {
    mockApi({ ...publicRoutes, 'GET /me': { body: admin }, 'GET /me/data': { body: items } })
    renderWithProviders(<PageFrame src="/site/index.html" lang="uk" title="Page" />)
    await settle()
    const port = ready()
    await waitFor(() => expect(port.account).toHaveBeenCalledWith(expect.objectContaining({ signedIn: true, admin: true })))
    expect(JSON.stringify(port.account.mock.calls)).not.toContain(admin.firstName)
  })

  it('switches to a language the community uses when the widget asks through its port', async () => {
    mockApi(publicRoutes)
    renderWithProviders(<PageFrame src="/site/index.html" lang="uk" title="Page" />)
    await settle()
    const port = ready()
    await waitFor(() => expect(port.onmessage).not.toBeNull())
    act(() => {
      port.onmessage?.(new MessageEvent('message', { data: { type: 'homelander:set-lang', lang: 'de' } }))
    })
    await settle()
    expect(i18n.language).toBe('uk')
    act(() => {
      port.onmessage?.(new MessageEvent('message', { data: { type: 'homelander:set-lang', lang: 'en' } }))
    })
    await waitFor(() => expect(i18n.language).toBe('en'))
    await act(() => i18n.changeLanguage('uk'))
  })

  it('fills its parent and ignores heights in the full layout', () => {
    renderWithProviders(<PageFrame src="/site/index.html" lang="uk" title="Page" fill />)
    expect(frame().style.height).toBe('100%')
    send(frame().contentWindow, { type: 'homelander:height', height: 900 })
    expect(frame().style.height).toBe('100%')
  })

  it('stays hidden behind a loader until its page says ready', () => {
    renderWithProviders(<PageFrame src="/site/index.html" lang="uk" title="Page" />)
    expect(frame().style.visibility).toBe('hidden')
    expect(screen.getByTestId('page-loading')).toBeInTheDocument()
    fireEvent.load(frame())
    expect(frame().style.visibility).toBe('hidden')
    ready({ load: false })
    expect(frame().style.visibility).toBe('visible')
    expect(screen.queryByTestId('page-loading')).not.toBeInTheDocument()
  })

  it('shows a page that is not ours once it loads', () => {
    renderWithProviders(<PageFrame src="https://example.com/" lang="uk" title="Page" />)
    expect(frame().style.visibility).toBe('hidden')
    fireEvent.load(frame())
    expect(frame().style.visibility).toBe('visible')
  })

  describe('a page that does not show up', () => {
    beforeEach(() => {
      vi.useFakeTimers()
    })
    afterEach(() => {
      vi.useRealTimers()
    })

    it('fails when it loads without a ready (an error answer) and calls onFail', () => {
      const onFail = vi.fn()
      renderWithProviders(<PageFrame src="/site/index.html" lang="uk" title="Page" onFail={onFail} />)
      fireEvent.load(frame())
      act(() => {
        vi.advanceTimersByTime(READY_TIMEOUT_MS - 1)
      })
      expect(onFail).not.toHaveBeenCalled()
      act(() => {
        vi.advanceTimersByTime(1)
      })
      expect(onFail).toHaveBeenCalledOnce()
      expect(screen.queryByTitle('Page')).not.toBeInTheDocument()
    })

    it('fails when it never loads and offers a reload without onFail', () => {
      renderWithProviders(<PageFrame src="/site/index.html" lang="uk" title="Page" />)
      const first = frame().getAttribute('src')
      act(() => {
        vi.advanceTimersByTime(LOAD_TIMEOUT_MS)
      })
      expect(screen.queryByTitle('Page')).not.toBeInTheDocument()
      fireEvent.click(screen.getByRole('button', { name: 'Оновити' }))
      expect(frame().getAttribute('src')).not.toBe(first)
      expect(frame().style.visibility).toBe('hidden')
      ready()
      expect(frame().style.visibility).toBe('visible')
    })

    it('does not fail once shown', () => {
      const onFail = vi.fn()
      renderWithProviders(<PageFrame src="/site/index.html" lang="uk" title="Page" onFail={onFail} />)
      ready()
      act(() => {
        vi.advanceTimersByTime(LOAD_TIMEOUT_MS * 2)
      })
      expect(onFail).not.toHaveBeenCalled()
      expect(frame().style.visibility).toBe('visible')
    })
  })

  it('stays hidden behind a loader until its page says ready', () => {
    renderWithProviders(<PageFrame src="/site/index.html" lang="uk" title="Page" />)
    expect(frame().style.visibility).toBe('hidden')
    expect(screen.getByTestId('page-loading')).toBeInTheDocument()
    fireEvent.load(frame())
    expect(frame().style.visibility).toBe('hidden')
    ready({ load: false })
    expect(frame().style.visibility).toBe('visible')
    expect(screen.queryByTestId('page-loading')).not.toBeInTheDocument()
  })

  it('shows a page that is not ours once it loads', () => {
    renderWithProviders(<PageFrame src="https://example.com/" lang="uk" title="Page" />)
    expect(frame().style.visibility).toBe('hidden')
    fireEvent.load(frame())
    expect(frame().style.visibility).toBe('visible')
  })

  describe('a page that does not show up', () => {
    beforeEach(() => {
      vi.useFakeTimers()
    })
    afterEach(() => {
      vi.useRealTimers()
    })

    it('fails when it loads without a ready (an error answer) and calls onFail', () => {
      const onFail = vi.fn()
      renderWithProviders(<PageFrame src="/site/index.html" lang="uk" title="Page" onFail={onFail} />)
      fireEvent.load(frame())
      act(() => {
        vi.advanceTimersByTime(READY_TIMEOUT_MS - 1)
      })
      expect(onFail).not.toHaveBeenCalled()
      act(() => {
        vi.advanceTimersByTime(1)
      })
      expect(onFail).toHaveBeenCalledOnce()
      expect(screen.queryByTitle('Page')).not.toBeInTheDocument()
    })

    it('fails when it never loads and offers a reload without onFail', () => {
      renderWithProviders(<PageFrame src="/site/index.html" lang="uk" title="Page" />)
      const first = frame().getAttribute('src')
      act(() => {
        vi.advanceTimersByTime(LOAD_TIMEOUT_MS)
      })
      expect(screen.queryByTitle('Page')).not.toBeInTheDocument()
      fireEvent.click(screen.getByRole('button', { name: 'Оновити' }))
      expect(frame().getAttribute('src')).not.toBe(first)
      expect(frame().style.visibility).toBe('hidden')
      ready()
      expect(frame().style.visibility).toBe('visible')
    })

    it('does not fail once shown', () => {
      const onFail = vi.fn()
      renderWithProviders(<PageFrame src="/site/index.html" lang="uk" title="Page" onFail={onFail} />)
      ready()
      act(() => {
        vi.advanceTimersByTime(LOAD_TIMEOUT_MS * 2)
      })
      expect(onFail).not.toHaveBeenCalled()
      expect(frame().style.visibility).toBe('visible')
    })
  })

  it('knows our page URLs', () => {
    expect(isOurPageUrl('/site/index.html')).toBe(true)
    expect(isOurPageUrl('/site/preview/abc.1.x/contacts.html')).toBe(true)
    for (const src of ['//site/index.html', '/sitex/index.html', 'https://other.test/site/index.html', 'site/index.html', '/site/../api/x']) {
      expect(isOurPageUrl(src)).toBe(false)
    }
  })
})

describe('frameHomes', () => {
  it('gives a page where the viewer lives without naming the premise, once per place', () => {
    const r = resident.residencies[0]
    const homes = frameHomes({ ...resident, residencies: [
      { ...r, entranceNumber: 2, entranceName: 'Section 2', floor: 7 },
      { ...r, id: 12, premiseId: 113, number: '13', entranceNumber: 2, entranceName: 'Section 2', floor: 7 },
      { ...r, id: 13, premiseId: 300, number: 'P-4', type: 'parking', floor: null },
    ] })
    expect(homes).toEqual([
      { house: 'House A', entrance: 2, entranceName: 'Section 2', floor: 7, type: 'apartment' },
      { house: 'House A', entrance: null, entranceName: '', floor: null, type: 'parking' },
    ])
    expect(JSON.stringify(homes)).not.toMatch(/"(12|13|P-4)"|premise|number/)
  })
})
