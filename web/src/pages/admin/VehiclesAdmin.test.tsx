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

  it('shows the call log and saves the escalation settings', async () => {
    const settings = { callsPerHour: 5, callsPerDay: 20, samePlateMinutes: 10, escalateTo: 'admins', escalateLabelId: 0, announceLabelId: 0, escalateAfterMinutes: 10, callMinutes: 60 }
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/modules': { body: [feedModule(), vehiclesOn] },
      'GET /admin/vehicle-calls': { body: { total: 1, items: [{ id: 3, plate: 'aa1234bb', plateNorm: 'AA1234BB', reason: 'blocking', note: '',
        state: 'answered', answer: 'coming', escalated: true, createdAt: '2026-12-09T10:00:00Z', expiresAt: '2026-12-09T11:00:00Z',
        caller: { id: 5, name: 'Іван Бондар', premises: 'кв. 40' }, owners: [{ id: 12, name: 'Олена Коваль', premises: 'кв. 12', answer: 'coming' }] }] } },
      'GET /admin/vehicles/settings': { body: settings },
      'PUT /admin/vehicles/settings': (req) => ({ body: req.body }),
    })
    const { user } = renderApp('/admin/modules/vehicles?tab=calls')
    const row = await screen.findByTestId('admin-call-3')
    expect(within(row).getByRole('link', { name: 'Іван Бондар' })).toHaveAttribute('href', '/admin/users/5')
    expect(within(row).getByText(uk.admin.vehicles.calls.escalated)).toBeInTheDocument()
    await user.click(screen.getByRole('tab', { name: uk.admin.vehicles.tabs.settings }))
    const perHour = await screen.findByTestId('setting-callsPerHour')
    await user.clear(perHour)
    await user.type(perHour, '3')
    await user.click(screen.getByText(uk.admin.vehicles.settings.to.none))
    await user.click(screen.getByTestId('vehicle-settings-save'))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/vehicles/settings')[0]?.body).toEqual({ ...settings, callsPerHour: 3, escalateTo: 'none' }))
  }, 15000)
})
