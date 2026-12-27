import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Invitation } from '../../api/invitations'
import type { Role } from '../../api/types'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi, type Route } from '../../test/api'
import { admin, adminPremiseSearch, gatePermissions, permissionCatalog, residentsRole, roles, statuses, userCard } from '../../test/fixtures'
import { renderWithProviders } from '../../test/render'
import { pickPremise } from '../../test/select'
import { InviteModal } from './InviteModal'

/** The fixtures' roles, Residents, and two more: one with people.contacts (a risk-flagged permission), one with roles.manage. */
const allRoles: Role[] = [
  ...roles,
  residentsRole,
  { id: 3, key: 'r_contacts', name: 'Contacts', description: '', system: false, automatic: false, permissions: ['people.contacts'], holders: 0, labelId: null },
  { id: 4, key: 'r_system', name: 'System', description: '', system: false, automatic: false, permissions: ['roles.manage'], holders: 0, labelId: null },
]

const navigate = vi.fn()
vi.mock('react-router', async (orig) => ({ ...(await orig<typeof import('react-router')>()), useNavigate: () => navigate }))

const link = 'https://t.me/test_bot?start=inv_AAAAAAAAAAAAAAAAAAAAAA'

function invitation(over: Partial<Invitation> = {}): Invitation {
  return {
    id: 5, firstName: 'Petro', lastName: 'Test', phone: '', roles: [], premises: [], createdBy: { id: 1, name: 'Adam Admin' },
    createdAt: '2026-12-14T10:00:00Z', expiresAt: '2026-12-21T10:00:00Z', status: 'open', acceptedUser: null, ...over,
  }
}

function routes(me = admin, extra: Record<string, Route> = {}): Record<string, Route> {
  return {
    'GET /me': { body: me },
    'GET /admin/roles': { body: allRoles },
    'GET /admin/permissions': { body: permissionCatalog },
    'GET /admin/statuses': { body: statuses },
    'GET /admin/premises': adminPremiseSearch,
    ...extra,
  }
}

const render = () => ({ ...renderWithProviders(<InviteModal opened onClose={() => {}} />), user: userEvent.setup() })
const submit = () => within(screen.getByRole('dialog')).getByRole('button', { name: uk.admin.invite.create })

