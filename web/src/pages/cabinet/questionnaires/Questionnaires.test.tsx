import { screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { CabinetQuestionnaire, QUnit } from '../../../api/questionnaires'
import { i18n } from '../../../i18n'
import uk from '../../../locales/uk.json'
import { callsTo, mockApi } from '../../../test/api'
import { residentRoutes } from '../../../test/fixtures'
import { currentLocation, renderApp } from '../../../test/render'

const module = { code: 'polls', nav: [{ key: 'polls', path: '/my/polls', labelKey: 'cabinet.nav.polls', icon: 'poll' }] }

const flat = (over: Partial<QUnit> = {}): QUnit => ({
  unit: 'p3', premiseId: 3, houseName: '1', number: '3', type: 'apartment', entranceNumber: 2, entranceName: '', floor: 1,
  response: null, files: [], ...over,
})

const survey = (over: Partial<CabinetQuestionnaire> = {}): CabinetQuestionnaire => ({
  id: 5, title: 'Damage survey', description: 'After the storm', audience: 'premise', allowEdit: true, resultsVisible: false, endsAt: null,
  state: 'open', closedAt: null, units: [flat()],
  schema: { pages: [{ id: 'p1', questions: [
    { id: 'premise', type: 'premise', title: '' },
    { id: 'windows', type: 'yes_no', title: 'Windows damaged?', required: true },
  ] }] },
  ...over,
})

const routes = {
  ...residentRoutes,
  'GET /modules': { body: [module] },
  'GET /questionnaires': { body: { items: [survey({ schema: undefined })] } },
  'GET /questionnaires/5': { body: survey() },
  'GET /polls': { body: { items: [], total: 0 } },
}

describe('Cabinet questionnaires', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('shows what waits on the home page and in the list', async () => {
    mockApi(routes)
    renderApp('/my')
    // Residents see one "Polls" card for every kind of poll.
    expect(await screen.findByTestId('cabinet-polls')).toBeInTheDocument()
    expect(screen.getByText(uk.cabinet.polls.waiting)).toBeInTheDocument()
    expect(screen.getByText(uk.cabinet.questionnaires.yourTurn)).toBeInTheDocument()
  })

  it('lists an advanced poll among the polls, and the old address leads there', async () => {
    mockApi(routes)
    renderApp('/my/questionnaires')
    await waitFor(() => expect(currentLocation()).toBe('/my/polls'))
    expect(await screen.findByTestId('cabinet-questionnaire-5')).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: uk.cabinet.polls.title })).toBeInTheDocument()
  })

  it('fills in the form for the flat, with its premise filled in', async () => {
    const sent = survey({ units: [flat({ response: { state: 'submitted', answers: { windows: { choices: ['yes'] } }, updatedAt: '2026-12-07T10:00:00Z',
      submittedAt: '2026-12-07T10:00:00Z', byName: 'F L', byMe: true } })] })
    const { calls } = mockApi({ ...routes, 'PUT /questionnaires/5/units/p3': { body: sent } })
    const { user } = renderApp('/my/questionnaires/5')
    expect(await screen.findByRole('heading', { name: 'Damage survey' })).toBeInTheDocument()
    expect(screen.getByText(/кв\. 3, будинок 1, під'їзд 2, поверх 1/)).toBeInTheDocument()
    await user.click(screen.getByRole('radio', { name: uk.questionnaire.fill.yes }))
    await user.click(screen.getByRole('button', { name: uk.questionnaire.fill.submit }))
    await waitFor(() => expect(callsTo(calls, 'PUT /questionnaires/5/units/p3')[0]?.body).toEqual({ answers: { windows: { choices: ['yes'] } }, submit: true }))
    expect(await screen.findByRole('button', { name: uk.cabinet.questionnaires.change })).toBeInTheDocument()
  })

  it('saves a draft without the required answers', async () => {
    const { calls } = mockApi({ ...routes, 'PUT /questionnaires/5/units/p3': { body: survey() } })
    const { user } = renderApp('/my/questionnaires/5')
    await user.click(await screen.findByRole('button', { name: uk.cabinet.questionnaires.saveDraft }))
    await waitFor(() => expect(callsTo(calls, 'PUT /questionnaires/5/units/p3')[0]?.body).toEqual({ answers: {}, submit: false }))
  })
  it('fills a phone question with the person\'s own phone, which they can change', async () => {
    const withPhone = survey({ schema: { pages: [{ id: 'p1', questions: [
      { id: 'premise', type: 'premise', title: '' },
      { id: 'phone', type: 'phone', title: 'Contact phone' },
    ] }] } })
    const { calls } = mockApi({ ...routes, 'GET /questionnaires/5': { body: withPhone }, 'PUT /questionnaires/5/units/p3': { body: withPhone } })
    const { user } = renderApp('/my/questionnaires/5')
    const input = await screen.findByRole('textbox', { name: /Contact phone/ })
    await waitFor(() => expect(input).toHaveValue('+380500000002'))
    await user.clear(input)
    await user.type(input, '+380671112233')
    await user.click(screen.getByRole('button', { name: uk.cabinet.questionnaires.saveDraft }))
    await waitFor(() => expect(callsTo(calls, 'PUT /questionnaires/5/units/p3')[0]?.body).toEqual({ answers: { phone: { text: '+380671112233' } }, submit: false }))
  })

  it('keeps a saved response as it was, without filling the phone', async () => {
    const saved = survey({ units: [flat({ response: { state: 'draft', answers: {}, updatedAt: '2026-12-07T10:00:00Z', submittedAt: null, byName: 'F L', byMe: true } })],
      schema: { pages: [{ id: 'p1', questions: [{ id: 'phone', type: 'phone', title: 'Contact phone' }] }] } })
    mockApi({ ...routes, 'GET /questionnaires/5': { body: saved } })
    renderApp('/my/questionnaires/5')
    expect(await screen.findByRole('textbox', { name: /Contact phone/ })).toHaveValue('')
  })

  it('shows the summary of a finished questionnaire that shows results', async () => {
    const summary = [{ id: 'windows', title: 'Windows damaged?', type: 'yes_no', shown: 4, answered: 4, options: [{ id: 'yes', text: '', count: 3 }, { id: 'no', text: '', count: 1 }],
      otherTexts: [], avg: null, min: null, max: null, texts: [], files: 0, checked: 0 }]
    mockApi({ ...routes, 'GET /questionnaires/5': { body: survey({ state: 'closed', resultsVisible: true, closedAt: '2026-12-08T10:00:00Z' }) },
      'GET /questionnaires/5/summary': { body: { summary } } })
    renderApp('/my/questionnaires/5')
    const box = await screen.findByTestId('questionnaire-summary')
    expect(box).toHaveTextContent('3 · 75%')
  })
  it('lists every premise of a person with many, one per line, and answers for the one picked', async () => {
    const sentResp = { state: 'submitted' as const, answers: {}, updatedAt: '2026-12-07T10:00:00Z', submittedAt: '2026-12-07T10:00:00Z', byName: 'F L', byMe: true }
    const units = [
      flat({ unit: 'p157', premiseId: 157, number: '157', response: sentResp }),
      flat({ unit: 'p296', premiseId: 296, number: '296', response: sentResp }),
      ...['1062', '1062а', '1062б', '1062в', '1212'].map((n, i) => flat({ unit: `p${1000 + i}`, premiseId: 1000 + i, number: n, floor: 25 })),
    ]
    const { calls } = mockApi({ ...routes, 'GET /questionnaires/5': { body: survey({ units }) },
      'PUT /questionnaires/5/units/p1004': { body: survey({ units }) } })
    const { user } = renderApp('/my/questionnaires/5')
    expect(await screen.findByText(i18n.t('cabinet.questionnaires.unitsSent', { n: 2, of: 7 }))).toBeInTheDocument()
    for (const u of units) expect(screen.getByTestId(`pick-${u.unit}`)).toBeVisible()
    await user.click(screen.getByTestId('pick-p1004'))
    expect(screen.getByTestId('unit-p1004')).toHaveTextContent(/кв\. 1212/)
    await user.click(screen.getByRole('radio', { name: uk.questionnaire.fill.yes }))
    await user.click(screen.getByRole('button', { name: uk.questionnaire.fill.submit }))
    await waitFor(() => expect(callsTo(calls, 'PUT /questionnaires/5/units/p1004')).toHaveLength(1))
  })
})
