import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../../i18n'
import en from '../../locales/en.json'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminRoutes, adminUser, feedModule, site, userCard } from '../../test/fixtures'
import { renderApp } from '../../test/render'

/** Links inside the page, not the menu (the menu also has "Houses"). */
const main = () => within(screen.getByRole('main'))
/** main() once the panel has loaded. */
const findMain = async () => within(await screen.findByRole('main'))
const pending = adminUser({ status: 'pending_approval', hasTelegram: false })

describe('OverviewPage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('shows the counters with links to the lists', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/summary': { body: { pendingApplications: 2, awaitingActivation: 3, activeUsers: 7 } } })
    renderApp('/admin')
    const pendingRow = await (await findMain()).findByRole('link', { name: new RegExp(uk.admin.overview.stats.pending) })
    expect(pendingRow).toHaveAttribute('href', '/admin/applications')
    expect(within(pendingRow).getByText('2')).toBeInTheDocument()
    const awaiting = screen.getByRole('link', { name: new RegExp(uk.admin.overview.stats.awaiting) })
    expect(awaiting).toHaveAttribute('href', '/admin/users?status=awaiting_activation')
    expect(within(awaiting).getByText('3')).toBeInTheDocument()
    const active = screen.getByRole('link', { name: new RegExp(uk.admin.overview.stats.active) })
    expect(active).toHaveAttribute('href', '/admin/users?status=active')
    expect(within(active).getByText('7')).toBeInTheDocument()
    const houses = main().getByRole('link', { name: new RegExp(uk.admin.overview.stats.houses) })
    expect(houses).toHaveAttribute('href', '/admin/houses')
    expect(await within(houses).findByText('2')).toBeInTheDocument()
  })

  it('lists every queue that waits, and only those', async () => {
    mockApi({
      ...adminRoutes,
      'GET /admin/summary': {
        body: { pendingApplications: 0, awaitingActivation: 0, activeUsers: 1, newChats: 1, pendingProperty: 0, openAppeals: 2, pendingContributions: 0, pendingProposals: 3, agentSiteDrafts: 4, agentPageDrafts: 5, pausedModules: 1 },
      },
    })
    renderApp('/admin')
    const rows = [
      [uk.admin.overview.attention.chats, '/admin/chats', '1'],
      [uk.admin.overview.attention.appeals, '/admin/modules/penalties', '2'],
      [uk.admin.overview.attention.proposals, '/admin/proposals', '3'],
      [uk.admin.overview.attention.siteDrafts, '/admin/site', '4'],
      [uk.admin.overview.attention.pageDrafts, '/admin/modules/pages', '5'],
      [uk.admin.overview.attention.paused, '/admin/modules', '1'],
    ]
    for (const [label, href, n] of rows) {
      const row = await (await findMain()).findByRole('link', { name: new RegExp(label) })
      expect(row).toHaveAttribute('href', href)
      expect(within(row).getByText(n)).toBeInTheDocument()
    }
    expect(main().queryByRole('link', { name: new RegExp(uk.admin.overview.stats.pending) })).toBeNull()
    expect(main().queryByRole('link', { name: new RegExp(uk.admin.overview.attention.property) })).toBeNull()
    expect(screen.queryByText(uk.admin.overview.attention.none)).toBeNull()
  })

  it('keeps the registration link at the top, right after what needs attention', async () => {
    mockApi(adminRoutes)
    renderApp('/admin')
    const invite = await screen.findByTestId('overview-invite')
    expect(await within(invite).findByRole('button', { name: uk.admin.invite.download })).toBeInTheDocument()
    const now = await screen.findByRole('heading', { name: uk.admin.overview.community.title })
    expect(invite.compareDocumentPosition(now) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  })

  it('says all is clear when nothing waits', async () => {
    mockApi(adminRoutes)
    renderApp('/admin')
    expect(await screen.findByText(uk.admin.overview.attention.none)).toBeInTheDocument()
  })

  it('shows apartments with residents and confirmed ownership', async () => {
    mockApi({
      ...adminRoutes,
      'GET /admin/community': { body: { coverage: { apartments: true, premises: 40, covered: 10 }, ownership: { premises: 50, verified: 25, pending: 5, none: 20 } } },
    })
    renderApp('/admin')
    const cov = await (await findMain()).findByRole('link', { name: new RegExp(uk.admin.overview.community.coverage) })
    expect(cov).toHaveAttribute('href', '/admin/stock/reports')
    expect(within(cov).getByText('25%')).toBeInTheDocument()
    expect(within(cov).getByText('10 / 40')).toBeInTheDocument()
    const own = main().getByRole('link', { name: new RegExp(uk.admin.overview.community.ownership) })
    expect(own).toHaveAttribute('href', '/admin/property/report')
    expect(within(own).getByText('50%')).toBeInTheDocument()
  })

  it('leaves out ownership while Property is off and coverage without premises', async () => {
    mockApi(adminRoutes)
    renderApp('/admin')
    await (await findMain()).findByRole('link', { name: new RegExp(uk.admin.overview.stats.active) })
    expect(main().queryByRole('link', { name: new RegExp(uk.admin.overview.community.coverage) })).toBeNull()
    expect(main().queryByRole('link', { name: new RegExp(uk.admin.overview.community.ownership) })).toBeNull()
  })

  it('shows open polls and questionnaires while their modules are on', async () => {
    const poll = { id: 4, question: 'Paint the hall?', count: 'apartment', endsAt: '2026-12-20T10:00:00Z', state: 'open', result: { counts: [1, 0], cast: 3, eligible: 12, passed: null } }
    const q = { id: 7, title: 'Damage survey', endsAt: null, state: 'open', stats: { audience: 30, submitted: 6, drafts: 1 } }
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/modules': { body: [feedModule({ code: 'polls' }), feedModule({ code: 'questionnaires' })] },
      'GET /admin/polls': { body: { items: [poll], total: 1 } },
      'GET /admin/questionnaires': { body: { items: [q], total: 1 } },
    })
    renderApp('/admin')
    expect(await (await findMain()).findByRole('link', { name: 'Paint the hall?' })).toHaveAttribute('href', '/admin/modules/polls/4')
    expect(screen.getByText(uk.admin.polls.list.turnout.apartment.replace('{{voted}}', '3').replace('{{eligible}}', '12'))).toBeInTheDocument()
    expect(await main().findByRole('link', { name: 'Damage survey' })).toHaveAttribute('href', '/admin/modules/questionnaires/7')
    expect(screen.getByText(uk.admin.overview.running.noEnd)).toBeInTheDocument()
    expect(callsTo(calls, 'GET /admin/polls')[0].query.get('tab')).toBe('open')
  })

  it('asks for no polls or questionnaires while their modules are off', async () => {
    const { calls } = mockApi(adminRoutes)
    renderApp('/admin')
    await screen.findByText(uk.admin.overview.attention.none)
    expect(callsTo(calls, 'GET /admin/polls')).toHaveLength(0)
    expect(callsTo(calls, 'GET /admin/questionnaires')).toHaveLength(0)
  })

  it('asks to name the personal data controller until one is named', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/summary': { body: { pendingApplications: 0, awaitingActivation: 0, activeUsers: 1, privacyNoController: true } } })
    renderApp('/admin')
    expect(await screen.findByText(uk.admin.overview.privacy.title)).toBeInTheDocument()
    expect(main().getByRole('link', { name: uk.admin.overview.privacy.open })).toHaveAttribute('href', '/admin/privacy')
  })

  it('counts people who must agree to a changed consent text and reminds them in the bot', async () => {
    const api = mockApi({
      ...adminRoutes,
      'GET /admin/privacy/renewals': { body: { people: 3, reachable: 2, lastReminded: '2026-12-08T10:00:00Z', nextReminder: null } },
      'POST /admin/privacy/renewals/remind': { body: { people: 2 } },
    })
    const { user } = renderApp('/admin')
    const card = within(await screen.findByTestId('consent-renewals'))
    expect(card.getByText(uk.admin.overview.renewals.title.replace('{{count}}', '3'))).toBeInTheDocument()
    await user.click(card.getByRole('button', { name: uk.admin.overview.renewals.remind }))
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(api.calls, 'POST /admin/privacy/renewals/remind')).toHaveLength(1))
  })

  it('lists people who withdrew a consent the community needs, linking to their consents', async () => {
    const people = Array.from({ length: 6 }, (_, i) => ({ id: i + 1, name: `Person ${i + 1}`, purposes: ['Участь у громаді'], at: '2026-12-10T10:00:00Z' }))
    const api = mockApi({ ...adminRoutes, 'GET /admin/privacy/ended': { body: { people } } })
    renderApp('/admin')
    const card = within(await screen.findByTestId('consents-ended'))
    expect(card.getByText(uk.admin.overview.ended.title.replace('{{count}}', '6'))).toBeInTheDocument()
    expect(card.getByRole('link', { name: 'Person 1' })).toHaveAttribute('href', '/admin/users/1?tab=consents')
    expect(card.queryByRole('link', { name: 'Person 6' })).not.toBeInTheDocument()
    expect(card.getByText(uk.admin.overview.ended.more.replace('{{count}}', '1'))).toBeInTheDocument()
    expect(callsTo(api.calls, 'GET /admin/privacy/ended')[0].query.get('lang')).toBe('uk')
  })

  it('hides the renewal card while nobody must agree again', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/privacy/renewals': { body: { people: 0, reachable: 0, lastReminded: null, nextReminder: null } } })
    renderApp('/admin')
    await screen.findByText('http://localhost/register')
    expect(screen.queryByTestId('consent-renewals')).not.toBeInTheDocument()
  })

  it('shows the registration link with its QR code', async () => {
    mockApi(adminRoutes)
    renderApp('/admin')
    expect(await screen.findByText('http://localhost/register')).toBeInTheDocument()
    expect(screen.getByTitle(uk.qr.title)).toBeInTheDocument()
  })

  it('lists what to set up while registration cannot open', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/houses': { body: [] } })
    renderApp('/admin')
    expect(await screen.findByRole('link', { name: new RegExp(uk.admin.overview.setup.house) })).toHaveAttribute('href', '/admin/houses')
    expect(screen.getByText('http://localhost/register')).toBeInTheDocument()
  })

  it('hides the setup list once houses and statuses exist', async () => {
    mockApi(adminRoutes)
    renderApp('/admin')
    await screen.findByText('http://localhost/register')
    await main().findByRole('link', { name: new RegExp(`${uk.admin.overview.stats.houses}\\s*2`) })
    expect(screen.queryByText(uk.admin.overview.setup.title)).toBeNull()
  })

  it('suggests a community name while setting up', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/statuses': { body: [] }, 'GET /site': { body: { ...site, communityName: {} } } })
    renderApp('/admin')
    expect(await screen.findByRole('link', { name: new RegExp(uk.admin.overview.setup.community) })).toHaveAttribute('href', '/admin/site')
  })

  it('does not nag about a blank community name once registration can open', async () => {
    mockApi({ ...adminRoutes, 'GET /site': { body: { ...site, communityName: {} } } })
    renderApp('/admin')
    await screen.findByText('http://localhost/register')
    await main().findByRole('link', { name: new RegExp(`${uk.admin.overview.stats.houses}\\s*2`) })
    expect(screen.queryByText(uk.admin.overview.setup.title)).toBeNull()
  })

  it('approves an application from the overview', async () => {
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/users': { body: { items: [pending], total: 1 } },
      'POST /admin/users/5/approve': { body: userCard({ status: 'awaiting_activation' }) },
    })
    const { user } = renderApp('/admin')
    await user.click(await screen.findByRole('button', { name: uk.admin.applications.approve }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/users/5/approve')).toHaveLength(1))
    expect(callsTo(calls, 'GET /admin/users')[0].query.get('status')).toBe('pending_approval')
    // The newest applications, not the first ones by surname.
    expect(callsTo(calls, 'GET /admin/users')[0].query.get('sort')).toBe('newest')
    expect(screen.getByRole('link', { name: uk.admin.overview.allApplications })).toHaveAttribute('href', '/admin/applications')
  })

  it('still shows the link and placeholders when the counters fail', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/summary': { status: 500, body: { error: { code: 'internal' } } } })
    renderApp('/admin')
    expect(await screen.findByText('http://localhost/register')).toBeInTheDocument()
    const active = screen.getByRole('link', { name: new RegExp(uk.admin.overview.stats.active) })
    expect(await within(active).findByText('—')).toBeInTheDocument()
  })

  it('warns when the address works only on this computer', async () => {
    mockApi({ ...adminRoutes, 'GET /site': { body: { ...site, publicUrlLocal: true } } })
    renderApp('/admin')
    expect(await screen.findByText(uk.admin.overview.localUrl.title)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: uk.admin.overview.localUrl.link })).toHaveAttribute('href', 'https://igorrius.github.io/homelander-bot/uk/no-domain')
  })

  it('links the English guide in English', async () => {
    await i18n.changeLanguage('en')
    // The site's default language would switch the page back to Ukrainian.
    mockApi({ ...adminRoutes, 'GET /site': { body: { ...site, defaultLocale: 'en', publicUrlLocal: true } } })
    renderApp('/admin')
    expect(await screen.findByRole('link', { name: en.admin.overview.localUrl.link })).toHaveAttribute('href', 'https://igorrius.github.io/homelander-bot/no-domain')
  })

  it('no address warning for a public address', async () => {
    mockApi(adminRoutes)
    renderApp('/admin')
    await screen.findByText('http://localhost/register')
    expect(screen.queryByText(uk.admin.overview.localUrl.title)).toBeNull()
  })

  it('shows the address warning together with the setup list', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/houses': { body: [] }, 'GET /site': { body: { ...site, publicUrlLocal: true } } })
    renderApp('/admin')
    expect(await screen.findByText(uk.admin.overview.localUrl.title)).toBeInTheDocument()
    expect(await screen.findByText(uk.admin.overview.setup.title)).toBeInTheDocument()
  })
})