describe('InviteModal', () => {
  beforeEach(async () => {
    navigate.mockClear()
    await i18n.changeLanguage('uk')
  })

  it('never offers the automatic Residents role', async () => {
    mockApi(routes())
    render()
    const dialog = await screen.findByRole('dialog')
    expect(await within(dialog).findByRole('checkbox', { name: 'Editor' })).toBeInTheDocument()
    expect(within(dialog).queryByRole('checkbox', { name: uk.admin.roles.residents.name })).toBeNull()
    expect(within(dialog).queryByRole('checkbox', { name: 'Residents' })).toBeNull()
  })

  it('makes the phone required for a role with a risk-flagged permission', async () => {
    mockApi(routes())
    const { user } = render()
    const dialog = await screen.findByRole('dialog')
    await user.type(within(dialog).getByLabelText(uk.register.firstName), 'Petro')
    expect(submit()).toBeDisabled() // neither a role nor a premise yet
    await user.click(await within(dialog).findByRole('checkbox', { name: 'Editor' }))
    expect(submit()).toBeEnabled()
    await user.click(within(dialog).getByRole('checkbox', { name: 'Contacts' }))
    expect(submit()).toBeDisabled()
    expect(within(dialog).getByText(uk.admin.invite.phoneRequired)).toBeInTheDocument()
    await user.type(within(dialog).getByLabelText(new RegExp(uk.register.phone)), '+380500000003')
    expect(submit()).toBeEnabled()
  })

  it("makes the phone required for a role with a module's risk-flagged permission", async () => {
    const cams: Role = { id: 5, key: 'r_cams', name: 'Cameras', description: '', system: false, automatic: false, permissions: ['module:gate.cameras.view'], holders: 0, labelId: null }
    mockApi(routes(admin, { 'GET /admin/roles': { body: [...allRoles, cams] }, 'GET /admin/permissions': { body: [...permissionCatalog, ...gatePermissions] } }))
    const { user } = render()
    const dialog = await screen.findByRole('dialog')
    await user.type(within(dialog).getByLabelText(uk.register.firstName), 'Petro')
    await user.click(await within(dialog).findByRole('checkbox', { name: 'Cameras' }))
    expect(submit()).toBeDisabled()
    expect(within(dialog).getByText(uk.admin.invite.phoneRequired)).toBeInTheDocument()
    await user.type(within(dialog).getByLabelText(new RegExp(uk.register.phone)), '+380500000003')
    expect(submit()).toBeEnabled()
  })

  it('sends when the roles end, and asks for no end with the Administrator role', async () => {
    const { calls } = mockApi(routes(admin, { 'POST /admin/invitations': { status: 201, body: { invitation: invitation(), link } } }))
    const { user } = render()
    const dialog = await screen.findByRole('dialog')
    await user.type(within(dialog).getByLabelText(uk.register.firstName), 'Petro')
    expect(within(dialog).queryByLabelText(uk.admin.invite.until)).toBeNull() // no role yet: nothing ends
    await user.click(await within(dialog).findByRole('checkbox', { name: 'Editor' }))
    await user.type(within(dialog).getByLabelText(uk.admin.invite.until), '31.12.2030')
    expect(submit()).toBeDisabled() // not a whole date and time
    await user.type(within(dialog).getByLabelText(uk.admin.invite.until), ' 18:00')
    const administrator = within(dialog).getByRole('checkbox', { name: uk.admin.user.administrator })
    await user.click(administrator)
    expect(within(dialog).queryByLabelText(uk.admin.invite.until)).toBeNull()
    await user.click(administrator)
    await user.click(submit())
    await waitFor(() => expect(callsTo(calls, 'POST /admin/invitations')[0]?.body)
      .toMatchObject({ roleIds: [2], accessUntil: new Date('2030-12-31T18:00').toISOString() }))
  })

  it('makes the phone required for the Administrator role alone', async () => {
    mockApi(routes())
    const { user } = render()
    const dialog = await screen.findByRole('dialog')
    await user.type(within(dialog).getByLabelText(uk.register.firstName), 'Petro')
    await user.click(await within(dialog).findByRole('checkbox', { name: uk.admin.user.administrator }))
    expect(submit()).toBeDisabled()
    expect(within(dialog).getByText(uk.admin.invite.phoneRequired)).toBeInTheDocument()
    await user.type(within(dialog).getByLabelText(new RegExp(uk.register.phone)), '+380500000003')
    expect(submit()).toBeEnabled()
  })

  it('offers the Administrator role only to an Administrator', async () => {
    mockApi(routes())
    render()
    const dialog = await screen.findByRole('dialog')
    expect(await within(dialog).findByRole('checkbox', { name: uk.admin.user.administrator })).toBeInTheDocument()
    expect(within(dialog).getByRole('checkbox', { name: 'System' })).toBeInTheDocument()
  })

  it('offers only the roles the viewer covers', async () => {
    const manager = { ...admin, roles: [], permissions: ['staff', 'people.view', 'people.manage', 'roles.assign', 'feed.publish'] }
    mockApi(routes(manager))
    render()
    const dialog = await screen.findByRole('dialog')
    expect(await within(dialog).findByRole('checkbox', { name: 'Editor' })).toBeInTheDocument()
    expect(within(dialog).queryByRole('checkbox', { name: uk.admin.user.administrator })).toBeNull()
    expect(within(dialog).queryByRole('checkbox', { name: 'Contacts' })).toBeNull()
    expect(within(dialog).queryByRole('checkbox', { name: 'System' })).toBeNull()
  })

  it('offers no role without roles.assign', async () => {
    const manager = { ...admin, roles: [], permissions: ['staff', 'people.view', 'people.manage', 'feed.publish'] }
    mockApi(routes(manager))
    render()
    const dialog = await screen.findByRole('dialog')
    await within(dialog).findByLabelText(uk.register.firstName)
    expect(within(dialog).queryByRole('checkbox')).toBeNull()
  })

  it('lasts 7 days by default and at most 30', async () => {
    const { calls } = mockApi(routes(admin, { 'POST /admin/invitations': { status: 201, body: { invitation: invitation({ roles: [roles[1]] }), link } } }))
    const { user } = render()
    const dialog = await screen.findByRole('dialog')
    const days = within(dialog).getByLabelText(uk.admin.invite.days)
    expect(days).toHaveValue('7')
    await user.clear(days)
    await user.type(days, '99')
    await user.tab()
    expect(days).toHaveValue('30')
    await user.clear(days)
    await user.type(days, '7')
    await user.type(within(dialog).getByLabelText(uk.register.firstName), 'Petro')
    await user.click(await within(dialog).findByRole('checkbox', { name: 'Editor' }))
    await user.click(submit())
    await waitFor(() => expect(callsTo(calls, 'POST /admin/invitations')).toHaveLength(1))
    expect(callsTo(calls, 'POST /admin/invitations')[0].body).toEqual({ firstName: 'Petro', lastName: '', phone: '', roleIds: [2], premises: [], days: 7 })
  })

  it('shows the link, its QR code and the ready text to copy', async () => {
    mockApi(routes(admin, { 'POST /admin/invitations': { status: 201, body: { invitation: invitation({ roles: [roles[1]] }), link } } }))
    const { user } = render()
    const dialog = await screen.findByRole('dialog')
    await user.type(within(dialog).getByLabelText(uk.register.firstName), 'Petro')
    await user.click(await within(dialog).findByRole('checkbox', { name: 'Editor' }))
    await user.click(submit())
    expect(await within(dialog).findByRole('link', { name: link })).toHaveAttribute('href', link)
    expect(within(dialog).getByTitle(uk.qr.title)).toBeInTheDocument()
    const ready = uk.admin.invite.readyText.replace('{{name}}', 'Petro').replace('{{link}}', link)
    expect(within(dialog).getByTestId('invite-ready-text')).toHaveTextContent(ready)
    expect(within(dialog).getByRole('button', { name: uk.admin.invite.copyText })).toBeInTheDocument()
    // Only an invitation with a phone, a premise and no role can be activated without Telegram.
    expect(within(dialog).queryByRole('button', { name: uk.admin.user.activate })).toBeNull()
  })

  it('shows the field the server refused', async () => {
    mockApi(routes(admin, { 'POST /admin/invitations': { status: 422, body: { error: { code: 'validation', fields: { phone: 'invalid', 'premises.0.premiseId': 'duplicate' } } } } }))
    const { user } = render()
    const dialog = await screen.findByRole('dialog')
    await user.type(within(dialog).getByLabelText(uk.register.firstName), 'Petro')
    await user.click(await within(dialog).findByRole('checkbox', { name: 'Editor' }))
    await user.type(within(dialog).getByLabelText(new RegExp(uk.register.phone)), '12')
    await user.click(submit())
    expect(await within(dialog).findByText(uk.validation.invalid)).toBeInTheDocument()
  })

  it('activates a resident without Telegram from an invitation with a phone and a premise', async () => {
    const created = invitation({ phone: '+380500000003', premises: [{ premiseId: 212, statusId: 1 }] })
    const { calls } = mockApi(routes(admin, {
      'POST /admin/invitations': { status: 201, body: { invitation: created, link } },
      'POST /admin/invitations/5/activate': { body: userCard({ id: 7 }) },
    }))
    const { user } = render()
    const dialog = await screen.findByRole('dialog')
    await user.type(within(dialog).getByLabelText(uk.register.firstName), 'Petro')
    await user.type(within(dialog).getByLabelText(new RegExp(uk.register.phone)), '+380500000003')
    await user.click(within(dialog).getByRole('button', { name: uk.admin.user.addResidency }))
    await pickPremise(user, uk.admin.user.premise, '12', 'House B · кв. 12')
    await user.click(submit())
    await waitFor(() => expect(callsTo(calls, 'POST /admin/invitations')).toHaveLength(1))
    expect(callsTo(calls, 'POST /admin/invitations')[0].body).toEqual({ firstName: 'Petro', lastName: '', phone: '+380500000003', roleIds: [],
      premises: [{ premiseId: 212, statusId: 1 }], days: 7 })
    await user.click(await within(dialog).findByRole('button', { name: uk.admin.user.activate }))
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/invitations/5/activate')).toHaveLength(1))
    await waitFor(() => expect(navigate).toHaveBeenCalledWith('/admin/users/7'))
  })

  it('offers no activation without a phone', async () => {
    const created = invitation({ premises: [{ premiseId: 212, statusId: 1 }] })
    mockApi(routes(admin, { 'POST /admin/invitations': { status: 201, body: { invitation: created, link } } }))
    const { user } = render()
    const dialog = await screen.findByRole('dialog')
    await user.type(within(dialog).getByLabelText(uk.register.firstName), 'Petro')
    await user.click(within(dialog).getByRole('button', { name: uk.admin.user.addResidency }))
    await pickPremise(user, uk.admin.user.premise, '12', 'House B · кв. 12')
    await user.click(submit())
    expect(await within(dialog).findByTitle(uk.qr.title)).toBeInTheDocument()
    expect(within(dialog).queryByRole('button', { name: uk.admin.user.activate })).toBeNull()
  })
})
