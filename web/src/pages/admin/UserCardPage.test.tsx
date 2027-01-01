import { screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import type { UserCard } from '../../api/types'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi, type Route } from '../../test/api'
import { admin as meAdmin, adminPremiseSearch, adminUser, adminRole, adminRoutes, feedModule, houses, labels, penaltiesModule, penalty, residentsRole, roles, site, statuses, userCard } from '../../test/fixtures'
import { currentLocation, renderApp } from '../../test/render'
import { choose, pickPremise } from '../../test/select'

function routes(card: UserCard, extra: Record<string, Route> = {}) {
  return {
    ...adminRoutes,
    'GET /admin/houses': { body: houses },
    'GET /admin/statuses': { body: statuses },
    'GET /admin/users/5': { body: card },
    'GET /admin/premises': adminPremiseSearch,
    ...extra,
  }
}

/** Sets the screen width the card sees: wide shows the menu and a section side by side, a phone one at a time. */
const narrowMatch = window.matchMedia
function screenWidth(wide: boolean) {
  window.matchMedia = (query: string) => ({ ...narrowMatch(query), matches: wide && query.includes('min-width') })
}

/** A section in the card's menu, by its name (and count, when it has one). */
async function section(name: string | RegExp) {
  const nav = await screen.findByRole('navigation', { name: uk.admin.user.sectionsNav })
  return within(nav).findByRole('link', { name })
}

// The button that takes a role away, by the role's name.
const removeRole = (role: string) => uk.admin.user.removeRole.replace('{{role}}', role)
const administrator = uk.admin.user.administrator

/** Takes the role away on the card, confirming in the dialog. */
async function takeRole(user: ReturnType<typeof renderApp>['user'], role: string) {
  await user.click(await screen.findByRole('button', { name: removeRole(role) }))
  await user.click(within(await screen.findByRole('dialog')).getByRole('button', { name: uk.common.confirm }))
}

