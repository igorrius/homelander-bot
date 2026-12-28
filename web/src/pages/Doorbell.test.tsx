import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { DoorbellAdmin, DoorCall, MyDoor, Sign, SignTemplates } from '../api/doorbell'
import { i18n } from '../i18n'
import uk from '../locales/uk.json'
import { callsTo, mockApi } from '../test/api'
import { adminRoutes, publicRoutes, residentRoutes } from '../test/fixtures'
import { renderApp } from '../test/render'

const svg = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 170"><rect data-qr="" width="50" height="50" fill="#111111"/></svg>'
const sign: Sign = { link: 'https://example.org/c/x', title: 'кв. 45', modules: ['1'], values: { number: '45' },
  templates: [{ key: 'enamel', name: 'Емаль', svg }, { key: 'own-3', name: 'Наш', svg }] }
const door: MyDoor = { premiseId: 45, title: 'Під’їзд 2, кв. 45', rings: false, reason: 'tenant', choice: null, mutedUntil: null, qrLink: '', actions: [] }
const call: DoorCall = { id: 7, place: 'Під’їзд 2, кв. 45', visitor: 'Кур’єр: Олег, +380671112233', state: 'open', answer: '', answers: ['coming', 'phone', 'cant', 'spam'], open: [],
  createdAt: '2026-12-28T10:00:00Z', expiresAt: '2026-12-28T10:03:00Z' }
const nav = [{ code: 'doorbell', nav: [{ key: 'doorbell', path: '/my/doorbell', labelKey: 'cabinet.nav.doorbell', icon: 'bell' }] }]
const doorbellModule = { code: 'doorbell', nameKey: 'modules.doorbell.name', descriptionKey: 'modules.doorbell.description', enabled: true, defaultEnabled: false, updatedAt: null, updatedBy: null }

