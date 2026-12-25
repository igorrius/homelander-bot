import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Meeting } from '../../api/meetings'
import { i18n } from '../../i18n'
import { openKeyFile } from '../../lib/kep/client'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminRoutes, feedModule } from '../../test/fixtures'
import { renderApp } from '../../test/render'

vi.mock('../../lib/kep/client', () => ({ openKeyFile: vi.fn() }))
const noProtocol = { number: '', date: '', chair: '', secretary: '', course: '', documentId: 0 }
const on = feedModule({ code: 'meetings', nameKey: 'modules.meetings.name', descriptionKey: 'modules.meetings.description', defaultEnabled: false })
const draft: Meeting = {
  id: 7, title: 'Збори 2026', state: 'draft', heldOn: '2026-12-12', surveyFrom: '2026-12-13', surveyTo: '2027-01-20', questionCount: 1, trial: false,
  startedAt: null, cancelledAt: null, closedAt: null, updatedAt: '2026-12-10T10:00:00Z', organisation: 'ОСББ', heldAt: '18:00', place: '', intro: '', surveyor: '',
  cancelReason: '', rev: 3, ready: false, tell: 0, protocol: noProtocol,
  settings: { answers: { for: 'За', against: 'Проти', abstain: '' }, sheet: 'each', revote: false, results: 'residents', turnout: 'residents',
    houseIds: [], types: ['apartment'], fieldIds: [], trial: false, tell: 'voters', labelIds: [] },
  questions: [{ id: 5, title: 'Кошторис', resolution: '', counting: 'area', majority: 50, onSheet: true, withdrawn: false, files: [] }],
  roll: { premises: 10, area: 50000, votes: 1, owners: 1, weight: 5000, confirmed: 1, pending: 0 },
  issues: [{ code: 'no_resolution', blocks: true, question: 1, count: 0, names: [] }],
}
const routes = { ...adminRoutes, 'GET /admin/modules': { body: [feedModule(), on] }, 'GET /admin/meetings/7': { body: draft } }

describe('MeetingPage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('leads from an issue to its question and saves the whole draft', async () => {
    const saved = { ...draft, rev: 4, ready: true, issues: [], questions: [{ ...draft.questions[0], resolution: 'Затвердити.' }] }
    const { calls } = mockApi({ ...routes, 'PUT /admin/meetings/7': { body: saved } })
    const { user } = renderApp('/admin/meetings/7')
    const card = await screen.findByTestId('readiness')
    expect(within(card).getByRole('button', { name: uk.meetings.start.button })).toBeDisabled()
    await user.click(within(card).getByRole('button', { name: /1/ }))
    const q = await screen.findByTestId('question-1')
    await user.type(within(q).getAllByRole('textbox')[1], 'Затвердити.')
    await user.click(screen.getByTestId('meeting-save'))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/meetings/7')[0]?.body).toMatchObject({
      rev: 3, title: 'Збори 2026', questions: [{ id: 5, resolution: 'Затвердити.', fileIds: [] }],
    }))
    await waitFor(() => expect(within(screen.getByTestId('readiness')).getByRole('button', { name: uk.meetings.start.button })).toBeEnabled())
    expect(screen.queryByTestId('save-bar')).not.toBeInTheDocument()
  }, 15000)

  it('sets the answer words from a preset', async () => {
    const { calls } = mockApi({ ...routes, 'PUT /admin/meetings/7': { body: draft } })
    const { user } = renderApp('/admin/meetings/7')
    await user.click(await screen.findByRole('tab', { name: uk.meetings.tabs.settings }))
    const a = uk.meetings.answers.support
    await user.click(await screen.findByText(`${a.for} / ${a.against}`))
    await user.click(screen.getByTestId('meeting-save'))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/meetings/7')[0]?.body).toMatchObject({ settings: { answers: { for: a.for, against: a.against } } }))
  }, 15000)
})

