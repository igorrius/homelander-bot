import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi, type MockRequest } from '../../test/api'
import { admin, adminRole, adminRoutes, adminUser, houses, userCard } from '../../test/fixtures'
import { currentLocation, renderApp } from '../../test/render'
import { choose } from '../../test/select'

const routes = {
  ...adminRoutes,
  'GET /admin/houses': { body: houses },
  'GET /admin/users': { body: { items: [adminUser()], total: 1 } },
}
const lastQuery = (calls: MockRequest[]) => callsTo(calls, 'GET /admin/users').at(-1)!.query

describe('UsersPage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('lists users with status and apartments', async () => {
    mockApi(routes)
    renderApp('/admin/users')
    const row = (await screen.findByRole('link', { name: 'Olena Test' })).closest('tr')!
    expect(within(row).getByText(uk.userStatus.active)).toBeInTheDocument()
    expect(within(row).getByText(/House A/)).toBeInTheDocument()
    expect(within(row).getByLabelText(uk.admin.users.linked)).toBeInTheDocument()
    expect(row.textContent).not.toContain('✓')
  })

  it('names the Administrator role in the viewer\'s language, not as the server stores it', async () => {
    mockApi({ ...routes, 'GET /admin/users': { body: { items: [adminUser({ roles: [adminRole] })], total: 1 } } })
    const { user } = renderApp('/admin/users')
    const row = (await screen.findByRole('link', { name: 'Olena Test' })).closest('tr')!
    expect(within(row).getByText(uk.admin.user.administrator)).toBeInTheDocument()
    expect(within(row).queryByText('Administrator')).toBeNull()
    await user.click(await screen.findByRole('combobox', { name: uk.admin.users.role }))
    expect(await screen.findByRole('option', { name: uk.admin.user.administrator })).toBeInTheDocument()
    expect(screen.queryByRole('option', { name: 'Administrator' })).toBeNull()
    expect(screen.getByRole('option', { name: 'Editor' })).toBeInTheDocument()
  })

  it('marks an effective MCP agent, but not a stored flag without admin or on an inactive user', async () => {
    const items = [
      adminUser({ id: 1, firstName: 'Agent', lastName: 'One', roles: [adminRole], isMcp: true }),
      adminUser({ id: 2, firstName: 'Plain', lastName: 'Two', roles: [], isMcp: true }),
      adminUser({ id: 3, firstName: 'Off', lastName: 'Three', roles: [adminRole], isMcp: true, status: 'disabled' }),
    ]
    mockApi({ ...routes, 'GET /admin/users': { body: { items, total: 3 } } })
    renderApp('/admin/users')
    const badge = uk.admin.user.isMcp
    const rowOf = async (name: string) => (await screen.findByRole('link', { name })).closest('tr')!
    expect(within(await rowOf('Agent One')).getByText(badge)).toBeInTheDocument()
    expect(within(await rowOf('Plain Two')).queryByText(badge)).toBeNull()
    expect(within(await rowOf('Off Three')).queryByText(badge)).toBeNull()
  })

  it('searches by text', async () => {
    const { calls } = mockApi(routes)
    const { user } = renderApp('/admin/users')
    await user.type(await screen.findByLabelText(uk.admin.users.search), 'Olena')
    await waitFor(() => expect(lastQuery(calls).get('q')).toBe('Olena'))
    expect(lastQuery(calls).get('page')).toBe('1')
    expect(callsTo(calls, 'GET /admin/users').filter((c) => c.query.get('q')?.startsWith('Ol')).length).toBe(1)
  })

  it('searches by apartment number', async () => {
    const { calls } = mockApi(routes)
    const { user } = renderApp('/admin/users')
    const box = await screen.findByLabelText(uk.admin.users.search)
    expect(box).toHaveAttribute('placeholder', uk.admin.users.searchHint)
    expect(uk.admin.users.searchHint).toMatch(/квартир/)
    await user.type(box, '12')
    await waitFor(() => expect(lastQuery(calls).get('q')).toBe('12'))
  })

  it('clears the search with the button and with Escape', async () => {
    const { calls } = mockApi(routes)
    const { user } = renderApp('/admin/users?q=Olena&page=2')
    const box = await screen.findByLabelText(uk.admin.users.search)
    expect(box).toHaveValue('Olena')
    await user.click(screen.getByRole('button', { name: uk.admin.users.clearSearch }))
    expect(box).toHaveValue('')
    await waitFor(() => expect(lastQuery(calls).has('q')).toBe(false))
    expect(lastQuery(calls).get('page')).toBe('1')
    expect(currentLocation()).not.toContain('q=')
    expect(screen.queryByRole('button', { name: uk.admin.users.clearSearch })).toBeNull()

    await user.type(box, 'Ivan')
    await waitFor(() => expect(lastQuery(calls).get('q')).toBe('Ivan'))
    await user.keyboard('{Escape}')
    expect(box).toHaveValue('')
    await waitFor(() => expect(lastQuery(calls).has('q')).toBe(false))
  })

  it('filters by house, status, role and residency', async () => {
    const { calls } = mockApi(routes)
    const { user } = renderApp('/admin/users')
    await choose(user, uk.admin.users.house, 'House A')
    await user.click(screen.getByRole('tab', { name: new RegExp(uk.userStatus.active) }))
    await choose(user, uk.admin.users.role, 'Editor')
    await waitFor(() => expect(lastQuery(calls).get('role')).toBe('editor'))
    await choose(user, uk.admin.users.resident, uk.common.yes)
    await waitFor(() => expect(lastQuery(calls).get('resident')).toBe('true'))
    expect(lastQuery(calls).get('houseId')).toBe('1')
    expect(lastQuery(calls).get('status')).toBe('active')
    expect(currentLocation()).toContain('status=active')
  })

  it('selects the status tab from the address', async () => {
    const { calls } = mockApi(routes)
    renderApp('/admin/users?status=awaiting_activation')
    expect(await screen.findByRole('tab', { name: new RegExp(uk.userStatus.awaiting_activation) })).toHaveAttribute('aria-selected', 'true')
    expect(lastQuery(calls).get('status')).toBe('awaiting_activation')
  })

  it('filters by a status tab and back to all', async () => {
    const { calls } = mockApi(routes)
    const { user } = renderApp('/admin/users')
    await user.click(await screen.findByRole('tab', { name: new RegExp(uk.userStatus.disabled) }))
    await waitFor(() => expect(lastQuery(calls).get('status')).toBe('disabled'))
    await user.click(screen.getByRole('tab', { name: new RegExp(uk.admin.users.tabs.all) }))
    await waitFor(() => expect(lastQuery(calls).get('status')).toBeNull())
  })

  it('shows status counts in the tabs', async () => {
    mockApi({ ...routes, 'GET /admin/summary': { body: { pendingApplications: 4, awaitingActivation: 3, activeUsers: 7, disabledUsers: 2, rejectedUsers: 1 } } })
    renderApp('/admin/users')
    expect(await screen.findByRole('tab', { name: new RegExp(`${uk.userStatus.active}\\s*7`) })).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: new RegExp(`${uk.userStatus.disabled}\\s*2`) })).toBeInTheDocument()
  })

  it('shows a two-digit count in full, not cut to a circle', async () => {
    mockApi({ ...routes, 'GET /admin/summary': { body: { pendingApplications: 0, awaitingActivation: 0, activeUsers: 13, disabledUsers: 0, rejectedUsers: 0 } } })
    renderApp('/admin/users')
    const tab = await screen.findByRole('tab', { name: new RegExp(`${uk.userStatus.active}\\s*13`) })
    expect(within(tab).getByText('13').closest('.mantine-Badge-root')).not.toHaveAttribute('data-circle')
  })

  it('keeps the tabs when the counts fail', async () => {
    mockApi({ ...routes, 'GET /admin/summary': { status: 500, body: { error: { code: 'internal' } } } })
    renderApp('/admin/users')
    expect(await screen.findByRole('tab', { name: new RegExp(uk.userStatus.active) })).toBeInTheDocument()
    expect(screen.queryByRole('combobox', { name: uk.admin.users.status })).toBeNull()
  })

  it('pages through results', async () => {
    const { calls } = mockApi({ ...routes, 'GET /admin/users': { body: { items: [adminUser()], total: 60 } } })
    const { user } = renderApp('/admin/users')
    await user.click(await screen.findByRole('button', { name: '3' }))
    expect(screen.queryByRole('button', { name: '4' })).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '2' }))
    await waitFor(() => expect(lastQuery(calls).get('page')).toBe('2'))
  })

  it('adds an Administrator and opens the card', async () => {
    const card = userCard({ id: 7, firstName: 'Petro', lastName: 'Test', phone: '+380500000003', status: 'awaiting_activation' })
    const { calls } = mockApi({ ...routes, 'POST /admin/users': { status: 201, body: card }, 'GET /admin/users/7': { body: card },
      'POST /admin/users/7/roles': { body: { ...card, user: { ...card.user, roles: [adminRole] } } } })
    const { user } = renderApp('/admin/users')
    await user.click(await screen.findByRole('button', { name: uk.admin.users.add }))
    const dialog = await screen.findByRole('dialog')
    await user.type(within(dialog).getByLabelText(uk.register.phone), '+380500000003')
    await user.type(within(dialog).getByLabelText(uk.register.firstName), 'Petro')
    await user.type(within(dialog).getByLabelText(uk.register.lastName), 'Test')
    expect(within(dialog).queryByRole('checkbox', { name: uk.admin.user.resident })).toBeNull()
    await user.click(await within(dialog).findByRole('switch', { name: new RegExp(`^${uk.admin.user.administrator}`) }))
    await user.click(within(dialog).getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(currentLocation()).toBe('/admin/users/7'))
    expect(callsTo(calls, 'POST /admin/users').map((c) => c.body)).toEqual([{ phone: '+380500000003', firstName: 'Petro', lastName: 'Test' }])
    expect(callsTo(calls, 'POST /admin/users/7/roles').map((c) => c.body)).toEqual([{ roleId: 1 }])
  })

  it('offers no Add button without people.manage', async () => {
    mockApi({ ...routes, 'GET /me': { body: { ...admin, permissions: ['people.view', 'staff'] } } })
    renderApp('/admin/users')
    expect(await screen.findByRole('link', { name: 'Olena Test' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: uk.admin.users.add })).toBeNull()
  })

  it('shows a taken phone', async () => {
    mockApi({ ...routes, 'POST /admin/users': { status: 422, body: { error: { code: 'validation', fields: { phone: 'taken' } } } } })
    const { user } = renderApp('/admin/users')
    await user.click(await screen.findByRole('button', { name: uk.admin.users.add }))
    const dialog = await screen.findByRole('dialog')
    await user.type(within(dialog).getByLabelText(uk.register.phone), '+380500000002')
    await user.type(within(dialog).getByLabelText(uk.register.firstName), 'Petro')
    await user.type(within(dialog).getByLabelText(uk.register.lastName), 'Test')
    await user.click(within(dialog).getByRole('button', { name: uk.common.save }))
    expect(await within(dialog).findByText(uk.validation.taken)).toBeInTheDocument()
  })
})