describe('the doorbell', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('says why an owner is not rung, lets them choose, and makes the flat\'s sticker', async () => {
    let d = door
    const { calls } = mockApi({
      ...residentRoutes,
      'GET /modules': { body: nav },
      'GET /me/doorbell': () => ({ body: { doors: [d], calls: [], offered: [] } }),
      'PUT /me/doorbell/45/ring': () => { d = { ...d, rings: true, reason: 'chosen', choice: true }; return { status: 204 } },
      'POST /me/doorbell/45/qr': () => { d = { ...d, qrLink: sign.link }; return { status: 204 } },
      'GET /me/doorbell/45/sign': { body: sign },
    })
    const { user } = renderApp('/my/doorbell')
    expect(await screen.findByTestId('door-why-45')).toHaveTextContent(uk.doorbell.why.tenant)
    await user.click(screen.getByTestId('door-ring-45'))
    await waitFor(() => expect(screen.getByTestId('door-why-45')).toHaveTextContent(uk.doorbell.why.chosenOn))
    expect(callsTo(calls, 'PUT /me/doorbell/45/ring')[0].body).toEqual({ ring: true })
    expect(screen.getByTestId('door-auto-45')).toBeInTheDocument()
    await user.click(screen.getByTestId('door-sign-45'))
    const own = await screen.findByTestId('design-own-3')
    expect(screen.getByTestId('design-enamel')).toHaveAttribute('aria-checked', 'true')
    await user.click(own)
    expect(own).toHaveAttribute('aria-checked', 'true')
    expect(screen.getByTestId('bare-svg')).toBeInTheDocument()
  }, 15000)

  it('puts a ring that waits on the cabinet home and answers it', async () => {
    let c = call
    const { calls } = mockApi({
      ...residentRoutes,
      'GET /modules': { body: nav },
      'GET /me/doorbell': () => ({ body: { doors: [door], calls: [c], offered: [] } }),
      'POST /me/door-calls/7/answer': () => { c = { ...c, state: 'answered', answer: 'coming', answers: [] }; return { status: 204 } },
    })
    const { user } = renderApp('/my')
    const card = await screen.findByTestId('cabinet-door-calls')
    expect(within(card).getByText(call.visitor)).toBeInTheDocument()
    await user.click(within(card).getByTestId('door-answer-7-coming'))
    await waitFor(() => expect(screen.queryByTestId('cabinet-door-calls')).toBeNull())
    expect(callsTo(calls, 'POST /me/door-calls/7/answer')[0].body).toEqual({ answer: 'coming' })
  }, 15000)

  it('gives a place a code in the panel and opens its sign to print', async () => {
    let data: DoorbellAdmin = { points: [], free: [{ entranceId: 4, title: 'Дім 1, під’їзд 4' }], settings: { callsPerDay: 30 },
      stats: { calls: 0, answered: 0, declined: 0, missed: 0, spam: 0, flatSigns: 0 }, offered: [] }
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/modules': { body: [doorbellModule] },
      'GET /admin/doorbell': () => ({ body: data }),
      'GET /admin/signs': { body: { items: [], samples: { entrance: sign, flat: sign }, houses: [] } },
      'POST /admin/doorbell/points': () => {
        data = { ...data, points: [{ id: 9, kind: 'community', name: 'Хвіртка', title: 'Хвіртка', link: sign.link, calls: 3, rings: true, actions: [] }] }
        return { status: 201, body: { id: 9 } }
      },
      'GET /admin/doorbell/points/9/sign': { body: sign },
    })
    const { user } = renderApp('/admin/modules/doorbell')
    await user.click(await screen.findByTestId('point-add'))
    await user.click(await screen.findByTestId('point-place'))
    await user.click(await screen.findByText(uk.admin.doorbell.points.own))
    await user.type(await screen.findByTestId('point-name'), 'Хвіртка')
    await user.click(screen.getByTestId('point-create'))
    expect(await screen.findByTestId('sign-pdf')).toBeInTheDocument()
    expect(callsTo(calls, 'POST /admin/doorbell/points')[0].body).toEqual({ name: 'Хвіртка' })
    expect(await screen.findByTestId('point-9')).toHaveTextContent('3')
  }, 15000)

  it('opens the design an agent linked to and says what is wrong with its file', async () => {
    const templates: SignTemplates = { samples: { entrance: sign, flat: sign }, houses: [{ id: 1, name: 'Дім 1' }],
      items: [{ id: 3, key: 'own-3', name: 'Наш', kind: 'flat', houseId: 1, enabled: true, svg }, { id: 0, key: 'enamel', name: 'Емаль', kind: 'flat', houseId: 0, enabled: true, svg }] }
    mockApi({
      ...adminRoutes,
      'GET /admin/modules': { body: [doorbellModule] },
      'GET /admin/signs': { body: templates },
      'GET /admin/doorbell': { status: 403, body: { error: { code: 'permission_denied' } } },
      'PUT /admin/signs/3': { status: 422, body: { error: { code: 'validation', fields: { svg: 'invalid' }, details: { why: 'no event attributes (onclick)' } } } },
    })
    const { user } = renderApp('/admin/modules/doorbell?tab=designs&design=3')
    expect(await screen.findByTestId('design-name')).toHaveValue('Наш')
    await user.click(screen.getByTestId('design-save'))
    expect(await screen.findByText('no event attributes (onclick)')).toBeInTheDocument()
  }, 15000)

  const openIt = { module: 'gate', moduleName: { uk: 'Ворота' }, name: 'open', label: { uk: 'Відчинити ворота' }, confirm: false }

  it('lets a visitor in from the ring and says what the lock answered', async () => {
    let c: DoorCall = { ...call, open: [{ key: 'k1', label: openIt.label, confirm: false }] }
    let ok = false
    const { calls } = mockApi({
      ...residentRoutes,
      'GET /modules': { body: nav },
      'GET /me/doorbell': () => ({ body: { doors: [door], calls: [c], offered: [] } }),
      'POST /me/door-calls/7/open': () => {
        if (ok) c = { ...c, state: 'answered', answer: 'opened', answers: [], open: [] }
        return { body: ok ? { ok, text: 'Відчинено' } : { ok, text: 'Замок не відповідає' } }
      },
    })
    const { user } = renderApp('/my/doorbell')
    await user.click(await screen.findByTestId('door-open-7-k1'))
    expect(await screen.findByTestId('door-opened-7')).toHaveTextContent('Замок не відповідає')
    ok = true
    await user.click(screen.getByTestId('door-open-7-k1'))
    expect(await screen.findByText(uk.doorbell.calls.outcome.opened)).toBeInTheDocument()
    expect(callsTo(calls, 'POST /me/door-calls/7/open')[0].body).toEqual({ key: 'k1' })
  }, 15000)

  it('makes a barrier\'s code open instead of ringing', async () => {
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/modules': { body: [doorbellModule] },
      'GET /admin/doorbell': { body: { free: [], settings: { callsPerDay: 30 }, offered: [openIt], stats: { calls: 0, answered: 0, declined: 0, missed: 0, spam: 0, flatSigns: 0 },
        points: [{ id: 9, kind: 'community', name: 'Шлагбаум', title: 'Шлагбаум', link: sign.link, calls: 0, rings: true, actions: [] }] } },
      'GET /admin/signs': { body: { items: [], samples: { entrance: sign, flat: sign }, houses: [] } },
      'PUT /admin/doorbell/points/9/use': { status: 204 },
    })
    const { user } = renderApp('/admin/modules/doorbell')
    await user.click(await screen.findByTestId('point-use-9'))
    await user.click(await screen.findByTestId('use-rings'))
    expect(screen.getByTestId('use-save')).toBeDisabled()
    await user.click(screen.getByTestId('action-gate-open'))
    await user.click(screen.getByTestId('use-save'))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/doorbell/points/9/use')[0].body)
      .toEqual({ rings: false, actions: [{ module: 'gate', action: 'open', opens: true }] }))
  }, 15000)

  it('names the place on the page a door\'s code opens', async () => {
    mockApi({ ...publicRoutes, 'GET /public/car-qr/abc': { body: { kind: 'door', place: 'Під’їзд 2', botLink: 'https://t.me/bot?start=door_abc' } } })
    renderApp('/c/abc')
    expect(await screen.findByRole('heading', { name: 'Під’їзд 2' })).toBeInTheDocument()
    expect(screen.getByText(uk.carQr.doorIntro)).toBeInTheDocument()
    expect(screen.getByTestId('car-qr-open')).toHaveAttribute('href', 'https://t.me/bot?start=door_abc')
  })
})
