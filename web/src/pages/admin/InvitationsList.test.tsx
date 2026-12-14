import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { Invitation } from '../../api/invitations'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminRoutes, houses, userCard } from '../../test/fixtures'
import { currentLocation, renderApp } from '../../test/render'

function invitation(over: Partial<Invitation>): Invitation {
  return {
    id: 1, firstName: 'Petro', lastName: 'Test', phone: '+380500000003', roles: [], premises: [{ premiseId: 212, statusId: 1 }],
    createdBy: { id: 1, name: 'Adam Admin' }, createdAt: '2026-12-14T10:00:00Z', expiresAt: '2026-12-21T10:00:00Z', status: 'open',
    acceptedUser: null, ...over,
  }
}

const list = [
  invitation({ id: 1, firstName: 'Ok' }),
  invitation({ id: 2, firstName: 'NoPhone', phone: '' }),
  invitation({ id: 3, firstName: 'NoPremise', premises: [] }),
  invitation({ id: 4, firstName: 'WithRole', roles: [{ id: 2, key: 'editor', name: 'Editor' }] }),
  invitation({ id: 5, firstName: 'Revoked', status: 'revoked' }),
]

const routes = {
  ...adminRoutes,
  'GET /admin/houses': { body: houses },
  'GET /admin/users': { body: { items: [], total: 0 } },
  'GET /admin/invitations': { body: list },
}

describe('InvitationsList', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('offers activation only for an open invitation with a phone, a premise and no role', async () => {
    mockApi(routes)
    renderApp('/admin/users?tab=invitations')
    await screen.findByText('Ok Test')
    const has = (first: string) => within(screen.getByText(`${first} Test`).closest('tr')!).queryByRole('button', { name: uk.admin.user.activate }) !== null
    expect(has('Ok')).toBe(true)
    for (const n of ['NoPhone', 'NoPremise', 'WithRole', 'Revoked']) expect(has(n)).toBe(false)
  })

  it('activates after confirmation and opens the new user', async () => {
    const { calls } = mockApi({ ...routes, 'POST /admin/invitations/1/activate': { body: userCard({ id: 7 }) } })
    const { user } = renderApp('/admin/users?tab=invitations')
    const row = (await screen.findByText('Ok Test')).closest('tr')!
    await user.click(within(row).getByRole('button', { name: uk.admin.user.activate }))
    expect(callsTo(calls, 'POST /admin/invitations/1/activate')).toHaveLength(0)
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/invitations/1/activate')).toHaveLength(1))
    await waitFor(() => expect(currentLocation()).toContain('/admin/users/7'))
  })

  it('does not fetch the users while the invitations are shown', async () => {
    const { calls } = mockApi(routes)
    renderApp('/admin/users?tab=invitations')
    await screen.findByText('Ok Test')
    expect(callsTo(calls, 'GET /admin/users')).toHaveLength(0)
  })
})
