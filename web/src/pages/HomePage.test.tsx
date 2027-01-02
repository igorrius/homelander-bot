import { act, fireEvent, screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { READY_TIMEOUT_MS } from '../components/PageFrame'
import { resetBootSite } from '../api/public'
import { i18n } from '../i18n'
import en from '../locales/en.json'
import uk from '../locales/uk.json'
import { mockApi } from '../test/api'
import { publicRoutes, residentRoutes, site } from '../test/fixtures'
import { framedPage } from '../test/frame'
import { currentLocation, renderApp } from '../test/render'

describe('HomePage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('draws the quarter from the houses with their floors', async () => {
    mockApi({ ...publicRoutes, 'GET /register/options': { body: { houses: [
      { id: 1, name: 'House A', apartmentFrom: 1, apartmentTo: 9, floors: 16 },
      { id: 2, name: 'House B', apartmentFrom: 10, apartmentTo: 19, floors: null },
      { id: 3, name: 'House C', apartmentFrom: 20, apartmentTo: 29, floors: 5 },
    ], statuses: [] } } })
    renderApp('/')
    expect(await screen.findAllByTestId('house')).toHaveLength(3)
    expect(screen.getByRole('img', { name: /House A.*House B.*House C/ })).toBeInTheDocument()
  })

  it('shows the chosen public data under the quarter', async () => {
    mockApi({
      ...publicRoutes,
      'GET /site': { body: { ...site, homeItems: [{ key: 'office.phone', title: { uk: 'Телефон офісу' } }, { key: 'secret', title: {} }] } },
      'GET /public/data': { body: { 'office.phone': { kind: 'value', type: 'phone', value: '+380 44 000 00 00' } } },
    })
    renderApp('/')
    expect(await screen.findByText('Телефон офісу')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /\+380 44 000 00 00/ })).toHaveAttribute('href', 'tel:+380440000000')
  })

  it('does not load public data when no cards are chosen', async () => {
    const { calls } = mockApi(publicRoutes)
    renderApp('/')
    await screen.findAllByTestId('house')
    expect(calls.some((c) => c.path === '/public/data')).toBe(false)
  })

  it('shows community name, welcome text and illustration for a guest', async () => {
    mockApi(publicRoutes)
    renderApp('/')
    expect(await screen.findByRole('heading', { name: 'Тестова громада' })).toBeInTheDocument()
    expect(screen.getByText('Привіт')).toBeInTheDocument()
    expect(await screen.findAllByTestId('house')).toHaveLength(2)
    expect(screen.getByText('House A', { selector: 'text' })).toBeInTheDocument()
    expect(screen.getByText('House B', { selector: 'text' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: uk.home.login })).toHaveAttribute('href', '/login')
    expect(screen.getByRole('link', { name: uk.home.register })).toHaveAttribute('href', '/register')
    expect(screen.queryByRole('button', { name: uk.home.logout })).not.toBeInTheDocument()
  })

  it('falls back to the default-locale community name', async () => {
    await i18n.changeLanguage('en')
    mockApi({ ...publicRoutes, 'GET /site': { body: { ...site, communityName: { uk: 'Тестова громада' } } } })
    renderApp('/')
    expect(await screen.findByRole('heading', { name: 'Тестова громада' })).toBeInTheDocument()
  })

  it('shows a generic greeting when no community name is set', async () => {
    // The visitor's choice, so the site default language does not switch the page to Ukrainian.
    localStorage.setItem('locale', 'en')
    await i18n.changeLanguage('en')
    mockApi({ ...publicRoutes, 'GET /site': { body: { ...site, communityName: {}, welcomeText: {} } } })
    renderApp('/')
    expect(await screen.findByRole('heading', { name: en.home.title })).toBeInTheDocument()
    expect(screen.getByText(en.home.welcomeDefault)).toBeInTheDocument()
  })

  it('shows the published page in a frame under our header', async () => {
    mockApi({ ...publicRoutes, 'GET /site': { body: { ...site, pageUrl: '/site/index.html' } } })
    renderApp('/')
    const frame = await waitFor(() => {
      const f = document.querySelector('iframe')
      expect(f).not.toBeNull()
      return f!
    })
    expect(frame).toHaveAttribute('title', 'Тестова громада')
    expect(framedPage(frame as HTMLIFrameElement)).toBe('/site/index.html?lang=uk')
    expect(screen.getByTestId('site-header-name')).toHaveTextContent('Тестова громада')
    expect(await screen.findByRole('link', { name: uk.home.login })).toBeInTheDocument()
    expect(screen.queryByText('Привіт')).not.toBeInTheDocument()
    expect(screen.queryByTestId('house')).not.toBeInTheDocument()
  })

  it('gives a published page of the full layout the whole window, without our header', async () => {
    mockApi({ ...publicRoutes, 'GET /site': { body: { ...site, pageUrl: '/site/index.html', pageLayout: 'full' } } })
    renderApp('/')
    const frame = await waitFor(() => {
      const f = document.querySelector('iframe')
      expect(f).not.toBeNull()
      return f!
    })
    expect(framedPage(frame)).toBe('/site/index.html?lang=uk')
    expect(screen.getByTestId('full-page')).toContainElement(frame)
    expect(screen.queryByTestId('site-header-name')).not.toBeInTheDocument()
    expect(screen.queryByText('Привіт')).not.toBeInTheDocument()
  })

  it('keeps the resident bottom bar under the site for a signed-in resident, not for a guest', async () => {
    const full = { 'GET /site': { body: { ...site, pageUrl: '/site/index.html', pageLayout: 'full', mobileMenu: { center: 'site', order: [] } } } }
    mockApi({ ...residentRoutes, ...full })
    const { unmount } = renderApp('/')
    const bar = await screen.findByTestId('site-bottom-bar')
    const nav = within(bar).getByRole('navigation', { name: uk.cabinet.nav.label })
    expect(within(nav).getByTestId('bar-center')).toHaveAttribute('aria-current', 'page')
    expect(within(nav).getByRole('link', { name: uk.cabinet.nav.home })).toHaveAttribute('href', '/my')
    unmount()
    resetBootSite()
    mockApi({ ...publicRoutes, ...full })
    renderApp('/')
    await waitFor(() => expect(document.querySelector('iframe')).not.toBeNull())
    expect(screen.queryByTestId('site-bottom-bar')).not.toBeInTheDocument()
  })

  describe('a session that ended', () => {
    const installed = (on: boolean) => {
      const real = window.matchMedia
      vi.spyOn(window, 'matchMedia').mockImplementation((q: string) => ({ ...real(q), matches: on && q.includes('standalone') }))
    }
    afterEach(() => vi.restoreAllMocks())

    /** The site open to a resident, and how to end their session and come back to the app. */
    async function onSite() {
      let signedIn = true
      mockApi({
        ...residentRoutes,
        'GET /me': () => (signedIn ? residentRoutes['GET /me'] : publicRoutes['GET /me']),
        'POST /auth/logout': () => {
          signedIn = false
          return { status: 204 }
        },
      })
      const app = renderApp('/')
      await screen.findByTestId('site-bottom-bar')
      const comeBack = async () => {
        signedIn = false
        await act(() => app.client.refetchQueries({ queryKey: ['me'] }))
      }
      return { ...app, comeBack }
    }

    it('brings up the sign-in in the installed app, once', async () => {
      installed(true)
      const { comeBack, unmount } = await onSite()
      await comeBack()
      await waitFor(() => expect(currentLocation()).toBe('/login?next=%2F'))
      await screen.findByLabelText(uk.login.phone)
      // The site opened from there stays open for a guest.
      unmount()
      renderApp('/')
      await screen.findByRole('link', { name: uk.home.login })
      expect(currentLocation()).toBe('/')
    })

    it('brings it up too when the app starts anew on the site', async () => {
      installed(true)
      const { unmount } = await onSite()
      unmount()
      mockApi(publicRoutes)
      renderApp('/')
      await waitFor(() => expect(currentLocation()).toBe('/login?next=%2F'))
    })

    it('leaves the site open after signing out on purpose', async () => {
      installed(true)
      const { user } = await onSite()
      await user.click(screen.getByRole('button', { name: /Olena/ }))
      await user.click(await screen.findByRole('menuitem', { name: uk.home.logout }))
      await screen.findByRole('link', { name: uk.home.login })
      expect(currentLocation()).toBe('/')
    })

    it('leaves the site open in a browser', async () => {
      installed(false)
      const { comeBack } = await onSite()
      await comeBack()
      await screen.findByRole('link', { name: uk.home.login })
      expect(currentLocation()).toBe('/')
    })
  })

  it('shows neither the built-in page nor a frame until it knows what is published', async () => {
    mockApi({ ...publicRoutes, 'GET /site': { body: { ...site, pageUrl: '/site/index.html' }, delay: 200 } })
    renderApp('/')
    await new Promise((r) => setTimeout(r, 50))
    expect(screen.queryByText('Привіт')).not.toBeInTheDocument()
    expect(screen.queryByTestId('house')).not.toBeInTheDocument()
    expect(document.querySelector('iframe')).toBeNull()
    // Not even our header: its default title ("Ласкаво просимо") would flash before a full-window page.
    expect(screen.getByTestId('boot-screen')).toBeInTheDocument()
    expect(screen.queryByTestId('site-header-name')).not.toBeInTheDocument()
    expect(screen.queryByText(uk.home.title)).not.toBeInTheDocument()
    await waitFor(() => expect(document.querySelector('iframe')).not.toBeNull())
    expect(screen.queryByText('Привіт')).not.toBeInTheDocument()
  })

  it('starts from the site settings in index.html: the page from the first paint, no wait for the API', async () => {
    const el = document.createElement('script')
    el.id = 'homelander-site'
    el.type = 'application/json'
    el.textContent = JSON.stringify({ ...site, pageUrl: '/site/index.html', pageLayout: 'full',
      pageLoading: { background: '#0b1e33', color: '#f5c518' } })
    document.head.appendChild(el)
    resetBootSite()
    try {
      const { calls } = mockApi({ ...publicRoutes, 'GET /site': { body: site, delay: 5000 } })
      renderApp('/')
      const frame = document.querySelector('iframe')
      expect(frame).not.toBeNull()
      expect(screen.getByTestId('full-page')).toContainElement(frame)
      expect(screen.queryByTestId('site-header-name')).not.toBeInTheDocument()
      expect(screen.queryByText('Привіт')).not.toBeInTheDocument()
      // While the page loads, the window shows the loading screen in the site's colours.
      const loading = screen.getByTestId('page-loading')
      expect(loading.style.getPropertyValue('--hl-boot-bg')).toBe('#0b1e33')
      expect(loading.style.getPropertyValue('--hl-boot-color')).toBe('#f5c518')
      expect(document.getElementById('homelander-site')).toBeNull()
      expect(calls.filter((c) => c.method === 'GET' && c.path === '/site')).toHaveLength(0)
    } finally {
      el.remove()
    }
  })

  it('falls back to the built-in page when the published page does not show up', async () => {
    mockApi({ ...publicRoutes, 'GET /site': { body: { ...site, pageUrl: '/site/index.html' } } })
    renderApp('/')
    const frame = await waitFor(() => {
      const f = document.querySelector('iframe')
      expect(f).not.toBeNull()
      return f!
    })
    vi.useFakeTimers({ shouldAdvanceTime: true })
    try {
      fireEvent.load(frame) // an error answer: it loads, but no bridge says ready
      act(() => {
        vi.advanceTimersByTime(READY_TIMEOUT_MS)
      })
    } finally {
      vi.useRealTimers()
    }
    expect(await screen.findByText('Привіт')).toBeInTheDocument()
    expect(document.querySelector('iframe')).toBeNull()
  })

  it('shows the built-in page when nothing is published', async () => {
    mockApi(publicRoutes)
    renderApp('/')
    expect(await screen.findByText('Привіт')).toBeInTheDocument()
    expect(document.querySelector('iframe')).toBeNull()
  })

  it('applies the site default language when the visitor chose none', async () => {
    mockApi({ ...publicRoutes, 'GET /site': { body: { ...site, defaultLocale: 'en' } } })
    renderApp('/')
    expect(await screen.findByRole('heading', { name: 'Test Community' })).toBeInTheDocument()
  })

  it('keeps the visitor language over the site default', async () => {
    localStorage.setItem('locale', 'uk')
    mockApi({ ...publicRoutes, 'GET /site': { body: { ...site, defaultLocale: 'en' } } })
    renderApp('/')
    expect(await screen.findByRole('heading', { name: 'Тестова громада' })).toBeInTheDocument()
    await waitFor(() => expect(i18n.language).toBe('uk'))
  })
})