describe('A running voting', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })
  const open: Meeting = { ...draft, state: 'open', startedAt: '2026-12-13T10:00:00Z', issues: [],
    questions: [draft.questions[0], { ...draft.questions[0], id: 6, title: 'Ремонт' }] }
  const results = {
    questions: [
      { questionId: 5, number: 1, base: 'area', majority: 50, for: 24999, against: 0, abstain: 0, total: 50000, missing: 2, verdict: 'waiting' },
      { questionId: 6, number: 2, base: 'area', majority: 50, for: 30000, against: 0, abstain: 0, total: 50000, missing: 0, verdict: 'accepted' },
    ],
    turnout: { premises: 10, full: 6, part: 0, area: 50000, voted: 30000, owners: 6, sheets: 6, atMeeting: 0, electronic: 2, checking: 1, unsigned: 0, noScan: 0, invalid: 0, annulled: 0 },
    ownersTotal: 0, ownersKnown: false, needOwners: false,
    reminders: { people: 3, invitedAt: '2026-12-13T10:00:00Z', remindedAt: null },
  }
  const voter = { ownershipId: 9, ownerId: 3, name: 'Олена Тест', rep: '', share: '1/1', weight: 5000, voted: '', ballotId: 0, sheetDone: false }
  const votes = {
    ...routes, 'GET /admin/meetings/7': { body: open }, 'GET /admin/meetings/7/results': { body: results },
    'GET /admin/meetings/7/ballots': { body: { items: [], total: 0 } },
    'GET /admin/meetings/7/find-voters': { body: { items: [{ premiseId: 2, house: '', number: '17', type: 'apartment', area: 5000, voters: [voter], free: '1/1' }] } },
  }

  it('never rounds a missing vote up to the half', async () => {
    mockApi(votes)
    renderApp('/admin/meetings/7')
    const q = await screen.findByTestId('result-1')
    expect(q).toHaveTextContent('49,99')
    expect(q).toHaveTextContent(uk.meetings.results.verdict.waiting)
    expect(screen.getByTestId('result-2')).toHaveTextContent(uk.meetings.results.verdict.accepted)
  })

  it('saves a sheet only when every question is answered', async () => {
    const { calls } = mockApi({ ...votes, 'POST /admin/meetings/7/ballots': { status: 201, body: {} } })
    const { user } = renderApp('/admin/meetings/7')
    await user.click(await screen.findByRole('tab', { name: new RegExp(uk.meetings.tabs.ballots) }))
    await user.click(await screen.findByTestId('ballot-add'))
    const form = await screen.findByRole('dialog')
    await user.type(within(form).getByPlaceholderText(uk.meetings.voters.search), '17')
    await user.click(await within(form).findByText('Олена Тест'))
    await user.type(within(form).getByLabelText(new RegExp(uk.meetings.ballot.signedOn)), '14.12.2026')
    await user.click(within(within(form).getByTestId('answer-1')).getByRole('button', { name: 'За' }))
    expect(screen.getByTestId('ballot-next')).toBeDisabled()
    await user.click(within(within(form).getByTestId('answer-2')).getByRole('button', { name: 'Проти' }))
    await user.click(screen.getByTestId('ballot-next'))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/meetings/7/ballots')[0]?.body).toMatchObject({
      way: 'sheet', signedOn: '2026-12-14', shares: [{ ownershipId: 9 }], invalid: '', replace: false,
      answers: [{ questionId: 5, answer: 'for' }, { questionId: 6, answer: 'against' }],
    }))
  }, 20000)

  it('changes where the reports go while people vote', async () => {
    const rule = { id: 3, report: 'all', at: '10:00', onClose: true, active: true, labelIds: [1], sections: [], lastAt: null, lastPlaces: 0, lastError: '' }
    const { calls } = mockApi({ ...votes, 'GET /admin/meetings/7/sends': { body: { items: [rule] } }, 'GET /admin/labels': { body: [] }, 'GET /admin/chats': { body: [] },
      'GET /admin/meetings/7/sections': { body: { items: [{ key: 'e1', name: 'Секція 1', premises: 5 }] } }, 'PUT /admin/meetings/7/sends': { body: { items: [{ ...rule, active: false }] } } })
    const { user } = renderApp('/admin/meetings/7')
    await user.click(await screen.findByRole('tab', { name: new RegExp(uk.meetings.tabs.sends) }))
    const card = await screen.findByTestId('send-1')
    expect(within(card).getByRole('button', { name: uk.meetings.sends.now })).toBeEnabled()
    await user.click(within(card).getByLabelText(uk.meetings.sends.active))
    expect(within(card).getByRole('button', { name: uk.meetings.sends.now })).toBeDisabled()
    await user.click(screen.getByRole('button', { name: uk.meetings.sends.report.section }))
    expect(within(await screen.findByTestId('send-2')).getByText('Секція 1')).toBeInTheDocument()
    await user.click(within(screen.getByTestId('send-2')).getByRole('button', { name: uk.meetings.sends.delete }))
    await user.click(screen.getByTestId('sends-save'))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/meetings/7/sends')[0]?.body).toMatchObject({ items: [{ id: 3, active: false, labelIds: [1] }] }))
    await waitFor(() => expect(screen.queryByTestId('sends-bar')).not.toBeInTheDocument())
  }, 20000)

  it('reminds the people who have not voted and says why it can not', async () => {
    let first = true
    const { calls } = mockApi({ ...votes, 'POST /admin/meetings/7/remind': () => {
      const r = first ? { status: 200, body: { people: 3 } } : { status: 422, body: { error: { code: 'validation', fields: { remind: 'too_often' } } } }
      first = false
      return r
    } })
    const { user } = renderApp('/admin/meetings/7')
    const card = await screen.findByTestId('reminders')
    expect(card).toHaveTextContent('3')
    for (let i = 1; i <= 2; i++) {
      await user.click(screen.getByTestId('remind'))
      const dialog = await screen.findByRole('dialog')
      await user.click(within(dialog).getByRole('button', { name: uk.common.confirm }))
      await waitFor(() => expect(callsTo(calls, 'POST /admin/meetings/7/remind')).toHaveLength(i))
      await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    }
    expect(await within(card).findByText(uk.meetings.remind.error.too_often)).toBeInTheDocument()
  }, 20000)

  it('opens a sheet signed in the cabinet instead of asking for a scan', async () => {
    const ballot = { id: 4, way: 'sheet', electronic: true, signedOn: '2026-12-14', signer: '', document: '', weight: 5000, answers: [{ questionId: 5, answer: 'for' }],
      shares: [{ premiseId: 2, house: '', number: '17', type: 'apartment', area: 5000, ownershipId: 9, owner: 'Олена Тест', share: '1', weight: 5000 }],
      invalid: '', note: '', files: [], createdAt: '2026-12-14T10:00:00Z', annulledAt: null, annulReason: '' }
    mockApi({ ...votes, 'GET /admin/meetings/7/ballots': { body: { items: [ballot], total: 1 } } })
    const { user } = renderApp('/admin/meetings/7')
    await user.click(await screen.findByRole('tab', { name: new RegExp(uk.meetings.tabs.ballots) }))
    const row = await screen.findByTestId('ballot-4')
    expect(row).toHaveTextContent(uk.meetings.ballot.way.electronic)
    expect(row).toHaveTextContent(uk.meetings.ballot.status.counted)
    await user.click(row)
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByText(uk.meetings.ballot.copy).closest('a')).toHaveAttribute('href', expect.stringContaining('/admin/meetings/7/ballots/4/copy'))
    expect(within(dialog).queryByText(uk.meetings.ballot.scan)).not.toBeInTheDocument()
  }, 20000)
})

