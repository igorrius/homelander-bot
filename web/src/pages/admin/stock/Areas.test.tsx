import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../../../i18n'
import uk from '../../../locales/uk.json'
import type { AreasView, StockView } from '../../../api/stock'
import type { Premise } from '../../../api/types'
import { callsTo, mockApi } from '../../../test/api'
import { adminRoutes, houses, premiseOf } from '../../../test/fixtures'
import { renderApp } from '../../../test/render'

const premises: Premise[] = [
  premiseOf({ id: 1, houseId: 1, houseName: 'House A', number: '1', type: 'apartment' }, { floor: 1, origin: 'rule', ruleId: 5, areaTotal: 4550, areaLiving: 3000, rooms: 2 }),
  premiseOf({ id: 2, houseId: 1, houseName: 'House A', number: '2', type: 'apartment' }, { floor: 1, origin: 'rule', ruleId: 5 }),
]
const stock: StockView = { house: houses[0], rules: [], premises, entrances: [] }
const areas: AreasView = {
  houses: [{ houseId: 1, houseName: 'House A', premises: 2, withArea: 1, areaTotal: 4550, areaLiving: 3000, apartments: 2, apartmentsWithArea: 1, apartmentAverage: 4550 }],
  total: { premises: 2, withArea: 1, areaTotal: 4550, areaLiving: 3000, apartments: 2, apartmentsWithArea: 1, apartmentAverage: 4550 },
}
const routes = {
  ...adminRoutes,
  'GET /admin/stock/1': { body: stock },
  'GET /admin/stock/areas': { body: areas },
  'GET /admin/premises/1': { body: { premise: premises[0], residents: [] } },
  'GET /admin/premises/2': { body: { premise: premises[1], residents: [] } },
}
const cell = (label: string) => i18n.t('admin.stock.cell', { label, count: 0 })

describe('Areas', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('the popover has the total area only and sends it in hundredths', async () => {
    const { calls } = mockApi({ ...routes, 'PATCH /admin/premises/2': { body: { premise: premises[1], residents: [] } } })
    const { user } = renderApp('/admin/stock/1')
    await user.click(await screen.findByRole('button', { name: cell('кв. 2') }))
    const popover = await screen.findByTestId('premise-popover')
    expect(within(popover).queryByLabelText(uk.admin.stock.areaLiving)).not.toBeInTheDocument()
    expect(within(popover).queryByLabelText(uk.admin.stock.rooms)).not.toBeInTheDocument()
    await user.type(within(popover).getByLabelText(uk.admin.stock.areaTotal), '45,5')
    await user.click(within(popover).getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'PATCH /admin/premises/2')[0]?.body).toMatchObject({ areaTotal: 4550 }))
    expect(callsTo(calls, 'PATCH /admin/premises/2')[0]?.body).not.toHaveProperty('areaLiving')
  })

  it('the card edits total, living and rooms and refuses living over total', async () => {
    const { calls } = mockApi({ ...routes, 'PATCH /admin/premises/1': { body: { premise: premises[0], residents: [] } } })
    const { user } = renderApp('/admin/premises/1')
    const total = await screen.findByLabelText(uk.admin.stock.areaTotalShort)
    expect(total).toHaveValue('45,5')
    const living = screen.getByLabelText(uk.admin.stock.areaLivingShort)
    await user.clear(living)
    await user.type(living, '50')
    expect(screen.getByText(uk.validation.more_than_total)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: uk.common.save })).toBeDisabled()
    await user.clear(living)
    await user.type(living, '30,25')
    const rooms = screen.getByLabelText(uk.admin.stock.rooms)
    await user.clear(rooms)
    await user.type(rooms, '3')
    await user.click(screen.getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'PATCH /admin/premises/1')[0]?.body).toMatchObject({ areaTotal: 4550, areaLiving: 3025, rooms: 3 }))
  })

  it('the list shows areas with a decimal comma and filters by missing area', async () => {
    const { calls } = mockApi({ ...routes, 'GET /admin/premises': { body: { items: premises, total: 2 } } })
    const { user } = renderApp('/admin/stock/list')
    expect(await screen.findByText(/^45,5\s?м²$/)).toBeInTheDocument()
    await user.click(screen.getByRole('combobox', { name: uk.admin.premises.area }))
    await user.click(await screen.findByRole('option', { name: uk.admin.premises.areaMissing }))
    await waitFor(() => expect(callsTo(calls, 'GET /admin/premises').at(-1)?.query.get('area')).toBe('missing'))
  })

  it('the house page has an area card', async () => {
    mockApi({
      ...routes,
      'GET /admin/houses/1': { body: { house: houses[0], stats: { people: 0, byResidencyStatus: {}, byUserStatus: {}, byType: {} } } },
    })
    renderApp('/admin/houses/1')
    const card = await screen.findByTestId('house-area')
    await waitFor(() => expect(card).toHaveTextContent(/45,5\s?м²/))
    expect(card).toHaveTextContent(i18n.t('admin.house.areaKnown', { with: 1, total: 2 }))
  })
})
