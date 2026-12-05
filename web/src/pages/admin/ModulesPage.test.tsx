import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminRoutes, feedModule, pagesModule, penaltiesModule } from '../../test/fixtures'
import { renderApp } from '../../test/render'

describe('ModulesPage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('lists the feed with its name, description, switch and link', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/modules': { body: [feedModule({ updatedAt: '2026-11-27T10:00:00Z', updatedBy: { id: 1, name: 'Adam Admin' } })] } })
    renderApp('/admin/modules')
    const card = await screen.findByTestId('module-feed')
    expect(within(card).getByRole('heading', { name: uk.modules.feed.name })).toBeInTheDocument()
    expect(within(card).getByText(uk.modules.feed.description)).toBeInTheDocument()
    expect(within(card).getByRole('switch')).toBeChecked()
    expect(within(card).getByRole('link', { name: uk.admin.modules.open })).toHaveAttribute('href', '/admin/modules/feed')
    expect(within(card).getByText(/Adam Admin/)).toBeInTheDocument()
  })

  it('puts every module card in one grid, in the order the server gives', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/modules': { body: [feedModule(), penaltiesModule()] } })
    renderApp('/admin/modules')
    const grid = await screen.findByTestId('modules-grid')
    const cards = within(grid).getAllByTestId(/^module-/)
    expect(cards.map((c) => c.dataset.testid)).toEqual(['module-feed', 'module-penalties'])
  })

  it('links every module with an admin page to it, the switch on or off', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/modules': { body: [feedModule(), penaltiesModule(), pagesModule({ enabled: false })] } })
    renderApp('/admin/modules')
    for (const [code, href] of [['feed', '/admin/modules/feed'], ['penalties', '/admin/modules/penalties'], ['pages', '/admin/modules/pages']]) {
      const card = await screen.findByTestId(`module-${code}`)
      expect(within(card).getByRole('link', { name: uk.admin.modules.open })).toHaveAttribute('href', href)
    }
  })

  it('turns the feed off', async () => {
    let feed = feedModule()
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/modules': () => ({ body: [feed] }),
      'PUT /admin/modules/feed': (req) => {
        feed = feedModule({ enabled: (req.body as { enabled: boolean }).enabled })
        return { body: feed }
      },
    })
    const { user } = renderApp('/admin/modules')
    const card = await screen.findByTestId('module-feed')
    await user.click(within(card).getByRole('switch'))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/modules/feed')[0]?.body).toEqual({ enabled: false }))
    await waitFor(() => expect(within(card).getByRole('switch')).not.toBeChecked())
  })

  it('is in the settings menu; the feed is in the community menu while it is on', async () => {
    mockApi(adminRoutes)
    renderApp('/admin/modules')
    const modules = await screen.findByRole('link', { name: uk.admin.nav.modules })
    expect(modules).toHaveAttribute('href', '/admin/modules')
    expect(modules).toHaveAttribute('data-active')
    const feed = await screen.findByRole('link', { name: uk.admin.nav.feed })
    expect(feed).toHaveAttribute('href', '/admin/modules/feed')
    expect(feed).not.toHaveAttribute('data-active')
  })

  it('has no feed menu item while the feed is off', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/modules': { body: [feedModule({ enabled: false })] } })
    renderApp('/admin/modules')
    await screen.findByTestId('module-feed')
    expect(screen.queryByRole('link', { name: uk.admin.nav.feed })).not.toBeInTheDocument()
  })

  it('saves the local network modules may call', async () => {
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/modules': { body: [feedModule()] },
      'GET /admin/module-network': { body: { hosts: ['192.168.1.20:8123'] } },
      'PUT /admin/module-network': (req) => ({ body: req.body }),
    })
    const { user } = renderApp('/admin/modules')
    const card = await screen.findByTestId('local-network')
    expect(within(card).getByText('192.168.1.20:8123')).toBeInTheDocument()
    await user.type(within(card).getByPlaceholderText('192.168.1.20:8123'), 'homeassistant.local{enter}')
    await user.click(within(card).getByRole('button', { name: uk.admin.localNetwork.save }))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/module-network')[0]?.body).toEqual({ hosts: ['192.168.1.20:8123', 'homeassistant.local'] }))
  })
})
