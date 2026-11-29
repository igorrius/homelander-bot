import { screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { SimplePageRead } from '../api/types'
import { i18n, setLocale } from '../i18n'
import uk from '../locales/uk.json'
import { callsTo, mockApi } from '../test/api'
import { publicRoutes } from '../test/fixtures'
import { currentLocation, renderApp } from '../test/render'

const read = (over: Partial<SimplePageRead> = {}): SimplePageRead => ({
  slug: 'rules', title: 'Правила чату', edition: 2, publishedAt: '2026-11-28T10:00:00Z',
  current: { edition: 2, publishedAt: '2026-11-28T10:00:00Z' }, withdrawn: false, lang: 'uk', fallback: false, visibility: 'public',
  html: '<h2 id="r-3">3. Паркування</h2><ol class="pm-ol"><li id="r-3.2"><span class="pm-num">3.2</span> Гості — за воротами</li></ol>',
  outline: [{ id: '3', kind: 'heading', level: 2, text: '3. Паркування' }, { id: '3.2', kind: 'item', level: 2, text: 'Гості — за воротами' }],
  ...over,
})

describe('SimplePageRoute', () => {
  let scroll: ReturnType<typeof vi.spyOn>
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
    // The test setup stubs scrollIntoView on HTMLElement.prototype.
    scroll = vi.spyOn(window.HTMLElement.prototype, 'scrollIntoView')
  })
  afterEach(() => scroll.mockRestore())

  it('shows the title, edition and text', async () => {
    mockApi({ ...publicRoutes, 'GET /p/rules': { body: read() } })
    renderApp('/p/rules')
    expect(await screen.findByRole('heading', { level: 1, name: 'Правила чату' })).toBeInTheDocument()
    expect(screen.getByText(/Редакція 2 ·/)).toBeInTheDocument()
    expect(screen.getByText('Гості — за воротами')).toBeInTheDocument()
    expect(screen.queryByText(/стара редакція/)).not.toBeInTheDocument()
  })

  it('marks an old edition and links to the current one', async () => {
    mockApi({ ...publicRoutes, 'GET /p/rules': { body: read({ edition: 1, current: { edition: 2, publishedAt: '2026-11-28T10:00:00Z' } }) } })
    renderApp('/p/rules?v=1')
    expect(await screen.findByText(/Це стара редакція/)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: uk.simplePage.current })).toHaveAttribute('href', '/p/rules')
  })

  it('marks a withdrawn page', async () => {
    mockApi({ ...publicRoutes, 'GET /p/rules': { body: read({ edition: 1, current: null, withdrawn: true }) } })
    renderApp('/p/rules?v=1')
    expect(await screen.findByText(/знято з публікації/)).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: uk.simplePage.current })).not.toBeInTheDocument()
  })

  it('sends a guest to log in for a residents page, keeping the edition and item', async () => {
    mockApi({ ...publicRoutes, 'GET /p/rules': { status: 401, body: { error: { code: 'needs_login' } } } })
    renderApp('/p/rules?v=1#3.2')
    await waitFor(() => expect(currentLocation()).toBe('/login?next=' + encodeURIComponent('/p/rules?v=1#3.2')))
  })

  it('tells a non-resident the page is for residents', async () => {
    mockApi({ ...publicRoutes, 'GET /p/rules': { status: 403, body: { error: { code: 'residents_only' } } } })
    renderApp('/p/rules')
    expect(await screen.findByText(uk.simplePage.residentsOnly)).toBeInTheDocument()
  })

  it('shows not found for a missing page', async () => {
    mockApi(publicRoutes)
    renderApp('/p/nope')
    expect(await screen.findByText(uk.notFound.title)).toBeInTheDocument()
  })

  it('scrolls to the item in the address', async () => {
    mockApi({ ...publicRoutes, 'GET /p/rules': { body: read() } })
    renderApp('/p/rules#3.2')
    await screen.findByText('Гості — за воротами')
    await waitFor(() => expect(scroll).toHaveBeenCalled())
    expect(scroll.mock.contexts[0]).toBe(document.getElementById('r-3.2'))
  })

  it('copies a link to an item', async () => {
    mockApi({ ...publicRoutes, 'GET /p/rules': { body: read() } })
    const { user } = renderApp('/p/rules?v=2')
    const writeText = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue()
    await screen.findByText('Гості — за воротами')
    await user.click(screen.getAllByRole('button', { name: uk.simplePage.copyLink })[1])
    expect(writeText).toHaveBeenCalledWith(`${window.location.origin}/p/rules?v=2#3.2`)
  })

  it('keeps the edition and item when the language changes', async () => {
    const { calls } = mockApi({ ...publicRoutes, 'GET /p/rules': { body: read({ edition: 1 }) } })
    renderApp('/p/rules?v=1#3.2')
    await screen.findByText('Гості — за воротами')
    expect(callsTo(calls, 'GET /p/rules')[0].query.get('lang')).toBe('uk')
    await i18n.changeLanguage('en')
    await waitFor(() => expect(callsTo(calls, 'GET /p/rules').some((c) => c.query.get('lang') === 'en' && c.query.get('v') === '1')).toBe(true))
    expect(currentLocation()).toBe('/p/rules?v=1#3.2')
  })

  it('says when the text is in another language', async () => {
    mockApi({ ...publicRoutes, 'GET /p/rules': { body: read({ fallback: true, lang: 'uk' }) } })
    await setLocale('en')
    renderApp('/p/rules')
    expect(await screen.findByText(/No translation/)).toBeInTheDocument()
  })
})
