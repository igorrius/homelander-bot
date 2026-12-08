import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminRoutes, houses, statuses } from '../../test/fixtures'
import { renderApp } from '../../test/render'
import { choose } from '../../test/select'

const stats = {
  people: 3,
  byResidencyStatus: { '1': 2, '2': 1 },
  byUserStatus: { active: 2, pending_approval: 1 },
  byType: { apartment: { total: 40, withResidents: 2 }, parking: { total: 16, withResidents: 1 } },
}
const routes = {
  ...adminRoutes,
  'GET /admin/statuses': { body: statuses },
  'GET /admin/houses/1': { body: { house: houses[0], stats } },
}

describe('HousePage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('has breadcrumbs and no text arrows', async () => {
    mockApi(routes)
    renderApp('/admin/houses/1')
    await screen.findByRole('heading', { name: 'House A' })
    const main = within(screen.getByRole('main'))
    expect(main.getByRole('link', { name: uk.admin.nav.houses })).toHaveAttribute('href', '/admin/houses')
    expect(document.body.textContent).not.toContain('←')
  })

  it('shows statistics', async () => {
    mockApi(routes)
    renderApp('/admin/houses/1')
    expect(await screen.findByRole('heading', { name: 'House A' })).toBeInTheDocument()
    expect(screen.getByText('2 / 40')).toBeInTheDocument()
    expect(screen.getByText(i18n.t('admin.house.typeLine', { type: uk.premise.types.parking, with: 1, total: 16 }))).toBeInTheDocument()
    const people = screen.getByText(uk.admin.house.people).parentElement!
    expect(within(people).getByText('3')).toBeInTheDocument()
    expect(await screen.findByText('Власник: 2')).toBeInTheDocument()
    expect(screen.getByText('Орендар: 1')).toBeInTheDocument()
    expect(screen.getByText(`${uk.userStatus.pending_approval}: 1`)).toBeInTheDocument()
  })

  it('counts apartments by entrance where the house has entrances', async () => {
    const byEntrance = [
      { id: 7, number: 1, name: '', premises: 10, apartments: { total: 10, withResidents: 7 } },
      { id: 8, number: 2, name: 'Секція Б', premises: 9, apartments: { total: 9, withResidents: 0 } },
    ]
    mockApi({ ...routes, 'GET /admin/houses/1': { body: { house: houses[0], stats: { ...stats, byEntrance } } } })
    renderApp('/admin/houses/1')
    const list = await screen.findByTestId('house-entrances')
    expect(within(list).getByText(i18n.t('admin.house.entranceLine', { entrance: "Під'їзд 1", with: 7, total: 10 }))).toBeInTheDocument()
    expect(within(list).getByText(i18n.t('admin.house.entranceLine', { entrance: 'Секція Б', with: 0, total: 9 }))).toBeInTheDocument()
  })

  it('links to the floor grid', async () => {
    mockApi(routes)
    renderApp('/admin/houses/1')
    expect(await screen.findByRole('link', { name: uk.admin.house.openGrid })).toHaveAttribute('href', '/admin/stock/1')
  })

  it('saves settings', async () => {
    const { calls } = mockApi({ ...routes, 'PATCH /admin/houses/1': { body: { ...houses[0], sortOrder: 9 } } })
    const { user } = renderApp('/admin/houses/1')
    const order = await screen.findByLabelText(uk.admin.house.sortOrder)
    await user.clear(order)
    await user.type(order, '9')
    await user.click(screen.getByRole('button', { name: uk.common.save }))
    await waitFor(() =>
      expect(callsTo(calls, 'PATCH /admin/houses/1').map((c) => c.body)).toEqual([
        { name: 'House A', address: '', latitude: null, longitude: null, kind: 'residential', sortOrder: 9, archived: false },
      ]),
    )
  })

  it('sets the building kind', async () => {
    const { calls } = mockApi({ ...routes, 'PATCH /admin/houses/1': { body: { ...houses[0], kind: 'other' } } })
    const { user } = renderApp('/admin/houses/1')
    await choose(user, uk.admin.house.kind, uk.premise.kind.other)
    await user.click(screen.getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'PATCH /admin/houses/1')[0]?.body).toMatchObject({ kind: 'other' }))
  })
})