describe('UserCardPage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
    screenWidth(true)
  })
  afterEach(() => {
    window.matchMedia = narrowMatch
  })

  it('shows the consents and records one signed on paper', async () => {
    const given = { id: 1, purpose: 'users.account', action: 'given', documentId: 3, target: '', via: 'web', byUser: null, evidence: {}, at: '2026-12-01T10:00:00Z' }
    const { calls } = mockApi(routes(userCard(), {
      'GET /admin/users/5/consents': { body: {
        states: [
          { purpose: 'users.account', category: 'account', title: 'Участь у громаді', optional: false, given: true, renewal: false, last: given },
          { purpose: 'projects.contributions', category: 'finance', title: 'Облік внесків', optional: false, given: false, renewal: false, last: null },
        ],
        history: [given],
      } },
      'POST /admin/users/5/consents/paper': { status: 201, body: { ...given, id: 2, purpose: 'projects.contributions', via: 'paper' } },
    }))
    const { user } = renderApp('/admin/users/5?tab=consents')
    expect(await screen.findByText(uk.admin.user.consents.state.given)).toBeInTheDocument()
    expect(screen.getByText(uk.admin.user.consents.state.none)).toBeInTheDocument()
    await choose(user, uk.admin.user.consents.purpose, 'Облік внесків')
    await user.type(screen.getByRole('textbox', { name: uk.admin.user.consents.note }), 'заява №5')
    await user.click(screen.getByRole('button', { name: uk.admin.user.consents.record }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/users/5/consents/paper')).toHaveLength(1))
    expect(callsTo(calls, 'POST /admin/users/5/consents/paper')[0].body).toMatchObject({ purpose: 'projects.contributions', note: 'заява №5' })
  })

  it('lists penalties under modules with a count while the module is on', async () => {
    mockApi(routes(userCard(), {
      'GET /admin/modules': { body: [feedModule(), penaltiesModule({ enabled: true })] },
      'GET /admin/users/5/penalties': { body: { items: [penalty({ person: { ...penalty().person, userId: 5 } })], total: 1 } },
    }))
    const { user } = renderApp('/admin/users/5')
    const tab = await section(new RegExp(uk.admin.user.tabs.penalties))
    expect(within(screen.getByRole('navigation', { name: uk.admin.user.sectionsNav })).getByText(uk.admin.user.sectionGroups.modules)).toBeInTheDocument()
    await waitFor(() => expect(tab.textContent).toContain('1'))
    await user.click(tab)
    expect(await screen.findByText(uk.admin.penalties.kind.mute)).toBeInTheDocument()
    expect(tab).toHaveAttribute('aria-current', 'page')
  })

  it('counts the person\'s cars in the menu while the vehicles module is on', async () => {
    mockApi(routes(userCard(), {
      'GET /admin/modules': { body: [feedModule(), penaltiesModule({ code: 'vehicles', nameKey: 'modules.vehicles.name', enabled: true })] },
      'GET /admin/vehicles': { body: { items: [], total: 2 } },
    }))
    renderApp('/admin/users/5')
    const tab = await section(new RegExp(uk.admin.user.tabs.vehicles))
    await waitFor(() => expect(tab.textContent).toContain('2'))
  })

  it('lists a module page drawn on person cards under modules and opens it for this person', async () => {
    const { calls } = mockApi(routes(userCard(), {
      'GET /me/pages': { body: [{ module: 'gate', moduleName: { uk: 'Ворота' }, name: 'passes', title: { uk: 'Перепустки' }, icon: 'key',
        surfaces: ['person'], card: false }] },
      'GET /me/pages/gate/passes': { body: { blocks: [{ type: 'text', text: 'Дві перепустки' }] } },
    }))
    const { user } = renderApp('/admin/users/5')
    await user.click(await section('Перепустки'))
    expect(await screen.findByText('Дві перепустки')).toBeInTheDocument()
    const open = callsTo(calls, 'GET /me/pages/gate/passes')[0]
    expect(open.query.get('surface')).toBe('person')
    expect(open.query.get('record')).toBe('5')
  })

  it('opens details for a section whose module is off', async () => {
    mockApi(routes(userCard()))
    renderApp('/admin/users/5?tab=penalties')
    expect(await screen.findByLabelText(uk.register.firstName)).toBeVisible()
    expect(await section(uk.admin.user.tabs.details)).toHaveAttribute('aria-current', 'page')
  })

  it('on a phone shows the menu first, then one section with a way back', async () => {
    screenWidth(false)
    mockApi(routes(userCard()))
    const { user } = renderApp('/admin/users/5')
    const history = await section(uk.admin.user.tabs.history)
    expect(screen.getByLabelText(uk.register.firstName)).not.toBeVisible()
    expect(screen.queryByRole('link', { name: uk.admin.user.allSections })).not.toBeInTheDocument()
    await user.click(history)
    expect(currentLocation()).toBe('/admin/users/5?tab=history')
    expect(await screen.findByText(uk.audit.action.user.approved)).toBeVisible()
    expect(screen.queryByRole('navigation', { name: uk.admin.user.sectionsNav })).toBeNull()
    await user.click(screen.getByRole('link', { name: uk.admin.user.allSections }))
    expect(currentLocation()).toBe('/admin/users/5')
    expect(screen.getByRole('navigation', { name: uk.admin.user.sectionsNav })).toBeVisible()
  })

  it('on a phone opens a linked section straight away', async () => {
    screenWidth(false)
    mockApi(routes(userCard()))
    renderApp('/admin/users/5?tab=details')
    expect(await screen.findByLabelText(uk.register.firstName)).toBeVisible()
    expect(screen.getByRole('link', { name: uk.admin.user.allSections })).toBeInTheDocument()
  })

  it('opens the issue page for the user from the penalties tab', async () => {
    const card = userCard()
    card.channels = [{ id: 9, type: 'telegram', externalId: '2000005', username: 'olena_test', linkedAt: '2026-11-21T10:00:00Z' }]
    mockApi(routes(card, {
      'GET /admin/modules': { body: [feedModule(), penaltiesModule({ enabled: true })] },
      'GET /admin/users/5/penalties': { body: { items: [], total: 0 } },
    }))
    renderApp('/admin/users/5?tab=penalties')
    expect(await screen.findByRole('link', { name: uk.admin.penalties.issue.new }))
      .toHaveAttribute('href', '/admin/modules/penalties/new?messenger=telegram&externalId=2000005')
  })

  it('has no penalties section and no modules group while the module is off', async () => {
    mockApi(routes(userCard()))
    renderApp('/admin/users/5')
    await section(uk.admin.user.tabs.details)
    const nav = screen.getByRole('navigation', { name: uk.admin.user.sectionsNav })
    expect(within(nav).queryByRole('link', { name: new RegExp(uk.admin.user.tabs.penalties) })).not.toBeInTheDocument()
    expect(within(nav).queryByText(uk.admin.user.sectionGroups.modules)).not.toBeInTheDocument()
  })

  it("shows and edits the person's labels", async () => {
    const { calls } = mockApi(routes({ ...userCard(), labelIds: [1] }, {
      'GET /admin/labels': { body: labels },
      'PUT /admin/users/5/labels': { status: 204 },
    }))
    const { user } = renderApp('/admin/users/5')
    const section = (await screen.findByRole('heading', { name: uk.admin.user.labels })).closest('.mantine-Card-root') as HTMLElement
    expect(await within(section).findByText('residents')).toBeInTheDocument()
    await user.click(within(section).getByRole('button', { name: uk.admin.user.editLabels }))
    const dialog = await screen.findByRole('dialog')
    await choose(user, uk.admin.labels.title, 'journal')
    await user.keyboard('{Escape}')
    await user.click(within(dialog).getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/users/5/labels')[0]?.body).toEqual({ labelIds: [1, 2] }))
  })

  it('shows the card', async () => {
    mockApi(routes(userCard()))
    renderApp('/admin/users/5?tab=apartments')
    expect(await screen.findByRole('heading', { name: 'Olena Test' })).toBeInTheDocument()
    expect(screen.getByText(uk.userStatus.active)).toBeInTheDocument()
    expect(screen.getAllByText('@olena_test').length).toBeGreaterThan(0)
    const residencies = screen.getByRole('table', { name: uk.admin.user.residencies })
    expect(within(residencies).getByText('House A')).toBeInTheDocument()
    expect(within(residencies).getByRole('link', { name: 'кв. 12' })).toHaveAttribute('href', '/admin/premises/112')
    expect(within(residencies).getByRole('columnheader', { name: uk.admin.user.residencyStatus })).toBeInTheDocument()
  })

  it('opens the details by default on a wide screen', async () => {
    mockApi(routes(userCard()))
    renderApp('/admin/users/5')
    expect(await screen.findByLabelText(uk.register.firstName)).toHaveValue('Olena')
    expect(screen.queryByRole('table', { name: uk.admin.user.residencies })).toBeNull()
  })

  it('falls back to details for an unknown section', async () => {
    mockApi(routes(userCard()))
    renderApp('/admin/users/5?tab=bogus')
    expect(await screen.findByLabelText(uk.register.firstName)).toBeInTheDocument()
  })

  it('keeps the open section in the address', async () => {
    mockApi(routes(userCard()))
    const { user } = renderApp('/admin/users/5')
    await user.click(await section(uk.admin.user.tabs.history))
    expect(await screen.findByText(uk.audit.action.user.approved)).toBeInTheDocument()
    expect(currentLocation()).toBe('/admin/users/5?tab=history')
  })

  it('keeps unsaved edits when the admin looks at another section', async () => {
    mockApi(routes(userCard()))
    const { user } = renderApp('/admin/users/5')
    const first = await screen.findByLabelText(uk.register.firstName)
    await user.clear(first)
    await user.type(first, 'Olha')
    await user.click(await section(uk.admin.user.tabs.history))
    await user.click(await section(uk.admin.user.tabs.details))
    expect(await screen.findByLabelText(uk.register.firstName)).toHaveValue('Olha')
  })

  it('names the remove-apartment dialog', async () => {
    mockApi(routes(userCard()))
    const { user } = renderApp('/admin/users/5?tab=apartments')
    await user.click(await screen.findByRole('button', { name: uk.admin.user.removeResidency }))
    expect(await screen.findByRole('dialog', { name: uk.admin.user.removeResidency })).toBeInTheDocument()
  })

  it('labels the two copy buttons apart', async () => {
    mockApi(routes(userCard({ status: 'awaiting_activation' })))
    renderApp('/admin/users/5')
    expect(await screen.findByRole('button', { name: uk.admin.user.copyPhone })).toBeInTheDocument()
    expect(await screen.findByRole('button', { name: uk.admin.user.copyLink })).toBeInTheDocument()
  })

  it('counts apartments and messengers in the menu', async () => {
    mockApi(routes(userCard()))
    renderApp('/admin/users/5')
    await screen.findByRole('heading', { name: 'Olena Test' })
    expect(await section(new RegExp(`^${uk.admin.user.tabs.apartments}\\s*1$`))).toBeInTheDocument()
    expect(await section(new RegExp(`^${uk.admin.user.tabs.channels}\\s*1$`))).toBeInTheDocument()
  })

  it('offers the bot link to a person who has not activated yet', async () => {
    mockApi(routes(userCard({ status: 'awaiting_activation', hasTelegram: false })))
    renderApp('/admin/users/5')
    expect(await screen.findByText(uk.admin.user.botLink.title)).toBeInTheDocument()
    expect(await screen.findByText('https://t.me/test_bot')).toBeInTheDocument()
    expect(screen.getByTitle(uk.qr.title)).toBeInTheDocument()
  })

  it('shows no bot link to an active person', async () => {
    mockApi(routes(userCard()))
    renderApp('/admin/users/5')
    await screen.findByRole('heading', { name: 'Olena Test' })
    expect(screen.queryByText(uk.admin.user.botLink.title)).toBeNull()
  })

  it('hides the bot link block when the bot link is unknown', async () => {
    mockApi(routes(userCard({ status: 'awaiting_activation' }), { 'GET /site': { body: { ...site, botUrl: '' } } }))
    renderApp('/admin/users/5')
    await screen.findByRole('heading', { name: 'Olena Test' })
    expect(screen.queryByText(uk.admin.user.botLink.title)).toBeNull()
  })

  it('has breadcrumbs back to the users list', async () => {
    mockApi(routes(userCard()))
    renderApp('/admin/users/5')
    await screen.findByRole('heading', { name: 'Olena Test' })
    const main = within(screen.getByRole('main'))
    expect(main.getByRole('link', { name: uk.admin.nav.users })).toHaveAttribute('href', '/admin/users')
  })

  it('titles a nameless person by phone', async () => {
    mockApi(routes(userCard({ firstName: '', lastName: '' })))
    renderApp('/admin/users/5')
    expect(await screen.findByRole('heading', { name: '+380500000002' })).toBeInTheDocument()
  })

  it('saves only changed details', async () => {
    const { calls } = mockApi(routes(userCard(), { 'PATCH /admin/users/5': { body: userCard({ firstName: 'Olha' }) } }))
    const { user } = renderApp('/admin/users/5')
    const first = await screen.findByLabelText(uk.register.firstName)
    await user.clear(first)
    await user.type(first, 'Olha')
    await user.click(screen.getByRole('button', { name: uk.admin.user.saveDetails }))
    await waitFor(() => expect(callsTo(calls, 'PATCH /admin/users/5').map((c) => c.body)).toEqual([{ firstName: 'Olha' }]))
    expect(await screen.findByRole('heading', { name: 'Olha Test' })).toBeInTheDocument()
  })

  it('locks the first admin: no disable button, Administrator not taken', async () => {
    mockApi(routes(userCard({ roles: [adminRole], source: 'bootstrap' })))
    renderApp('/admin/users/5')
    expect(await screen.findByText(uk.admin.user.firstAdminLocked)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: removeRole(administrator) })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: uk.admin.user.disable })).not.toBeInTheDocument()
    expect(screen.getByText(uk.admin.user.firstAdminLocked)).toBeInTheDocument()
  })

  it('hides unlink for the first admin', async () => {
    mockApi(routes(userCard({ roles: [adminRole], source: 'bootstrap' })))
    renderApp('/admin/users/5?tab=channels')
    expect(await screen.findByRole('heading', { name: uk.admin.user.channels })).toBeInTheDocument()
    expect(screen.getAllByText('@olena_test').length).toBeGreaterThan(0)
    expect(screen.queryByRole('button', { name: uk.admin.user.unlink })).not.toBeInTheDocument()
  })

  it('makes a person an Administrator through the role endpoint', async () => {
    const { calls } = mockApi(routes(userCard(), { 'POST /admin/users/5/roles': { body: userCard({ roles: [adminRole] }) } }))
    const { user } = renderApp('/admin/users/5')
    expect(screen.queryByRole('button', { name: removeRole(administrator) })).not.toBeInTheDocument()
    await choose(user, uk.admin.user.addRole, administrator)
    await waitFor(() => expect(callsTo(calls, 'POST /admin/users/5/roles').map((c) => c.body)).toEqual([{ roleId: 1 }]))
    expect(await screen.findByRole('button', { name: removeRole(administrator) })).toBeInTheDocument()
    expect(callsTo(calls, 'PATCH /admin/users/5')).toHaveLength(0)
  })

  it('takes Administrator away and shows the last-admin refusal', async () => {
    const card = userCard({ roles: [adminRole] })
    const { calls } = mockApi(routes(card, { 'DELETE /admin/users/5/roles/1': { status: 409, body: { error: { code: 'last_admin' } } } }))
    const { user } = renderApp('/admin/users/5')
    await takeRole(user, administrator)
    expect(await screen.findByText(uk.errors.last_admin)).toBeInTheDocument()
    expect(callsTo(calls, 'DELETE /admin/users/5/roles/1')).toHaveLength(1)
    expect(screen.getByRole('button', { name: removeRole(administrator) })).toBeInTheDocument()
  })

  it('shows the first-admin refusal of the role endpoint', async () => {
    mockApi(routes(userCard({ roles: [adminRole] }), { 'DELETE /admin/users/5/roles/1': { status: 409, body: { error: { code: 'first_admin' } } } }))
    const { user } = renderApp('/admin/users/5')
    await takeRole(user, administrator)
    expect(await screen.findByText(uk.errors.first_admin)).toBeInTheDocument()
  })

  it('gives a role until a time and changes when a held one ends', async () => {
    const until = new Date('2030-12-31T18:00').toISOString()
    const editor = { id: 2, key: 'editor', name: 'Editor' }
    const { calls } = mockApi(routes(userCard({ roles: [] }), { 'POST /admin/users/5/roles': { body: userCard({ roles: [{ ...editor, until }] }) } }))
    const { user } = renderApp('/admin/users/5')
    await choose(user, uk.admin.user.addRole, 'Editor')
    let dialog = await screen.findByRole('dialog')
    expect(callsTo(calls, 'POST /admin/users/5/roles')).toHaveLength(0)
    await user.type(within(dialog).getByLabelText(uk.admin.user.until), '31.12.2030 18:00')
    await user.click(within(dialog).getByRole('button', { name: uk.admin.user.give }))
    expect(await screen.findByText(/Editor · до 31\.12\./)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: uk.admin.user.untilOf.replace('{{role}}', 'Editor') }))
    dialog = await screen.findByRole('dialog')
    await user.clear(within(dialog).getByLabelText(uk.admin.user.until))
    await user.click(within(dialog).getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/users/5/roles').map((c) => c.body)).toEqual([{ roleId: 2, until }, { roleId: 2 }]))
  })

  it('lists every role held, each with a remove button, and offers the roles not held (never the automatic Residents)', async () => {
    const { calls } = mockApi(routes(userCard({ roles: [adminRole, { id: 2, key: 'editor', name: 'Editor' }] }), {
      'GET /admin/roles': { body: [...roles, residentsRole, { id: 3, key: 'r_polls', name: 'Polls', description: '', system: false, automatic: false, permissions: ['polls.manage'], holders: 0, labelId: null }] },
      'DELETE /admin/users/5/roles/2': { body: userCard({ roles: [adminRole] }) },
    }))
    const { user } = renderApp('/admin/users/5')
    expect(await screen.findByRole('button', { name: removeRole(administrator) })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: removeRole('Editor') })).toBeInTheDocument()
    await user.click(screen.getByRole('combobox', { name: uk.admin.user.addRole }))
    expect((await screen.findAllByRole('option')).map((o) => o.textContent)).toEqual(['Polls'])
    await user.keyboard('{Escape}')
    await takeRole(user, 'Editor')
    await waitFor(() => expect(callsTo(calls, 'DELETE /admin/users/5/roles/2')).toHaveLength(1))
    await waitFor(() => expect(screen.queryByRole('button', { name: removeRole('Editor') })).not.toBeInTheDocument())
  })

  it('lets a staff member give and take only roles their rights cover, never Administrator', async () => {
    const me = { ...meAdmin, roles: [{ id: 4, key: 'r_hr', name: 'HR' }], permissions: ['roles.assign', 'people.view', 'feed.publish', 'staff'] }
    mockApi({ ...routes(userCard({ roles: [{ id: 2, key: 'editor', name: 'Editor' }] }), {
      'GET /admin/roles': { body: [...roles,
        { id: 3, key: 'r_polls', name: 'Polls', description: '', system: false, automatic: false, permissions: ['polls.manage'], holders: 0, labelId: null },
        { id: 5, key: 'r_news', name: 'News', description: '', system: false, automatic: false, permissions: ['feed.publish'], holders: 0, labelId: null }] },
    }), 'GET /me': { body: me } })
    const { user } = renderApp('/admin/users/5')
    expect(await screen.findByRole('button', { name: removeRole('Editor') })).toBeInTheDocument()
    await user.click(screen.getByRole('combobox', { name: uk.admin.user.addRole }))
    expect((await screen.findAllByRole('option')).map((o) => o.textContent)).toEqual(['News'])
  })

  it('offers no remove button for a role the viewer does not cover', async () => {
    const me = { ...meAdmin, roles: [{ id: 4, key: 'r_hr', name: 'HR' }], permissions: ['roles.assign', 'people.view', 'staff'] }
    mockApi({ ...routes(userCard({ roles: [{ id: 2, key: 'editor', name: 'Editor' }] })), 'GET /me': { body: me } })
    renderApp('/admin/users/5')
    expect(await screen.findByText('Editor')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: removeRole('Editor') })).not.toBeInTheDocument()
    expect(screen.queryByRole('combobox', { name: uk.admin.user.addRole })).not.toBeInTheDocument()
  })

  it('lets an Administrator change their own roles, all but Administrator', async () => {
    const own = userCard({ id: 1, firstName: 'Adam', lastName: 'Admin', roles: [adminRole, { id: 2, key: 'editor', name: 'Editor' }] })
    mockApi(routes(own, { 'GET /admin/users/1': { body: own }, 'GET /admin/roles': { body: [...roles,
      { id: 5, key: 'r_board', name: 'Board', description: '', system: false, automatic: false, permissions: ['feed.publish'], holders: 0, labelId: null }] } }))
    const { user } = renderApp('/admin/users/1')
    expect(await screen.findByRole('button', { name: removeRole('Editor') })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: removeRole(administrator) })).not.toBeInTheDocument()
    await user.click(screen.getByRole('combobox', { name: uk.admin.user.addRole }))
    expect((await screen.findAllByRole('option')).map((o) => o.textContent)).toEqual(['Board'])
  })

  it('changes no roles on your own card without Administrator', async () => {
    const me = { ...meAdmin, roles: [{ id: 2, key: 'editor', name: 'Editor' }], permissions: ['roles.assign', 'people.view', 'feed.publish', 'staff'] }
    const own = userCard({ id: 1, firstName: 'Adam', lastName: 'Admin', roles: [{ id: 2, key: 'editor', name: 'Editor' }] })
    mockApi({ ...routes(own, { 'GET /admin/users/1': { body: own } }), 'GET /me': { body: me } })
    renderApp('/admin/users/1')
    expect(await screen.findByRole('heading', { name: 'Adam Admin' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: removeRole('Editor') })).not.toBeInTheDocument()
    expect(screen.queryByRole('combobox', { name: uk.admin.user.addRole })).not.toBeInTheDocument()
  })

  it('shows residency and roles as facts, with no resident switch', async () => {
    mockApi(routes(userCard({ resident: true, roles: [{ id: 2, key: 'editor', name: 'Editor' }] })))
    renderApp('/admin/users/5')
    expect(await screen.findByText('Editor')).toBeInTheDocument()
    expect(screen.getAllByText(uk.admin.user.resident).length).toBeGreaterThan(0)
    expect(screen.queryByRole('switch', { name: uk.admin.user.resident })).toBeNull()
  })

  it('keeps a staff member away from roles and from accounts with more rights', async () => {
    mockApi({ ...routes(userCard({ roles: [adminRole] })), 'GET /me': { body: { ...meAdmin, roles: [{ id: 2, key: 'editor', name: 'Editor' }],
      permissions: ['people.manage', 'people.view', 'staff'] } } })
    renderApp('/admin/users/5')
    expect(await screen.findByText(uk.admin.roles.lockedForStaff)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: removeRole(administrator) })).not.toBeInTheDocument()
    expect(screen.queryByRole('combobox', { name: uk.admin.user.addRole })).not.toBeInTheDocument()
    expect(screen.queryByRole('switch', { name: uk.admin.user.isMcp })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: uk.admin.user.disable })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: uk.admin.user.saveDetails })).not.toBeInTheDocument()
  })

  it('shows a viewer with people.view only the card, without changes', async () => {
    mockApi({ ...routes(userCard()), 'GET /me': { body: { ...meAdmin, roles: [{ id: 2, key: 'viewer', name: 'Viewer' }],
      permissions: ['people.view', 'staff'] } } })
    renderApp('/admin/users/5')
    expect(await screen.findByRole('heading', { name: 'Olena Test' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: uk.admin.user.saveDetails })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: uk.admin.user.disable })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: uk.admin.user.editLabels })).not.toBeInTheDocument()
    expect(screen.queryByRole('combobox', { name: uk.admin.user.addRole })).not.toBeInTheDocument()
    const nav = await screen.findByRole('navigation', { name: uk.admin.user.sectionsNav })
    expect(within(nav).queryByRole('link', { name: uk.admin.user.tabs.consents })).toBeNull()
  })

  it('unlinks Telegram after confirmation', async () => {
    const after = { ...userCard({ status: 'awaiting_activation', hasTelegram: false }), channels: [] }
    const { calls } = mockApi(routes(userCard(), { 'DELETE /admin/users/5/channels/9': { body: after } }))
    const { user } = renderApp('/admin/users/5?tab=channels')
    await user.click(await screen.findByRole('button', { name: uk.admin.user.unlink }))
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    expect(await screen.findByText(uk.userStatus.awaiting_activation)).toBeInTheDocument()
    expect(callsTo(calls, 'DELETE /admin/users/5/channels/9')).toHaveLength(1)
  })

  it('approves a pending user', async () => {
    const { calls } = mockApi(
      routes(userCard({ status: 'pending_approval' }), { 'POST /admin/users/5/approve': { body: userCard({ status: 'awaiting_activation' }) } }),
    )
    const { user } = renderApp('/admin/users/5')
    expect(screen.queryByRole('button', { name: uk.admin.user.disable })).not.toBeInTheDocument()
    await user.click(await screen.findByRole('button', { name: uk.admin.user.approve }))
    expect(await screen.findByText(uk.userStatus.awaiting_activation)).toBeInTheDocument()
    expect(callsTo(calls, 'POST /admin/users/5/approve')).toHaveLength(1)
  })

  it('activates a person without Telegram after confirmation', async () => {
    const waiting = { ...userCard({ status: 'awaiting_activation', hasTelegram: false }), channels: [] }
    const after = { ...userCard({ hasTelegram: false }), channels: [] }
    const { calls } = mockApi(routes(waiting, { 'POST /admin/users/5/activate': { body: after } }))
    const { user } = renderApp('/admin/users/5')
    await user.click(await screen.findByRole('button', { name: uk.admin.user.activate }))
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    expect(await screen.findByText(uk.admin.user.activatedManually)).toBeInTheDocument()
    expect(callsTo(calls, 'POST /admin/users/5/activate')).toHaveLength(1)
    expect(screen.queryByRole('button', { name: uk.admin.user.activate })).toBeNull()
    expect(await screen.findByText(uk.admin.user.adminNeedsMessenger)).toBeInTheDocument()
  })

  it('offers no activation without Telegram to an admin', async () => {
    mockApi(routes({ ...userCard({ status: 'awaiting_activation', roles: [adminRole], hasTelegram: false }), channels: [] }))
    renderApp('/admin/users/5')
    await screen.findByRole('heading', { name: 'Olena Test' })
    expect(screen.queryByRole('button', { name: uk.admin.user.activate })).toBeNull()
  })

  it('enables a disabled user and hides disable', async () => {
    const { calls } = mockApi(routes(userCard({ status: 'disabled' }), { 'POST /admin/users/5/enable': { body: userCard() } }))
    const { user } = renderApp('/admin/users/5')
    await user.click(await screen.findByRole('button', { name: uk.admin.user.enable }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/users/5/enable')).toHaveLength(1))
    expect(await screen.findByRole('button', { name: uk.admin.user.disable })).toBeInTheDocument()
  })

  it('disables an active user after confirmation', async () => {
    const { calls } = mockApi(routes(userCard(), { 'POST /admin/users/5/disable': { body: userCard({ status: 'disabled' }) } }))
    const { user } = renderApp('/admin/users/5')
    await user.click(await screen.findByRole('button', { name: uk.admin.user.disable }))
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/users/5/disable')).toHaveLength(1))
  })

  it('adds a residency', async () => {
    const { calls } = mockApi(routes(userCard(), { 'POST /admin/users/5/residencies': { status: 201, body: userCard() } }))
    const { user } = renderApp('/admin/users/5?tab=apartments')
    await user.click(await screen.findByRole('button', { name: uk.admin.user.addResidency }))
    await pickPremise(user, uk.admin.user.premise, '12', 'House B · кв. 12')
    await choose(user, uk.admin.user.residencyStatus, 'Орендар')
    await user.click(screen.getByRole('button', { name: uk.admin.user.saveResidency }))
    await waitFor(() =>
      expect(callsTo(calls, 'POST /admin/users/5/residencies').map((c) => c.body)).toEqual([{ premiseId: 212, statusId: 2 }]),
    )
  })

  it('edits a residency', async () => {
    const { calls } = mockApi(routes(userCard(), { 'PATCH /admin/residencies/11': { body: userCard() } }))
    const { user } = renderApp('/admin/users/5?tab=apartments')
    await user.click(await screen.findByRole('button', { name: uk.admin.user.editResidency }))
    const box = await screen.findByRole('combobox', { name: uk.admin.user.premise })
    expect(box).toHaveValue('House A · кв. 12')
    await user.clear(box)
    await pickPremise(user, uk.admin.user.premise, '120', 'House A · кв. 120')
    await user.click(screen.getByRole('button', { name: uk.admin.user.saveResidency }))
    await waitFor(() =>
      expect(callsTo(calls, 'PATCH /admin/residencies/11').map((c) => c.body)).toEqual([{ premiseId: 120, statusId: 1 }]),
    )
  })

  it('removes a residency after confirmation', async () => {
    const { calls } = mockApi(routes(userCard(), { 'DELETE /admin/residencies/11': { body: { ...userCard(), residencies: [] } } }))
    const { user } = renderApp('/admin/users/5?tab=apartments')
    await user.click(await screen.findByRole('button', { name: uk.admin.user.removeResidency }))
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'DELETE /admin/residencies/11')).toHaveLength(1))
  })

  it('shows not found for a missing user', async () => {
    mockApi(routes(userCard()))
    renderApp('/admin/users/99')
    expect(await screen.findByText(uk.errors.not_found)).toBeInTheDocument()
  })

  it('clears a refused flag error after a later action succeeds', async () => {
    mockApi(
      routes(userCard({ status: 'pending_approval', roles: [adminRole] }), {
        'DELETE /admin/users/5/roles/1': { status: 409, body: { error: { code: 'last_admin' } } },
        'POST /admin/users/5/approve': { body: userCard({ status: 'awaiting_activation', roles: [adminRole] }) },
      }),
    )
    const { user } = renderApp('/admin/users/5')
    await takeRole(user, administrator)
    expect(await screen.findByText(uk.errors.last_admin)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: uk.admin.user.approve }))
    expect(await screen.findByText(uk.userStatus.awaiting_activation)).toBeInTheDocument()
    expect(screen.queryByText(uk.errors.last_admin)).not.toBeInTheDocument()
  })

  it("does not carry one user's errors to another user's cached card", async () => {
    const other = userCard({ id: 1, firstName: 'Adam', lastName: 'Admin', roles: [adminRole] })
    mockApi(
      routes(userCard({ roles: [adminRole] }), {
        'GET /admin/users/1': { body: other },
        'DELETE /admin/users/5/roles/1': { status: 409, body: { error: { code: 'last_admin' } } },
      }),
    )
    const { user } = renderApp('/admin/users/1?tab=history')
    expect(await screen.findByRole('heading', { name: 'Adam Admin' })).toBeInTheDocument()
    // Card 1 lists an audit entry targeting user 5; open it, fail a change there, then go back.
    await user.click(screen.getByRole('link', { name: 'Olena Test' }))
    await takeRole(user, administrator)
    expect(await screen.findByText(uk.errors.last_admin)).toBeInTheDocument()
    await user.click(await section(uk.admin.user.tabs.history))
    await user.click((await screen.findAllByRole('link', { name: 'Adam Admin' }))[0])
    expect(await screen.findByRole('heading', { name: 'Adam Admin' })).toBeInTheDocument()
    expect(screen.queryByText(uk.errors.last_admin)).not.toBeInTheDocument()
  })

  it('offers the MCP switch only to an admin', async () => {
    const { calls } = mockApi(routes(userCard({ roles: [adminRole], isMcp: false }), { 'PATCH /admin/users/5': { body: userCard({ roles: [adminRole], isMcp: true }) } }))
    const { user } = renderApp('/admin/users/5')
    const sw = await screen.findByRole('switch', { name: uk.admin.user.isMcp })
    expect(sw).not.toBeDisabled()
    await user.click(sw)
    await waitFor(() => expect(callsTo(calls, 'PATCH /admin/users/5').map((c) => c.body)).toEqual([{ isMcp: true }]))
  })

  it('shows MCP off and disabled for a non-admin', async () => {
    mockApi(routes(userCard({ roles: [], isMcp: true })))
    renderApp('/admin/users/5')
    const sw = await screen.findByRole('switch', { name: uk.admin.user.isMcp })
    expect(sw).toBeDisabled()
    expect(sw).not.toBeChecked()
  })

  it('revokes a connected agent after confirmation', async () => {
    const card = { ...userCard({ roles: [adminRole], isMcp: true }), mcpGrants: [{ id: 3, clientName: 'Claude', createdAt: '2026-11-25T10:00:00Z', lastUsedAt: null, scopes: ['read', 'data', 'pages'] }] }
    const { calls } = mockApi(routes(card, { 'DELETE /admin/users/5/mcp-grants/3': { body: { ...card, mcpGrants: [] } } }))
    const { user } = renderApp('/admin/users/5?tab=channels')
    expect(await screen.findByRole('heading', { name: uk.admin.user.agents.title })).toBeInTheDocument()
    expect(screen.getByText('Claude')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: uk.admin.user.agents.revoke }))
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'DELETE /admin/users/5/mcp-grants/3')).toHaveLength(1))
  })

  it('narrows what a connected agent may do', async () => {
    const grant = { id: 3, clientName: 'Claude', createdAt: '2026-11-25T10:00:00Z', lastUsedAt: null, scopes: ['read', 'data', 'pages'] }
    const card = { ...userCard({ roles: [adminRole], isMcp: true }), mcpGrants: [grant] }
    const narrowed = { ...card, mcpGrants: [{ ...grant, scopes: ['read', 'pages'] }] }
    const { calls } = mockApi(routes(card, { 'PATCH /admin/users/5/mcp-grants/3': { body: narrowed } }))
    const { user } = renderApp('/admin/users/5?tab=channels')
    const read = await screen.findByRole('checkbox', { name: uk.oauth.scope.read })
    expect(read).toBeChecked()
    expect(read).toBeDisabled()
    expect(screen.getByText(uk.admin.user.agents.scopesHint)).toBeInTheDocument()
    await user.click(screen.getByRole('checkbox', { name: uk.oauth.scope.data }))
    await waitFor(() => expect(callsTo(calls, 'PATCH /admin/users/5/mcp-grants/3').map((c) => c.body)).toEqual([{ scopes: ['read', 'pages'] }]))
    await waitFor(() => expect(screen.queryByRole('checkbox', { name: uk.oauth.scope.data })).toBeNull())
  })

  it('shows an admin how to connect an agent on their own card', async () => {
    const own = { ...userCard({ id: 1, firstName: 'Adam', lastName: 'Admin', roles: [adminRole], isMcp: true }), mcpGrants: [] }
    mockApi({ ...routes(own), 'GET /admin/users/1': { body: own } })
    renderApp('/admin/users/1?tab=channels')
    const url = `${window.location.origin}/mcp`
    expect(await screen.findByRole('heading', { name: uk.admin.user.connect.title })).toBeInTheDocument()
    expect(screen.getByText(url)).toBeInTheDocument()
    expect(screen.getByText(`claude mcp add --transport http homelander ${url}`)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: uk.admin.user.connect.copyUrl })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: uk.admin.user.connect.copyCommand })).toBeInTheDocument()
    expect(screen.queryByText(uk.admin.user.connect.turnOnFirst)).toBeNull()
    expect(screen.getByText(uk.admin.user.connect.chatgptTitle)).toBeInTheDocument()
    expect(screen.getByText(uk.admin.user.connect.chatgpt1)).toBeInTheDocument()
    expect(screen.getByText(uk.admin.user.connect.chatgpt3)).toBeInTheDocument()
  })

  it('lists connected agents above the connection instructions', async () => {
    const own = { ...userCard({ id: 1, firstName: 'Adam', lastName: 'Admin', roles: [adminRole], isMcp: true }), mcpGrants: [] }
    mockApi({ ...routes(own), 'GET /admin/users/1': { body: own } })
    renderApp('/admin/users/1?tab=channels')
    const connect = await screen.findByRole('heading', { name: uk.admin.user.connect.title })
    const agents = screen.getByRole('heading', { name: uk.admin.user.agents.title })
    expect(agents.compareDocumentPosition(connect) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  })

  it('asks the admin to turn MCP on first', async () => {
    const own = { ...userCard({ id: 1, firstName: 'Adam', lastName: 'Admin', roles: [adminRole], isMcp: false }), mcpGrants: [] }
    mockApi({ ...routes(own), 'GET /admin/users/1': { body: own } })
    renderApp('/admin/users/1?tab=channels')
    expect(await screen.findByText(uk.admin.user.connect.turnOnFirst)).toBeInTheDocument()
  })

  it("does not show connection steps on another user's card", async () => {
    mockApi(routes(userCard({ roles: [adminRole], isMcp: true })))
    renderApp('/admin/users/5?tab=channels')
    expect(await screen.findByRole('heading', { name: uk.admin.user.agents.title })).toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: uk.admin.user.connect.title })).toBeNull()
  })
  it('marks a person as moved out', async () => {
    const after = userCard({ status: 'disabled', resident: false })
    const { calls } = mockApi(routes(userCard(), { 'POST /admin/users/5/move-out': { body: after } }))
    const { user } = renderApp('/admin/users/5')
    await user.click(await screen.findByRole('button', { name: uk.admin.user.leave.moveOut }))
    await user.click(await screen.findByRole('button', { name: uk.admin.user.leave.moveOutConfirm }))
    expect(await screen.findByText(uk.userStatus.disabled)).toBeInTheDocument()
    expect(callsTo(calls, 'POST /admin/users/5/move-out')[0]?.body).toEqual({ ownershipEnd: '' })
  })

  it('erases the data of a person who asked', async () => {
    const asked = userCard({ eraseRequestedAt: '2026-12-10T10:00:00Z' })
    const erased = userCard({ status: 'disabled', firstName: '', lastName: '', phone: '#5', erasedAt: '2026-12-12T10:00:00Z' })
    const { calls } = mockApi(routes(asked, { 'POST /admin/users/5/erase': { body: erased } }))
    const { user } = renderApp('/admin/users/5')
    const request = await screen.findByTestId('erase-request')
    expect(within(request).getByText(uk.admin.user.leave.requestTitle)).toBeInTheDocument()
    await user.click(within(request).getByRole('button', { name: uk.admin.user.leave.erase }))
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    expect(await screen.findByTestId('erased')).toBeInTheDocument()
    expect(callsTo(calls, 'POST /admin/users/5/erase')).toHaveLength(1)
    expect(screen.queryByRole('button', { name: uk.admin.user.enable })).toBeNull()
    expect(screen.queryByRole('button', { name: uk.admin.user.leave.moveOut })).toBeNull()
  })

  it('merges a duplicate into the account to keep, after a preview', async () => {
    const report = {
      from: { id: 5, name: 'Olena Test', phone: '+380500000005', status: 'active' },
      into: { id: 7, name: 'Olena Kept', phone: '+380500000007', status: 'active' },
      moves: { residencies: 1, residenciesKept: 0, roles: 0, rolesKept: 0, labels: 0, owners: 2, poas: 0, vehicles: 0, vehiclesKept: 0, pets: 0,
        requests: 0, requestFollows: 0, requestAssigned: 0, projectTeam: 0, fieldValues: 0, fieldValuesKept: 0, signIdentity: false,
        ballots: 0, ballotsDropped: 1, responses: 0, responsesDropped: 0 },
      channels: { telegram: 'unlinked' }, note: false, noteKept: false,
    }
    const merged = userCard({ status: 'disabled', phone: '#5', mergedInto: 7, mergedAt: '2026-12-21T10:00:00Z' })
    let card = userCard()
    const { calls } = mockApi({
      ...routes(card),
      'GET /admin/users/5': () => ({ body: card }),
      'GET /admin/users': { body: { items: [adminUser({ id: 7, firstName: 'Olena', lastName: 'Kept', phone: '+380500000007' })], total: 1 } },
      'GET /admin/users/5/merge': { body: report },
      'POST /admin/users/5/merge': () => { card = merged; return { body: report } },
    })
    const { user } = renderApp('/admin/users/5')
    await user.click(await screen.findByRole('button', { name: uk.admin.user.merge.button }))
    const dialog = await screen.findByRole('dialog')
    await choose(user, uk.admin.user.merge.pick, /Olena Kept/)
    const shown = await within(dialog).findByTestId('merge-report')
    expect(within(shown).getByText(uk.admin.user.merge.move.owners.replace('{{count}}', '2'))).toBeInTheDocument()
    expect(within(shown).getByText(uk.admin.user.merge.move.ballotsDropped.replace('{{count}}', '1'))).toBeInTheDocument()
    expect(callsTo(calls, 'GET /admin/users/5/merge')[0]?.query.get('into')).toBe('7')
    await user.click(within(dialog).getByRole('button', { name: uk.admin.user.merge.confirm }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/users/5/merge')[0]?.body).toEqual({ into: 7 }))
    expect(await screen.findByTestId('merged')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: uk.admin.user.enable })).toBeNull()
    expect(screen.queryByRole('button', { name: uk.admin.user.merge.button })).toBeNull()
  })

  it('lets an admin stop someone who moved out from coming back', async () => {
    const moved = userCard({ status: 'disabled', resident: false, movedOutAt: '2026-12-01T10:00:00Z' })
    const { calls } = mockApi(routes(moved, { 'POST /admin/users/5/disable': { body: userCard({ status: 'disabled', resident: false }) } }))
    const { user } = renderApp('/admin/users/5')
    expect(await screen.findByTestId('moved-out')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: uk.admin.user.leave.moveOut })).toBeNull()
    expect(screen.getByRole('button', { name: uk.admin.user.enable })).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: uk.admin.user.disable }))
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/users/5/disable')).toHaveLength(1))
  })

  it('keeps a staff note for people.notes and hides it from everyone else', async () => {
    const { calls } = mockApi(routes(userCard(), {
      'GET /admin/users/5/note': { body: { body: 'Вміє зварювати', updatedBy: { id: 1, name: 'Адмін' }, updatedAt: '2026-12-16T10:00:00Z' } },
      'PUT /admin/users/5/note': { body: { body: 'Вміє зварювати; не дзвонити', updatedBy: { id: 1, name: 'Адмін' }, updatedAt: '2026-12-16T11:00:00Z' } },
    }))
    const { user } = renderApp('/admin/users/5')
    const box = await screen.findByRole('textbox', { name: uk.admin.user.note.title })
    expect(box).toHaveValue('Вміє зварювати')
    expect(screen.getByRole('button', { name: uk.admin.user.note.save })).toBeDisabled()
    await user.type(box, '; не дзвонити')
    await user.click(screen.getByRole('button', { name: uk.admin.user.note.save }))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/users/5/note')).toHaveLength(1))
    expect(callsTo(calls, 'PUT /admin/users/5/note')[0].body).toEqual({ body: 'Вміє зварювати; не дзвонити' })
  })

  it('shows no staff note without people.notes', async () => {
    const me = { ...meAdmin, roles: [{ id: 4, key: 'r_hr', name: 'HR' }], permissions: ['people.view', 'people.manage', 'staff'] }
    const { calls } = mockApi({ ...routes(userCard()), 'GET /me': { body: me } })
    renderApp('/admin/users/5')
    expect(await screen.findByRole('heading', { name: uk.admin.user.details })).toBeInTheDocument()
    expect(screen.queryByRole('textbox', { name: uk.admin.user.note.title })).not.toBeInTheDocument()
    expect(callsTo(calls, 'GET /admin/users/5/note')).toHaveLength(0)
  })
})
