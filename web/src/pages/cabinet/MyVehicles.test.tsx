import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { IncomingCall, OutgoingCall, Vehicle } from '../../api/vehicles'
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

  it('calls an owner, shows a refused plate on the field and the phone once the owner sent it', async () => {
    const out: OutgoingCall = { id: 7, plate: 'BC 0001 AA', plateNorm: 'BC0001AA', reason: 'blocking', note: '', state: 'answered', answer: 'phone',
      escalated: false, createdAt: '2026-12-09T10:00:00Z', expiresAt: '2026-12-09T11:00:00Z', live: true, owners: 1, declined: 0,
      answeredBy: { id: 3, name: 'Олена Коваль', premises: 'кв. 12', phone: '+380501112233' } }
    let made = false
    const { calls } = mockApi({
      ...residentRoutes,
      'GET /me/vehicles': { body: [] },
      'GET /me/vehicle-calls': () => ({ body: { outgoing: made ? [out] : [], incoming: [] } }),
      'POST /me/vehicle-calls': (req) => {
        if ((req.body as { plate: string }).plate === 'XX1') return { status: 422, body: { error: { code: 'validation', fields: { plate: 'not_registered' } } } }
        made = true
        return { status: 201, body: { ...out, state: 'open', answer: '', answeredBy: null } }
      },
    })
    const { user } = renderApp('/my/vehicles')
    await user.click(await screen.findByTestId('call-owner'))
    await user.type(await screen.findByTestId('call-plate'), 'XX1')
    await user.click(screen.getByTestId('call-submit'))
    expect(await screen.findByText(uk.vehicles.call.not_registered)).toBeInTheDocument()
    await user.clear(screen.getByTestId('call-plate'))
    await user.type(screen.getByTestId('call-plate'), 'BC 0001 AA')
    await user.click(screen.getByLabelText(uk.vehicles.call.reasons.lights))
    await user.click(screen.getByTestId('call-submit'))
    await waitFor(() => expect(callsTo(calls, 'POST /me/vehicle-calls')).toHaveLength(2))
    expect(callsTo(calls, 'POST /me/vehicle-calls')[1].body).toEqual({ plate: 'BC 0001 AA', reason: 'lights', note: '' })
    const card = await screen.findByTestId('outgoing-call-7')
    expect(within(card).getByTestId('call-phone-7')).toHaveAttribute('href', 'tel:+380501112233')
    expect(within(card).getByText(uk.vehicles.calls.status.phone)).toBeInTheDocument()
  }, 15000)

  it('answers a call to the person\'s car from the cabinet home', async () => {
    const inc: IncomingCall = { id: 9, plate: 'aa1234bb', plateNorm: 'AA1234BB', reason: 'other', note: 'Відчинений багажник', state: 'open',
      answer: '', escalated: false, createdAt: '2026-12-09T10:00:00Z', expiresAt: '2026-12-09T11:00:00Z', carName: 'Шкода',
      carPlate: 'АА 1234 ВВ', myAnswer: '', caller: { id: 5, name: 'Іван Бондар', premises: 'кв. 40' }, answers: ['coming', 'phone', 'cant', 'spam'] }
    let answered = false
    const { calls } = mockApi({
      ...residentRoutes,
      'GET /modules': { body: vehiclesNav },
      'GET /me/vehicle-calls': () => ({ body: { outgoing: [], incoming: [answered ? { ...inc, state: 'answered', answer: 'coming', myAnswer: 'coming', answers: ['phone'] } : inc] } }),
      'POST /me/vehicle-calls/9/answer': () => { answered = true; return { status: 204 } },
    })
    const { user } = renderApp('/my')
    const card = await screen.findByTestId('incoming-call-9')
    expect(within(card).getByText(/Іван Бондар, кв. 40/)).toBeInTheDocument()
    expect(within(card).getByText(/Відчинений багажник/)).toBeInTheDocument()
    await user.click(within(card).getByTestId('answer-9-coming'))
    await waitFor(() => expect(callsTo(calls, 'POST /me/vehicle-calls/9/answer')[0]?.body).toEqual({ answer: 'coming' }))
    expect(await within(card).findByText(uk.vehicles.calls.myAnswer.coming)).toBeInTheDocument()
    expect(within(card).queryByTestId('answer-9-spam')).not.toBeInTheDocument()
  }, 15000)
})
