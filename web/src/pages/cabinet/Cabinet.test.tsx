import { screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { i18n, setLocale } from '../../i18n'
import en from '../../locales/en.json'
import uk from '../../locales/uk.json'
import { mockApi } from '../../test/api'
import { admin, myHome, publicRoutes, residentRoutes } from '../../test/fixtures'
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
    const profile = screen.getByTestId('cabinet-profile')
    expect(within(profile).getByText('Olena Test')).toBeInTheDocument()
    expect(within(profile).getByText('+••••••••0002')).toBeInTheDocument()
    expect(within(profile).queryByText('+380500000002')).not.toBeInTheDocument()
    expect(within(profile).getByText(uk.cabinet.profile.linked)).toBeInTheDocument()
    expect(within(profile).getByText(uk.language.uk)).toBeInTheDocument()
    expect(within(profile).getByText(uk.cabinet.profile.hint)).toBeInTheDocument()
    // The community name is in the cabinet header.
    expect(screen.getByTestId('cabinet-header-name')).toHaveTextContent('Тестова громада')
  })

  it('explains an empty home to a user without apartments', async () => {
    mockApi({ ...publicRoutes, 'GET /me': { body: admin }, 'GET /me/home': { body: { homes: [], telegramLinked: false } } })
    renderApp('/my')
    expect(await screen.findByText(uk.cabinet.myHome.empty)).toBeInTheDocument()
    expect(screen.getByText(uk.cabinet.profile.notLinked)).toBeInTheDocument()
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
    const modules = [nav('feed', 'feed', 'news'), nav('polls', 'polls', 'poll'), nav('questionnaires', 'questionnaires', 'form'), nav('projects', 'projects', 'project'), nav('vehicles', 'vehicles', 'car')]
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
      expect(within(bar).getAllByRole('link').map((a) => a.textContent)).toEqual([uk.cabinet.nav.home, uk.cabinet.nav.feed, uk.cabinet.nav.polls, uk.cabinet.nav.questionnaires])
      const more = within(bar).getByRole('button', { name: uk.cabinet.nav.more })
      await user.click(more)
      const sheet = await screen.findByRole('dialog', { name: uk.cabinet.nav.more })
      expect(within(sheet).getByRole('link', { name: uk.cabinet.nav.vehicles })).toHaveAttribute('aria-current', 'page')
      await user.click(within(sheet).getByRole('link', { name: uk.cabinet.nav.projects }))
      await waitFor(() => expect(currentLocation()).toBe('/my/projects'))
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
