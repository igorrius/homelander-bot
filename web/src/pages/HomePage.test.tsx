import { act, fireEvent, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { READY_TIMEOUT_MS } from '../components/PageFrame'
import { i18n } from '../i18n'
import en from '../locales/en.json'
import uk from '../locales/uk.json'
import { mockApi } from '../test/api'
import { publicRoutes, site } from '../test/fixtures'
import { framedPage } from '../test/frame'
import { renderApp } from '../test/render'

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

  it('shows neither the built-in page nor a frame until it knows what is published', async () => {
    mockApi({ ...publicRoutes, 'GET /site': { body: { ...site, pageUrl: '/site/index.html' }, delay: 200 } })
    renderApp('/')
    await new Promise((r) => setTimeout(r, 50))
    expect(screen.queryByText('Привіт')).not.toBeInTheDocument()
    expect(screen.queryByTestId('house')).not.toBeInTheDocument()
    expect(document.querySelector('iframe')).toBeNull()
    await waitFor(() => expect(document.querySelector('iframe')).not.toBeNull())
    expect(screen.queryByText('Привіт')).not.toBeInTheDocument()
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
