import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { GuestPass, GuestPassType } from '../../api/guestPasses'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { admin as meAdmin, adminRoutes, gatePermissions, permissionCatalog, residentRoutes, residentsRole, roles } from '../../test/fixtures'
import { renderApp } from '../../test/render'

const pass: GuestPass = { id: 5, type: 'Відвідувач', note: 'Майстер', phone: '', issuer: { id: 7, name: 'Ann Lee' }, guest: null, status: 'open',
  createdAt: '2026-12-27T10:00:00Z', startsAt: '2026-12-27T10:00:00Z', endsAt: '2099-12-27T13:00:00Z', longestEnd: '2099-12-28T10:00:00Z' }
const type: GuestPassType = { id: 3, name: 'Відвідувач', description: '', enabled: true, permissions: ['module:gate.open'],
  issuers: { residents: true, statusIds: [], roleIds: [] }, maxActive: 2, maxHours: 24, active: 1 }
const issuable = { id: 3, name: 'Відвідувач', description: '', maxHours: 24, maxActive: 2, left: 1, places: ['Шлагбаум'] }
const guestModule = { code: 'guestpasses', nameKey: 'modules.guestpasses.name', descriptionKey: 'modules.guestpasses.description', enabled: true, defaultEnabled: false, updatedAt: null, updatedBy: null }
const routes = {
  ...adminRoutes,
  'GET /admin/modules': { body: [guestModule] },
  'GET /admin/permissions': { body: [...permissionCatalog, ...gatePermissions] },
  'GET /admin/roles': { body: [...roles, residentsRole] },
  'GET /admin/guest-passes': { body: { items: [pass], total: 1 } },
  'GET /admin/guest-pass-types': { body: [type] },
  'GET /me/guest-passes': { body: { types: [], passes: [] } },
}

describe('guest passes', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('shows everyone\'s passes to the admin, who revokes one', async () => {
    const { calls } = mockApi({ ...routes, 'DELETE /admin/guest-passes/5': { status: 204 } })
    const { user } = renderApp('/admin/guests')
    const row = (await screen.findByText('Майстер')).closest('tr')!
    expect(within(row).getByText('Ann Lee')).toBeInTheDocument()
    await user.click(within(row).getByRole('button', { name: uk.guests.revoke }))
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'DELETE /admin/guest-passes/5')).toHaveLength(1))
  })

  it('offers to turn the module on while it is off', async () => {
    const { calls } = mockApi({ ...routes, 'GET /admin/modules': { body: [{ ...guestModule, enabled: false }] } })
    renderApp('/admin/guests')
    expect(await screen.findByText(uk.admin.moduleOff.title)).toBeInTheDocument()
    expect(callsTo(calls, 'GET /admin/guest-passes')).toHaveLength(0)
  })

  it('makes a type from modules\' ordinary permissions only', async () => {
    const { calls } = mockApi({ ...routes, 'GET /admin/guest-pass-types': { body: [] }, 'POST /admin/guest-pass-types': { status: 201, body: type } })
    const { user } = renderApp('/admin/guests')
    await user.click(await screen.findByRole('button', { name: uk.admin.guests.addType }))
    const dialog = await screen.findByRole('dialog')
    await user.type(within(dialog).getByRole('textbox', { name: new RegExp(`^${uk.admin.guests.name}`) }), 'Кур\'єр')
    expect(within(dialog).queryByRole('checkbox', { name: 'See the cameras' })).toBeNull()
    await user.click(within(dialog).getByRole('checkbox', { name: 'Відкривати шлагбаум' }))
    await user.click(within(dialog).getByRole('switch', { name: uk.admin.guests.allResidents }))
    // Residents may not do it themselves: the form says why they could not issue the pass.
    expect(within(dialog).getByTestId('issuers-lacking')).toHaveTextContent(uk.admin.roles.residents.name)
    await user.click(within(dialog).getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/guest-pass-types')).toHaveLength(1))
    expect(callsTo(calls, 'POST /admin/guest-pass-types')[0].body).toEqual({ name: 'Кур\'єр', description: '', enabled: true,
      permissions: ['module:gate.open'], issuers: { residents: true, statusIds: [], roleIds: [] }, maxActive: 3, maxHours: 24 })
  }, 15000)

  it('shows no types to someone who only manages people', async () => {
    mockApi({ ...routes, 'GET /me': { body: { ...meAdmin, roles: [{ id: 3, key: 'r_boss', name: 'Boss' }], permissions: ['people.manage', 'people.view', 'staff'] } } })
    renderApp('/admin/guests')
    expect(await screen.findByText('Майстер')).toBeInTheDocument()
    expect(screen.queryByRole('tab', { name: new RegExp(uk.admin.guests.tabs.types) })).toBeNull()
  })

  it('lets a resident issue a pass and shows its link once', async () => {
    const { calls } = mockApi({ ...residentRoutes, 'GET /me/guest-passes': { body: { types: [issuable], passes: [] } },
      'POST /me/guest-passes': { status: 201, body: { pass, link: 'https://t.me/house_bot?start=pass_abc' } } })
    const { user } = renderApp('/my/guests')
    await user.click(await screen.findByRole('button', { name: uk.guests.issue }))
    expect(screen.getAllByText(uk.cabinet.nav.guests).length).toBeGreaterThan(0)
    await user.type(await screen.findByRole('textbox', { name: uk.guests.note }), 'Майстер')
    await user.click(screen.getByRole('button', { name: uk.guests.create }))
    expect(await screen.findByTestId('guest-ready-text')).toHaveTextContent('https://t.me/house_bot?start=pass_abc')
    expect(callsTo(calls, 'POST /me/guest-passes')[0].body).toEqual({ typeId: 3, note: 'Майстер', phone: '', hours: 3 })
  }, 15000)

  it('keeps Guests out of the cabinet of someone with nothing to issue', async () => {
    mockApi({ ...residentRoutes, 'GET /me/guest-passes': { body: { types: [], passes: [] } } })
    renderApp('/my')
    await screen.findAllByText(uk.cabinet.nav.home)
    expect(screen.queryByText(uk.cabinet.nav.guests)).toBeNull()
  })
})
