import { act, fireEvent, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { i18n } from '../i18n'
import uk from '../locales/uk.json'
import { mockApi } from '../test/api'
import { publicRoutes, site } from '../test/fixtures'
import { framedPage } from '../test/frame'
import { currentLocation, renderApp } from '../test/render'

const published = { ...site, pageUrl: '/site/index.html', pages: ['/', '/contacts'] }

describe('SitePageRoute', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('frames a published page at its own address under our header', async () => {
    mockApi({ ...publicRoutes, 'GET /site': { body: published } })
    renderApp('/contacts')
    const frame = (await screen.findAllByTitle('Тестова громада')).find((el) => el.tagName === 'IFRAME')
    expect(framedPage(frame as HTMLIFrameElement)).toBe('/site/contacts.html?lang=uk')
    expect(screen.getByTestId('site-header-name')).toHaveTextContent('Тестова громада')
  })

  it('gives a page of the full layout the whole window, without our header', async () => {
    mockApi({ ...publicRoutes, 'GET /site': { body: { ...published, pageLayout: 'full' } } })
    renderApp('/contacts')
    const frame = (await screen.findAllByTitle('Тестова громада')).find((el) => el.tagName === 'IFRAME') as HTMLIFrameElement
    expect(framedPage(frame)).toBe('/site/contacts.html?lang=uk')
    expect(frame.style.height).toBe('100%')
    expect(screen.getByTestId('full-page')).toContainElement(frame)
    expect(screen.queryByTestId('site-header-name')).not.toBeInTheDocument()
  })

  it('goes to another page in the same frame, the current page on screen until the next is ready', async () => {
    mockApi({ ...publicRoutes, 'GET /site': { body: { ...published, pageLayout: 'full' } } })
    renderApp('/')
    const frame = await waitFor(() => {
      const f = document.querySelector('iframe')
      expect(f).not.toBeNull()
      return f!
    })
    const hl = () => new URL(frame.getAttribute('src') ?? '', 'http://localhost').searchParams.get('hl')
    const say = (source: unknown, data: unknown, ports: unknown[] = []) =>
      act(() => {
        const ev = new MessageEvent('message', { data, source: source as MessageEventSource })
        Object.defineProperty(ev, 'ports', { value: ports })
        window.dispatchEvent(ev)
      })
    fireEvent.load(frame)
    say(frame.contentWindow, { type: 'homelander:ready', nonce: hl() }, [{ postMessage: vi.fn(), close: vi.fn(), onmessage: null }])
    await waitFor(() => expect(screen.queryByTestId('page-loading')).not.toBeInTheDocument())
    say(frame.contentWindow, { type: 'homelander:navigate', path: '/contacts' })
    expect(currentLocation()).toBe('/contacts')
    // The page on screen stays until the next one, loading in a hidden frame of the same component, is ready.
    expect(screen.getByTestId('page-leaving')).toBe(frame)
    const next = [...document.querySelectorAll('iframe')].find((f) => f !== frame)!
    expect(next.getAttribute('src')).toMatch(/^\/site\/contacts\.html\?lang=uk&hl=/)
    expect(next.style.visibility).toBe('hidden')
    expect(screen.queryByTestId('page-loading')).not.toBeInTheDocument()
  })

  it.each([
    ['a page the published version does not have', '/contacts', { ...published, pages: ['/'] }],
    ['nothing published', '/contacts', site],
    ['upper-case address', '/Contacts', published],
  ])('shows not found for %s', async (_, path, body) => {
    mockApi({ ...publicRoutes, 'GET /site': { body } })
    renderApp(path)
    expect(await screen.findByRole('heading', { name: uk.notFound.title })).toBeInTheDocument()
    expect(document.querySelector('iframe')).toBeNull()
  })
})
