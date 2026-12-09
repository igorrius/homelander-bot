import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { Vehicle } from '../../api/vehicles'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { renderApp } from '../../test/render'
import { residentRoutes } from '../../test/fixtures'

const skoda: Vehicle = { id: 4, name: 'Синя Шкода', plate: 'АА 1234 ВВ', plateNorm: 'AA1234BB', createdAt: '2026-12-09T10:00:00Z',
  updatedAt: '2026-12-09T10:00:00Z' }
const vehiclesNav = [{ code: 'vehicles', nav: [{ key: 'vehicles', path: '/my/vehicles', labelKey: 'cabinet.nav.vehicles', icon: 'car' }] }]

describe('MyVehiclesPage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('adds a car after the consent the rules ask for', async () => {
    let agreed = false
    const consent = { purpose: 'vehicles.registry', category: 'account', title: 'Ваші автомобілі', description: '', data: [], optional: false,
      given: false, renewal: false, last: null, documentId: 61, version: 1, html: '<p>Згода на реєстр авто.</p>' }
    const { calls } = mockApi({
      ...residentRoutes,
      'GET /modules': { body: vehiclesNav },
      'GET /me/vehicles': { body: [] },
      'GET /me/consents/vehicles.registry': { body: consent },
      'POST /me/consents': () => { agreed = true; return { status: 201, body: {} } },
      'POST /me/vehicles': () => agreed ? { status: 201, body: skoda }
        : { status: 409, body: { error: { code: 'consent_required', details: { purpose: 'vehicles.registry', documentId: '61', renewal: 'false' } } } },
    })
    const { user } = renderApp('/my/vehicles')
    expect(await screen.findByText(uk.vehicles.empty)).toBeInTheDocument()
    expect(screen.getAllByText(uk.cabinet.nav.vehicles).length).toBeGreaterThan(0)
    await user.click(screen.getByRole('button', { name: uk.vehicles.add }))
    await user.type(await screen.findByTestId('vehicle-plate'), 'АА 1234 ВВ')
    await user.type(screen.getByTestId('vehicle-name'), 'Синя Шкода')
    await user.click(screen.getByRole('button', { name: uk.vehicles.save }))
    const ask = await screen.findByTestId('consent-dialog')
    expect(await within(ask).findByText('Згода на реєстр авто.')).toBeInTheDocument()
    await user.click(within(ask).getByRole('button', { name: uk.consent.agree }))
    await waitFor(() => expect(callsTo(calls, 'POST /me/vehicles')).toHaveLength(2))
    expect(callsTo(calls, 'POST /me/vehicles')[1].body).toEqual({ name: 'Синя Шкода', plate: 'АА 1234 ВВ' })
  }, 15000)

  it('shows a taken plate on the field and removes a car after a confirmation', async () => {
    const { calls } = mockApi({
      ...residentRoutes,
      'GET /me/vehicles': { body: [skoda] },
      'POST /me/vehicles': { status: 422, body: { error: { code: 'validation', fields: { plate: 'taken' } } } },
      'DELETE /me/vehicles/4': { status: 204 },
    })
    const { user } = renderApp('/my/vehicles')
    const card = await screen.findByTestId('vehicle-4')
    expect(within(card).getByText('АА 1234 ВВ')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: uk.vehicles.add }))
    await user.type(await screen.findByTestId('vehicle-plate'), 'aa1234bb')
    await user.click(screen.getByRole('button', { name: uk.vehicles.save }))
    expect(await screen.findByText(uk.validation.taken)).toBeInTheDocument()
    await user.keyboard('{Escape}')
    await user.click(within(card).getByRole('button', { name: uk.vehicles.remove }))
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'DELETE /me/vehicles/4')).toHaveLength(1))
  })
})