describe('The end of a voting', () => {
  beforeEach(async () => {
    vi.mocked(openKeyFile).mockReset()
    await i18n.changeLanguage('uk')
  })
  const closed: Meeting = { ...draft, state: 'closed', startedAt: '2026-12-13T10:00:00Z', closedAt: '2027-01-21T10:00:00Z', issues: [] }
  const signatures = feedModule({ code: 'signatures', nameKey: 'modules.signatures.name', descriptionKey: 'modules.signatures.description' })
  const cs = { sheets: 4, signed: 1, waiting: 0, confirmDoc: 0, left: [{ ballotId: 11, reason: '' }, { ballotId: 12, reason: '' }, { ballotId: 13, reason: '' }],
    surveyor: 'Коваленко О. П.', certName: '' }
  const base = { ...routes, 'GET /admin/modules': { body: [feedModule(), on, signatures] }, 'GET /admin/meetings/7': { body: closed },
    'GET /admin/meetings/7/ballots': { body: { items: [], total: 0 } } }
  const url = (n: number) => `/admin/meetings/7/countersign/${n}`

  async function openKey(name: string, replies: Record<number, unknown>) {
    let left = cs.left
    const api = mockApi({ ...base, 'GET /admin/meetings/7/countersign': () => ({ body: { ...cs, signed: 4 - left.length, left } }),
      ...Object.fromEntries(cs.left.flatMap(({ ballotId: n }) => [[`GET ${url(n)}/document`, { body: `sheet ${n}` }],
        [`POST ${url(n)}`, () => { left = left.filter((x) => x.ballotId !== n); return { status: 201, body: replies[n] ?? { status: 'valid' } } }]])) })
    const sign = vi.fn(async () => new Uint8Array([1, 2]))
    const close = vi.fn()
    vi.mocked(openKeyFile).mockResolvedValue({ sign, close, certs: [{ keyId: 'A', name, organisation: '', issuer: 'Надавач', validFrom: '2020-01-01T00:00:00Z',
      validTo: '2090-01-01T00:00:00Z', qualified: true, qscd: false }] })
    const { user } = renderApp('/admin/meetings/7')
    await user.click(await screen.findByRole('tab', { name: new RegExp(uk.meetings.tabs.ballots) }))
    await user.click(await screen.findByTestId('countersign-open'))
    await user.upload(document.querySelector<HTMLInputElement>('input[type=file]')!, new File(['key'], 'key.jks'))
    await user.type(screen.getByTestId('key-password'), 'secret')
    await user.click(screen.getByTestId('key-open'))
    await screen.findByTestId('key-cert-facts')
    return { ...api, user, sign, close }
  }
  const sent = (calls: Parameters<typeof callsTo>[0]) => cs.left.map(({ ballotId: n }) => callsTo(calls, `POST ${url(n)}`).length)

  it('signs every sheet with a key opened once', async () => {
    const { calls, user, sign, close } = await openKey('КОВАЛЕНКО ОЛЕНА', {})
    expect(screen.queryByText(/видано на ім/)).not.toBeInTheDocument()
    await user.click(screen.getByTestId('key-sign'))
    expect(await screen.findByText(uk.meetings.countersign.done)).toBeInTheDocument()
    expect(sent(calls)).toEqual([1, 1, 1])
    expect(sign).toHaveBeenCalledTimes(3)
    expect(openKeyFile).toHaveBeenCalledTimes(1)
    expect(close).toHaveBeenCalled()
  }, 15000)

  it('stops at a refused signature and warns about another name', async () => {
    const { calls, user } = await openKey('ІНШИЙ ПЕТРО', { 12: { status: 'rejected', reason: 'revoked' } })
    expect(screen.getByText(/видано на ім’я ІНШИЙ ПЕТРО/)).toBeInTheDocument()
    await user.click(screen.getByTestId('key-sign'))
    expect(await screen.findByText(new RegExp(uk.signatures.reason.revoked))).toBeInTheDocument()
    expect(sent(calls)).toEqual([1, 1, 0])
  }, 15000)

  it('saves the protocol and offers to send it once it is saved', async () => {
    const saved = { ...closed, protocol: { ...noProtocol, chair: 'Коваленко' } }
    const { calls } = mockApi({ ...base, 'PUT /admin/meetings/7/protocol': { body: saved } })
    const { user } = renderApp('/admin/meetings/7')
    await user.click(await screen.findByRole('tab', { name: uk.meetings.tabs.protocol }))
    await user.type(await screen.findByLabelText(uk.meetings.protocol.chair), 'Коваленко')
    expect(screen.getByTestId('protocol-send-open')).toBeDisabled()
    await user.click(screen.getByTestId('protocol-save'))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/meetings/7/protocol')[0]?.body).toMatchObject({ chair: 'Коваленко' }))
    await waitFor(() => expect(screen.getByTestId('protocol-send-open')).toBeEnabled())
  }, 15000)
})
