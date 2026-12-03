import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { cabinetPoll, pollsCabinetModule, residentRoutes } from '../../test/fixtures'
import { renderApp } from '../../test/render'

const routes = {
  ...residentRoutes,
  'GET /modules': { body: [pollsCabinetModule] },
  'GET /polls': { body: { items: [cabinetPoll()], total: 1 } },
  'GET /polls/7': { body: cabinetPoll() },
}

describe('Cabinet polls', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('votes for the flat', async () => {
    const voted = { unit: 'p3', houseName: '1', number: '3', type: 'apartment' as const, options: [0], version: 1, castByName: 'F L', castAt: '2026-12-01T10:00:00Z' }
    const { calls } = mockApi({ ...routes, 'POST /polls/7/vote': { body: voted } })
    const { user } = renderApp('/my/polls/7')
    expect(await screen.findByRole('heading', { name: 'Cameras in the yard?' })).toBeInTheDocument()
    expect(screen.getByText(/4 з 10/)).toBeInTheDocument()
    // Turnout only while it runs: no results.
    expect(screen.queryByTestId('poll-results')).not.toBeInTheDocument()
    await user.click(screen.getByRole('radio', { name: 'За' }))
    await user.click(screen.getByRole('button', { name: uk.cabinet.polls.vote }))
    await waitFor(() => expect(callsTo(calls, 'POST /polls/7/vote')[0]?.body).toEqual({ unit: 'p3', options: [0], version: 0 }))
  })

  it('asks before changing the vote someone of the flat already cast', async () => {
    const conflict = { unit: 'p3', houseName: '1', number: '3', type: 'apartment' as const, options: [1], version: 2, castByName: 'Olena K', castAt: '2026-12-01T16:40:00Z' }
    let n = 0
    const { calls } = mockApi({
      ...routes,
      'POST /polls/7/vote': () => (n++ === 0 ? { status: 409, body: { error: { code: 'conflict' }, conflict } } : { body: { ...conflict, options: [0], version: 3 } }),
    })
    const { user } = renderApp('/my/polls/7')
    await user.click(await screen.findByRole('radio', { name: 'За' }))
    await user.click(screen.getByRole('button', { name: uk.cabinet.polls.vote }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByText(/Olena K/)).toBeInTheDocument()
    expect(within(dialog).getByText(/Проти/)).toBeInTheDocument()
    await user.click(within(dialog).getByRole('button', { name: uk.cabinet.polls.changeConfirm }))
    await waitFor(() => expect(callsTo(calls, 'POST /polls/7/vote')[1]?.body).toEqual({ unit: 'p3', options: [0], version: 2 }))
  })

  it('asks consent before an open vote counts, where the rules want it', async () => {
    let agreed = false
    const consent = { purpose: 'polls.open_vote', category: 'visibility', title: 'Відкрите голосування', description: '', data: [], optional: false,
      given: false, renewal: false, last: null, documentId: 51, version: 1, html: '<p>Згода показувати відповідь квартири.</p>' }
    const voted = { unit: 'p3', houseName: '1', number: '3', type: 'apartment' as const, options: [0], version: 1, castByName: 'F L', castAt: '2026-12-01T10:00:00Z' }
    const { calls } = mockApi({ ...routes, 'GET /polls/7': { body: cabinetPoll({ openVote: true }) },
      'GET /me/consents/polls.open_vote': { body: consent },
      'POST /me/consents': () => { agreed = true; return { status: 201, body: {} } },
      'POST /polls/7/vote': () => agreed ? { body: voted }
        : { status: 409, body: { error: { code: 'consent_required', details: { purpose: 'polls.open_vote', documentId: '51', renewal: 'false' } } } } })
    const { user } = renderApp('/my/polls/7')
    expect(await screen.findByText(uk.cabinet.polls.openVoteNotice)).toBeInTheDocument()
    await user.click(screen.getByRole('radio', { name: 'За' }))
    await user.click(screen.getByRole('button', { name: uk.cabinet.polls.vote }))
    const ask = await screen.findByTestId('consent-dialog')
    expect(await within(ask).findByText('Згода показувати відповідь квартири.')).toBeInTheDocument()
    await user.click(within(ask).getByRole('button', { name: uk.consent.agree }))
    await waitFor(() => expect(callsTo(calls, 'POST /polls/7/vote')).toHaveLength(2))
    expect(callsTo(calls, 'POST /me/consents')[0].body).toEqual({ purpose: 'polls.open_vote', documentId: 51 })
  }, 15000)

  it('shows results and the flats of a finished open vote', async () => {
    mockApi({ ...routes, 'GET /polls/7': { body: cabinetPoll({ state: 'closed', openVote: true, myTurn: false, mine: [],
      results: { counts: [7, 3], cast: 10, eligible: 12, passed: null }, apartments: [{ houseName: '1', number: '3', type: 'apartment', options: [0] }] }) } })
    renderApp('/my/polls/7')
    const results = await screen.findByTestId('poll-results')
    expect(within(results).getByText('70%')).toBeInTheDocument()
    expect(screen.getByTestId('poll-apartments')).toHaveTextContent('3')
  })

  it('lists open polls on the home page when the flat has not voted', async () => {
    mockApi(routes)
    renderApp('/my')
    const card = await screen.findByTestId('cabinet-polls')
    expect(within(card).getByText('Cameras in the yard?')).toBeInTheDocument()
  })

  it('asks before changing a vote someone else of the flat cast', async () => {
    const byOlena = { unit: 'p3', houseName: '1', number: '3', type: 'apartment' as const, options: [1], version: 2, castByName: 'Olena K', castByMe: false, castAt: '2026-12-01T16:40:00Z' }
    const { calls } = mockApi({ ...routes, 'GET /polls/7': { body: cabinetPoll({ myTurn: false, mine: [byOlena] }) },
      'POST /polls/7/vote': { body: { ...byOlena, options: [0], version: 3, castByMe: true } } })
    const { user } = renderApp('/my/polls/7')
    await user.click(await screen.findByRole('button', { name: uk.cabinet.polls.change }))
    await user.click(screen.getByRole('radio', { name: 'За' }))
    await user.click(screen.getByRole('button', { name: uk.cabinet.polls.vote }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByText(/Olena K/)).toBeInTheDocument()
    expect(callsTo(calls, 'POST /polls/7/vote')).toHaveLength(0)
    await user.click(within(dialog).getByRole('button', { name: uk.cabinet.polls.changeConfirm }))
    await waitFor(() => expect(callsTo(calls, 'POST /polls/7/vote')[0]?.body).toEqual({ unit: 'p3', options: [0], version: 2 }))
  })

  it('pages and searches the flats of a finished open vote', async () => {
    const apartments = Array.from({ length: 60 }, (_, i) => ({ houseName: '1', number: String(i + 1), type: 'apartment' as const, options: [0] }))
    mockApi({ ...routes, 'GET /polls/7': { body: cabinetPoll({ state: 'closed', openVote: true, myTurn: false, mine: [],
      results: { counts: [60, 0], cast: 60, eligible: 60, passed: null }, apartments }) } })
    const { user } = renderApp('/my/polls/7')
    const list = await screen.findByTestId('poll-apartments')
    expect(within(list).getAllByTestId('poll-apartment')).toHaveLength(50)
    await user.type(within(list).getByRole('textbox'), '57')
    expect(within(list).getAllByTestId('poll-apartment')).toHaveLength(1)
  })

  it('pages the list of finished polls', async () => {
    const { calls } = mockApi({ ...routes, 'GET /polls': { body: { items: Array.from({ length: 20 }, (_, i) => cabinetPoll({ id: i + 1, state: 'closed' })), total: 45 } } })
    const { user } = renderApp('/my/polls?tab=finished')
    await screen.findAllByTestId(/cabinet-poll-/)
    await user.click(screen.getByRole('button', { name: '3' }))
    await waitFor(() => expect(callsTo(calls, 'GET /polls').some((c) => c.query.get('page') === '3' && c.query.get('tab') === 'finished')).toBe(true))
  })
})

describe('The poll report in the cabinet', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('offers the PDF to a resident in the poll\'s scope', async () => {
    const saved: string[] = []
    URL.createObjectURL = vi.fn(() => 'blob:report')
    URL.revokeObjectURL = vi.fn()
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      saved.push(this.download)
    })
    const { calls } = mockApi({ ...routes, 'GET /polls/7': { body: cabinetPoll({ report: true }) }, 'GET /polls/7/report/pdf': { body: '%PDF' } })
    const { user } = renderApp('/my/polls/7')
    await user.click(await screen.findByRole('button', { name: uk.reports.button }))
    await waitFor(() => expect(callsTo(calls, 'GET /polls/7/report/pdf')).toHaveLength(1))
    await waitFor(() => expect(saved).toEqual(['poll-7-report-open.pdf']))
    vi.restoreAllMocks()
  })

  it('shows no button out of scope', async () => {
    mockApi(routes)
    renderApp('/my/polls/7')
    expect(await screen.findByRole('heading', { name: 'Cameras in the yard?' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: uk.reports.button })).not.toBeInTheDocument()
  })

  it('says the server is busy in words', async () => {
    mockApi({ ...routes, 'GET /polls/7': { body: cabinetPoll({ report: true }) },
      'GET /polls/7/report/pdf': { status: 503, body: { error: { code: 'report_timeout' } } } })
    const { user } = renderApp('/my/polls/7')
    await user.click(await screen.findByRole('button', { name: uk.reports.button }))
    expect(await screen.findByTestId('report-error')).toHaveTextContent(uk.errors.report_timeout)
  })
})
