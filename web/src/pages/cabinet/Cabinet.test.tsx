import { screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { i18n, setLocale } from '../../i18n'
import en from '../../locales/en.json'
import uk from '../../locales/uk.json'
import type { MyAction } from '../../api/moduleActions'
import { callsTo, mockApi } from '../../test/api'
import { admin, myHome, publicRoutes, residentRoutes, site } from '../../test/fixtures'
import { currentLocation, renderApp } from '../../test/render'

describe('Cabinet', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('sends a guest to log in and back to the same cabinet page', async () => {
    mockApi(publicRoutes)
    renderApp('/my/feed?page=2')
    await waitFor(() => expect(currentLocation()).toBe('/login?next=' + encodeURIComponent('/my/feed?page=2')))
  })

  it('links the help button to the residents\' guide', async () => {
    mockApi(residentRoutes)
    renderApp('/my')
    const help = await screen.findByTestId('help-button')
    expect(help).toHaveAttribute('href', 'https://igorrius.github.io/homelander-bot/uk/residents#my-home')
  })

  it("shows a resident's home and profile", async () => {
    mockApi(residentRoutes)
    renderApp('/my')
    expect(await screen.findByRole('heading', { name: uk.cabinet.myHome.title })).toBeInTheDocument()
    const home = await screen.findByTestId('cabinet-home-11')
    expect(within(home).getByText('House A')).toBeInTheDocument()
    expect(within(home).getByText('1 Test Street')).toBeInTheDocument()
    expect(within(home).getByText('кв. 12')).toBeInTheDocument()
    expect(within(home).getByText('9')).toBeInTheDocument()
    expect(within(home).getByText('3')).toBeInTheDocument()
    expect(within(home).getByText('Власник')).toBeInTheDocument()
    expect(within(home).getByText(/^62,3\s?м²$/)).toBeInTheDocument()
    expect(within(home).getByText(/^34,1\s?м²$/)).toBeInTheDocument()
    expect(within(home).getByText(uk.cabinet.myHome.rooms)).toBeInTheDocument()
    // The home has one row to the Profile; the details are on that page.
    const row = screen.getByTestId('cabinet-profile-link')
    expect(row).toHaveAttribute('href', '/my/profile')
    expect(row).toHaveTextContent('Olena Test')
    // The community name is in the cabinet header; the version is at the bottom, for screenshots of a problem.
    expect(screen.getByTestId('cabinet-header-name')).toHaveTextContent('Тестова громада')
    expect(screen.getByTestId('cabinet-header-name')).not.toHaveTextContent(site.build.version)
    expect(await screen.findByTestId('version-footer')).toHaveTextContent(site.build.version)
    // A plain resident's cabinet: no community statistics.
    expect(screen.queryByText(/охоплення|coverage/i)).not.toBeInTheDocument()
  })

  it('shows the Profile page: the details, then consents and API tokens', async () => {
    mockApi(residentRoutes)
    renderApp('/my/profile')
    const profile = await screen.findByTestId('cabinet-profile')
    expect(within(profile).getByText('Olena Test')).toBeInTheDocument()
    expect(within(profile).getByText('+••••••••0002')).toBeInTheDocument()
    expect(within(profile).queryByText('+380500000002')).not.toBeInTheDocument()
    expect(await within(profile).findByText(uk.cabinet.profile.linked)).toBeInTheDocument()
    expect(within(profile).getByText(uk.language.uk)).toBeInTheDocument()
    expect(within(profile).getByText(uk.cabinet.profile.hint)).toBeInTheDocument()
    expect(screen.getByTestId('my-privacy-link')).toHaveAttribute('href', '/my/privacy')
    expect(screen.getByTestId('my-tokens-link')).toHaveAttribute('href', '/my/tokens')
    expect(screen.getByText(uk.cabinet.profile.tokensHint)).toBeInTheDocument()
  })

  it('explains an empty home to a user without apartments', async () => {
    mockApi({ ...publicRoutes, 'GET /me': { body: { ...admin, resident: true } }, 'GET /me/home': { body: { homes: [], telegramLinked: false } } })
    renderApp('/my')
    expect(await screen.findByText(uk.cabinet.myHome.empty)).toBeInTheDocument()
    expect(screen.getByTestId('cabinet-profile-link')).toBeInTheDocument()
  })

  it('shows a role holder without residency no home card, only the profile', async () => {
    mockApi({ ...publicRoutes, 'GET /me': { body: admin }, 'GET /me/home': { body: { homes: [], telegramLinked: false } } })
    renderApp('/my')
    expect(await screen.findByTestId('cabinet-profile-link')).toBeInTheDocument()
    expect(screen.queryByText(uk.cabinet.myHome.empty)).not.toBeInTheDocument()
  })

  it('shows the entrance of a home in a house with entrances', async () => {
    const home = { ...myHome.homes[0], entranceNumber: 2, entranceName: 'Секція Б' }
    mockApi({ ...residentRoutes, 'GET /me/home': { body: { ...myHome, homes: [home] } } })
    renderApp('/my')
    const block = await screen.findByTestId('cabinet-home-11')
    expect(within(block).getByText(uk.cabinet.myHome.entrance)).toBeInTheDocument()
    expect(within(block).getByText('Секція Б')).toBeInTheDocument()
  })

  it('has navigation to my home and back to the site', async () => {
    mockApi(residentRoutes)
    const { user } = renderApp('/my')
    const nav = await screen.findByRole('navigation', { name: uk.cabinet.nav.label })
    expect(within(nav).getByRole('link', { name: uk.cabinet.nav.home })).toHaveAttribute('href', '/my')
    expect(within(nav).getByRole('link', { name: uk.cabinet.nav.home })).toHaveAttribute('aria-current', 'page')
    await user.click(within(nav).getByRole('link', { name: uk.cabinet.nav.site }))
    await waitFor(() => expect(currentLocation()).toBe('/'))
  })

  describe('on a narrow phone', () => {
    const nav = (code: string, key: string, icon: string) => ({ code, nav: [{ key, path: `/my/${key}`, icon, labelKey: `cabinet.nav.${key}` }] })
    const modules = [nav('feed', 'feed', 'news'), nav('polls', 'polls', 'poll'), nav('projects', 'projects', 'project'), nav('vehicles', 'vehicles', 'car')]
    beforeEach(() => {
      vi.stubGlobal('innerWidth', 360)
    })
    afterEach(() => {
      vi.unstubAllGlobals()
    })

    it('puts the sections that do not fit behind "More"', async () => {
      mockApi({ ...residentRoutes, 'GET /modules': { body: modules } })
      const { user } = renderApp('/my/vehicles')
      const bar = await screen.findByRole('navigation', { name: uk.cabinet.nav.label })
      await within(bar).findByRole('link', { name: uk.cabinet.nav.feed })
      // Two on the left, the cabinet in the middle, one and "More" on the right.
      expect(within(bar).getAllByRole('link').map((a) => a.textContent)).toEqual([uk.cabinet.nav.feed, uk.cabinet.nav.polls, uk.cabinet.nav.home, uk.cabinet.nav.projects])
      expect(within(bar).getByTestId('bar-center')).toHaveAttribute('href', '/my')
      const more = within(bar).getByRole('button', { name: uk.cabinet.nav.more })
      await user.click(more)
      const sheet = await screen.findByRole('dialog', { name: uk.cabinet.nav.more })
      expect(within(sheet).getByRole('link', { name: uk.cabinet.nav.vehicles })).toHaveAttribute('aria-current', 'page')
      await user.click(within(bar).getByRole('link', { name: uk.cabinet.nav.projects }))
      await waitFor(() => expect(currentLocation()).toBe('/my/projects'))
    })
  })

  describe('with the community\'s phone menu', () => {
    const nav = (code: string, icon: string) => ({ code, nav: [{ key: code, path: `/my/${code}`, icon, labelKey: `cabinet.nav.${code}` }] })
    const modules = [nav('feed', 'news'), nav('polls', 'poll')]
    const gates: MyAction[] = [{ module: 'gates', moduleName: { uk: 'Ворота' }, name: 'open', label: { uk: 'Відчинити' }, confirm: true }]
    const withMenu = (center: string, order: string[] = []) => ({ 'GET /site': { body: { ...site, mobileMenu: { center, order } } } })

    it('puts the chosen item in the middle and the rest in the chosen order', async () => {
      mockApi({ ...residentRoutes, 'GET /modules': { body: modules }, ...withMenu('site', ['polls', 'cabinet']) })
      renderApp('/my')
      const bar = await screen.findByRole('navigation', { name: uk.cabinet.nav.label })
      await within(bar).findByRole('link', { name: uk.cabinet.nav.feed })
      expect(within(bar).getByTestId('bar-center')).toHaveAttribute('href', '/')
      expect(within(bar).getAllByRole('link').map((a) => a.textContent)).toEqual([uk.cabinet.nav.polls, uk.cabinet.nav.home, uk.cabinet.nav.site, uk.cabinet.nav.feed])
    })

    it('runs a module action from the middle button after confirming', async () => {
      const { calls } = mockApi({
        ...residentRoutes, ...withMenu('action:gates:open'),
        'GET /me/actions': { body: gates },
        'POST /me/actions/gates/open': { body: { ok: true, text: 'Відчиняю' } },
      })
      const { user } = renderApp('/my')
      const bar = await screen.findByRole('navigation', { name: uk.cabinet.nav.label })
      const center = await within(bar).findByRole('button', { name: 'Відчинити' })
      await user.click(center)
      const dialog = await screen.findByRole('dialog')
      await user.click(within(dialog).getByRole('button', { name: uk.cabinet.actions.yes }))
      expect(await screen.findByTestId('bar-action-result')).toHaveTextContent('Відчинити: Відчиняю')
      expect(callsTo(calls, 'POST /me/actions/gates/open')).toHaveLength(1)
    })

    describe('the installed app', () => {
      beforeEach(() => {
        const real = window.matchMedia
        vi.spyOn(window, 'matchMedia').mockImplementation((q: string) => ({ ...real(q), matches: q.includes('standalone') }))
      })
      afterEach(() => vi.restoreAllMocks())

      it('opens on the page in the middle, and back there from another section', async () => {
        mockApi({ ...residentRoutes, 'GET /modules': { body: modules }, ...withMenu('feed') })
        const { user } = renderApp('/my')
        await waitFor(() => expect(currentLocation()).toBe('/my/feed'))
        const bar = await screen.findByRole('navigation', { name: uk.cabinet.nav.label })
        await user.click(within(bar).getByRole('link', { name: uk.cabinet.nav.home }))
        // Later visits to the cabinet stay there.
        await waitFor(() => expect(currentLocation()).toBe('/my'))
        expect(await screen.findByRole('heading', { name: uk.cabinet.myHome.title })).toBeInTheDocument()
      })

      it('opens on the site when the site is in the middle', async () => {
        mockApi({ ...residentRoutes, ...withMenu('site') })
        renderApp('/my')
        await waitFor(() => expect(currentLocation()).toBe('/'))
      })

      it('opens on the cabinet when the middle is an action or a module that is off', async () => {
        mockApi({ ...residentRoutes, ...withMenu('polls') })
        renderApp('/my')
        expect(await screen.findByRole('heading', { name: uk.cabinet.myHome.title })).toBeInTheDocument()
        expect(currentLocation()).toBe('/my')
      })
    })

    it('stays on the cabinet opened in a browser tab', async () => {
      mockApi({ ...residentRoutes, 'GET /modules': { body: modules }, ...withMenu('feed') })
      renderApp('/my')
      expect(await screen.findByRole('heading', { name: uk.cabinet.myHome.title })).toBeInTheDocument()
      expect(currentLocation()).toBe('/my')
    })

    it('gives the cabinet the middle to a resident who may not use the action', async () => {
      mockApi({ ...residentRoutes, ...withMenu('action:gates:open'), 'GET /me/actions': { body: [] } })
      renderApp('/my')
      const bar = await screen.findByRole('navigation', { name: uk.cabinet.nav.label })
      await waitFor(() => expect(within(bar).getByTestId('bar-center')).toHaveAttribute('href', '/my'))
      expect(within(bar).queryByRole('button', { name: 'Відчинити' })).not.toBeInTheDocument()
    })
  })

  it('shows texts in English', async () => {
    await setLocale('en')
    mockApi(residentRoutes)
    renderApp('/my')
    expect(await screen.findByRole('heading', { name: en.cabinet.myHome.title })).toBeInTheDocument()
    expect(await screen.findByText('Owner')).toBeInTheDocument()
    expect(screen.getByText('62.3 m²')).toBeInTheDocument()
  })

  it('shows a page that does not exist inside the cabinet frame', async () => {
    mockApi({ ...residentRoutes, 'GET /me/home': { body: myHome } })
    renderApp('/my/nothing-here')
    expect(await screen.findByRole('navigation', { name: uk.cabinet.nav.label })).toBeInTheDocument()
    expect(screen.getByText(uk.notFound.title)).toBeInTheDocument()
  })
})
