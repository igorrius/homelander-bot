import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { admin, adminRoutes, penaltiesModule, publicRoutes, resident } from '../../test/fixtures'
import { renderApp } from '../../test/render'

const toggle = (group: string) => uk.admin.navGroupToggle.replace('{{name}}', group)

describe('AdminLayout', () => {
  beforeEach(async () => {
    localStorage.removeItem('admin-nav-groups')
    await i18n.changeLanguage('uk')
  })

  it('sends a guest to /login', async () => {
    mockApi(publicRoutes)
    renderApp('/admin')
    expect(await screen.findByRole('heading', { name: uk.login.title })).toBeInTheDocument()
  })

  it('sends a resident to /', async () => {
    mockApi({ ...publicRoutes, 'GET /me': { body: resident } })
    renderApp('/admin/users')
    expect(await screen.findByRole('heading', { name: 'Тестова громада' })).toBeInTheDocument()
  })

  it('links the help button to the guide of the current screen', async () => {
    mockApi(adminRoutes)
    renderApp('/admin')
    const help = await screen.findByTestId('help-button')
    expect(help).toHaveAttribute('href', 'https://igorrius.github.io/homelander-bot/uk/guide/#overview')
    expect(help).toHaveAttribute('target', '_blank')
  })

  it('shows a staff member only the pages their permissions open', async () => {
    mockApi({ ...adminRoutes, 'GET /me': { body: { ...admin, permissions: ['feed.publish', 'staff'], roles: [{ id: 2, key: 'editor', name: 'Editor' }] } } })
    renderApp('/admin')
    expect(await screen.findByRole('link', { name: uk.admin.nav.feed })).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: uk.admin.nav.backups })).not.toBeInTheDocument()
    expect(screen.queryByRole('link', { name: uk.admin.nav.users })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: toggle(uk.admin.navGroup.maintenance) })).not.toBeInTheDocument()
  })

  it('tells a staff member a page they may not open is not theirs', async () => {
    mockApi({ ...adminRoutes, 'GET /me': { body: { ...admin, permissions: ['feed.publish', 'staff'], roles: [{ id: 2, key: 'editor', name: 'Editor' }] } } })
    renderApp('/admin/site')
    expect(await screen.findByTestId('no-access')).toHaveTextContent(uk.admin.roles.noAccess.title)
    expect(await screen.findByRole('link', { name: uk.admin.nav.feed })).toBeInTheDocument()
    for (const name of [uk.admin.nav.site, uk.admin.nav.modules, uk.admin.nav.serviceAccounts, uk.admin.nav.audit]) {
      expect(screen.queryByRole('link', { name })).not.toBeInTheDocument()
    }
  })

  it('sends a person without a role to the site', async () => {
    mockApi({ ...adminRoutes, 'GET /me': { body: { ...admin, permissions: [], roles: [] } } })
    renderApp('/admin/users')
    expect(await screen.findByRole('heading', { name: 'Тестова громада' })).toBeInTheDocument()
  })

  it('opens the overview by default', async () => {
    mockApi(adminRoutes)
    renderApp('/admin')
    expect(await screen.findByRole('heading', { name: uk.admin.overview.title })).toBeInTheDocument()
  })

  it('shows the pending counter in the menu', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/summary': { body: { pendingApplications: 3 } } })
    renderApp('/admin')
    const link = await screen.findByRole('link', { name: new RegExp(uk.admin.nav.applications) })
    expect(await within(link).findByText('3')).toBeInTheDocument()
  })

  it('shows the new chats badge under Community', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/summary': { body: { pendingApplications: 0, newChats: 2 } } })
    renderApp('/admin')
    const link = await screen.findByRole('link', { name: new RegExp(uk.admin.nav.chats) })
    expect(await within(link).findByText('2')).toBeInTheDocument()
    expect(link).toHaveAttribute('href', '/admin/chats')
  })

  it('shows badges for open appeals and contributions, and for proposals though their group is folded', async () => {
    mockApi({
      ...adminRoutes,
      'GET /admin/modules': { body: [penaltiesModule({ enabled: true }), { ...penaltiesModule({ enabled: true }), code: 'projects' }] },
      'GET /admin/summary': { body: { pendingApplications: 0, pendingProposals: 4, openAppeals: 5, pendingContributions: 6 } },
    })
    renderApp('/admin')
    for (const [name, n] of [[uk.admin.nav.proposals, '4'], [uk.admin.nav.penalties, '5'], [uk.admin.nav.projects, '6']]) {
      const link = await screen.findByRole('link', { name: new RegExp(name) })
      expect(await within(link).findByText(n)).toBeInTheDocument()
    }
  })

  it('shows Modules with a badge in its folded group while a module is paused', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/summary': { body: { pendingApplications: 0, pausedModules: 2 } } })
    // Not on the Overview, whose own list also names paused modules.
    renderApp('/admin/users')
    const link = await screen.findByRole('link', { name: new RegExp(`^${uk.admin.nav.modules}`) })
    expect(within(link).getByText('2')).toBeInTheDocument()
    await waitFor(() => expect(screen.getByTestId('menu-waiting')).toHaveAttribute('data-waiting', 'true'))
  })

  it('shows Site with the number of agent drafts in its folded group, and only Site', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/summary': { body: { pendingApplications: 0, agentSiteDrafts: 2 } } })
    renderApp('/admin/users')
    const link = await screen.findByRole('link', { name: new RegExp(`^${uk.admin.nav.site}`) })
    expect(within(link).getByText('2')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: toggle(uk.admin.navGroup.community) })).toHaveAttribute('aria-expanded', 'false')
    expect(screen.queryByRole('link', { name: uk.admin.nav.languages })).not.toBeInTheDocument()
  })

  it('asks for the counters again when another page opens', async () => {
    const { calls } = mockApi(adminRoutes)
    const { user } = renderApp('/admin/users')
    await waitFor(() => expect(callsTo(calls, 'GET /admin/summary')).toHaveLength(1))
    await user.click(await screen.findByRole('link', { name: uk.admin.nav.houses }))
    await waitFor(() => expect(callsTo(calls, 'GET /admin/summary')).toHaveLength(2))
  })

  it('marks the folded phone menu when something waits', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/summary': { body: { pendingApplications: 0, pendingProposals: 1 } } })
    renderApp('/admin')
    await waitFor(() => expect(screen.getByTestId('menu-waiting')).toHaveAttribute('data-waiting', 'true'))
  })

  it('leaves the phone menu unmarked when nothing waits', async () => {
    mockApi(adminRoutes)
    renderApp('/admin')
    expect(await screen.findByTestId('menu-waiting')).toHaveAttribute('data-waiting', 'false')
  })

  it('lists service accounts under Modules and integrations', async () => {
    mockApi(adminRoutes)
    renderApp('/admin/service-accounts')
    const link = await screen.findByRole('link', { name: uk.admin.nav.serviceAccounts })
    expect(link).toHaveAttribute('href', '/admin/service-accounts')
  })

  it('opens the metrics dashboard in a new tab', async () => {
    mockApi(adminRoutes)
    const { user } = renderApp('/admin')
    await user.click(await screen.findByRole('button', { name: toggle(uk.admin.navGroup.maintenance) }))
    const link = await screen.findByRole('link', { name: new RegExp(uk.admin.nav.metrics) })
    expect(link).toHaveAttribute('href', '/api/v1/admin/metrics/')
    expect(link).toHaveAttribute('target', '_blank')
  })

  it('groups the menu by task, with the system groups folded', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/modules': { body: [penaltiesModule({ enabled: true })] } })
    renderApp('/admin/users')
    for (const g of [uk.admin.navGroup.residents, uk.admin.navGroup.buildings, uk.admin.navGroup.communication, uk.admin.navGroup.affairs]) {
      expect(await screen.findByRole('button', { name: toggle(g) })).toHaveAttribute('aria-expanded', 'true')
    }
    for (const g of [uk.admin.navGroup.community, uk.admin.navGroup.integrations, uk.admin.navGroup.maintenance]) {
      expect(screen.getByRole('button', { name: toggle(g) })).toHaveAttribute('aria-expanded', 'false')
    }
    expect(screen.queryByRole('link', { name: uk.admin.nav.site })).not.toBeInTheDocument()
  })

  it('unfolds a group and remembers it', async () => {
    mockApi(adminRoutes)
    const { user, unmount } = renderApp('/admin/users')
    await user.click(await screen.findByRole('button', { name: toggle(uk.admin.navGroup.community) }))
    expect(await screen.findByRole('link', { name: uk.admin.nav.languages })).toHaveAttribute('href', '/admin/languages')
    unmount()
    renderApp('/admin/users')
    expect(await screen.findByRole('link', { name: uk.admin.nav.languages })).toBeInTheDocument()
  })

  it('folds a work group too', async () => {
    mockApi(adminRoutes)
    const { user } = renderApp('/admin')
    await user.click(await screen.findByRole('button', { name: toggle(uk.admin.navGroup.buildings) }))
    await waitFor(() => expect(screen.queryByRole('link', { name: uk.admin.nav.stock })).not.toBeInTheDocument())
  })

  it('keeps the group of the current page open', async () => {
    mockApi(adminRoutes)
    renderApp('/admin/statuses')
    expect(await screen.findByRole('link', { name: uk.admin.nav.statuses })).toHaveAttribute('data-active', 'true')
    expect(screen.getByRole('button', { name: toggle(uk.admin.navGroup.community) })).toHaveAttribute('aria-expanded', 'true')
  })

  it('shows a module in the menu only while it is on', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/modules': { body: [penaltiesModule({ enabled: true })] } })
    renderApp('/admin/users')
    expect(await screen.findByRole('link', { name: uk.admin.nav.penalties })).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: uk.admin.nav.polls })).not.toBeInTheDocument()
  })

  it('finds a section by name and opens it', async () => {
    mockApi(adminRoutes)
    const { user } = renderApp('/admin/users')
    await user.click(await screen.findByTestId('admin-search'))
    await user.type(await screen.findByPlaceholderText(uk.admin.search.placeholder), 'Мови')
    await user.click(await screen.findByText(uk.admin.navAbout.languages))
    expect(await screen.findByRole('heading', { name: uk.admin.languages.pageTitle })).toBeInTheDocument()
  })

  it('finds a section by its English name too', async () => {
    mockApi(adminRoutes)
    const { user } = renderApp('/admin/users')
    await user.click(await screen.findByTestId('admin-search'))
    await user.type(await screen.findByPlaceholderText(uk.admin.search.placeholder), 'backups')
    expect(await screen.findByText(uk.admin.navAbout.backups)).toBeInTheDocument()
  })

  it('has an open-site button in the header that opens the home page in a new tab', async () => {
    mockApi(adminRoutes)
    renderApp('/admin/users')
    const link = await screen.findByRole('link', { name: uk.admin.openSite })
    expect(link).toHaveAttribute('href', '/')
    expect(link).toHaveAttribute('target', '_blank')
  })

  it('has a user menu with the resident page and log out', async () => {
    const { calls } = mockApi({ ...adminRoutes, 'POST /auth/logout': { status: 204 } })
    const { user } = renderApp('/admin/users')
    await user.click(await screen.findByRole('button', { name: /Adam Admin/ }))
    expect(await screen.findByRole('menuitem', { name: uk.admin.residentPage })).toHaveAttribute('href', '/')
    await user.click(screen.getByRole('menuitem', { name: uk.home.logout }))
    await waitFor(() => expect(callsTo(calls, 'POST /auth/logout')).toHaveLength(1))
  })

  it('keeps Powered by Homelander in the user menu, not in the sidebar', async () => {
    mockApi(adminRoutes)
    const { user } = renderApp('/admin/users')
    await screen.findByRole('link', { name: uk.admin.nav.users })
    expect(screen.queryByTestId('powered-by')).toBeNull()
    await user.click(await screen.findByRole('button', { name: /Adam Admin/ }))
    const item = await screen.findByRole('menuitem', { name: `${uk.app.poweredBy} Homelander` })
    expect(item).toHaveAttribute('href', 'https://github.com/igorrius/homelander-bot')
    expect(item).toHaveAttribute('target', '_blank')
  })

  it('switches the colour theme from the user menu', async () => {
    mockApi(adminRoutes)
    const { user } = renderApp('/admin/users')
    await user.click(await screen.findByRole('button', { name: /Adam Admin/ }))
    await user.click(await screen.findByRole('menuitem', { name: uk.admin.theme.dark }))
    await waitFor(() => expect(document.documentElement).toHaveAttribute('data-mantine-color-scheme', 'dark'))
    await user.click(await screen.findByRole('button', { name: /Adam Admin/ }))
    await user.click(await screen.findByRole('menuitem', { name: uk.admin.theme.light }))
    await waitFor(() => expect(document.documentElement).toHaveAttribute('data-mantine-color-scheme', 'light'))
  })

  it('redirects to login when a request answers 401', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/users': { status: 401, body: { error: { code: 'unauthorized' } } } })
    renderApp('/admin/applications')
    expect(await screen.findByRole('heading', { name: uk.login.title })).toBeInTheDocument()
  })
})
