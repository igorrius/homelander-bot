import { screen } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../i18n'
import uk from '../locales/uk.json'
import { mockApi } from '../test/api'
import { publicRoutes, site } from '../test/fixtures'
import { framedPage } from '../test/frame'
import { renderApp } from '../test/render'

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
