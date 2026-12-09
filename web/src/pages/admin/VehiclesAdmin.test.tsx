import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { AdminVehicle } from '../../api/vehicles'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { renderApp } from '../../test/render'
import { adminRoutes, feedModule } from '../../test/fixtures'

const car: AdminVehicle = { id: 4, name: 'Skoda', plate: 'АА 1234 ВВ', plateNorm: 'AA1234BB', createdAt: '2026-12-09T10:00:00Z',
  updatedAt: '2026-12-09T10:00:00Z', owner: { id: 12, firstName: 'Olena', lastName: 'Koval' } }
const vehiclesOn = feedModule({ code: 'vehicles', nameKey: 'modules.vehicles.name', descriptionKey: 'modules.vehicles.description', defaultEnabled: false })

describe('VehiclesAdminPage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('finds a car by plate and links its owner', async () => {
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/modules': { body: [feedModule(), vehiclesOn] },
      'GET /admin/vehicles': (req) => ({ body: req.query.get('q') ? { items: [car], total: 1 } : { items: [], total: 0 } }),
      'PATCH /admin/vehicles/4': { body: { ...car, name: 'Octavia' } },
    })
    const { user } = renderApp('/admin/modules/vehicles')
    expect(await screen.findByText(uk.admin.vehicles.empty)).toBeInTheDocument()
    await user.type(screen.getByPlaceholderText(uk.admin.vehicles.search), '1234')
    const row = await screen.findByTestId('admin-vehicle-4')
    expect(within(row).getByRole('link', { name: 'Olena Koval' })).toHaveAttribute('href', '/admin/users/12')
    await waitFor(() => expect(callsTo(calls, 'GET /admin/vehicles').some((c) => c.query.get('q') === '1234')).toBe(true))
    await user.click(within(row).getByRole('button', { name: uk.vehicles.edit }))
    const name = await screen.findByTestId('vehicle-name')
    await user.clear(name)
    await user.type(name, 'Octavia')
    await user.click(screen.getByRole('button', { name: uk.vehicles.save }))
    await waitFor(() => expect(callsTo(calls, 'PATCH /admin/vehicles/4')[0]?.body).toEqual({ name: 'Octavia', plate: 'АА 1234 ВВ' }))
  }, 15000)

  it('offers to turn the module on while it is off', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/modules': { body: [feedModule(), { ...vehiclesOn, enabled: false }] } })
    renderApp('/admin/modules/vehicles')
    expect(await screen.findByText(uk.admin.moduleOff.title)).toBeInTheDocument()
  })
})
