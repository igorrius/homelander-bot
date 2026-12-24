import { screen, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { MyMeeting, MyVote } from '../../../api/meetings'
import { i18n } from '../../../i18n'
import uk from '../../../locales/uk.json'
import { callsTo, mockApi, type Route } from '../../../test/api'
import { residentRoutes } from '../../../test/fixtures'
import { renderApp } from '../../../test/render'

const words = uk.cabinet.meetings
const question = (id: number, title: string) => ({ id, title, resolution: '', html: `<p>${title}!</p>`, counting: 'area' as const, majority: 50, onSheet: true, withdrawn: false, files: [] })
const vote: MyVote = { id: 9, owner: 'Олена Тест', rep: false, weight: 5000, ballot: null, sheet: null, no: '',
  shares: [{ premiseId: 2, house: '', number: '17', type: 'apartment', area: 5000, ownershipId: 9, owner: 'Олена Тест', share: '1', weight: 5000 }] }
const meeting: MyMeeting = {
  id: 7, title: 'Збори 2026', state: 'open', heldOn: '2026-12-12', surveyFrom: '2026-12-13', surveyTo: '2027-01-20', questionCount: 3, trial: false,
  startedAt: '2026-12-13T10:00:00Z', cancelledAt: null, closedAt: null, updatedAt: '2026-12-10T10:00:00Z', votes: [vote],
  organisation: 'ОСББ', heldAt: '18:00', place: '', introHtml: '', surveyor: '', cancelReason: '', answers: { for: 'Підтримую', against: 'Не підтримую', abstain: '' },
  revote: false, questions: [question(5, 'Кошторис'), { ...question(6, 'Шлагбаум'), withdrawn: true }, question(8, 'Двері')], results: null, turnout: null, seeTurnout: false,
}
const sheet = (over: Partial<NonNullable<MyVote['sheet']>> = {}): MyVote['sheet'] => ({ documentId: 31, state: 'unsigned', refused: '', createdAt: '2026-12-14T10:00:00Z',
  answers: [{ questionId: 5, answer: 'for' }, { questionId: 8, answer: 'against' }], ...over })
const signDoc = { id: 31, title: 'Листок', note: '', source: 'meeting', state: 'open', sha256: 'aa', createdAt: '2026-12-14T10:00:00Z', completedAt: null, cancelledAt: null,
  signers: 1, signed: 0, confirm: 0, signatures: [], file: { id: 8, kind: 'document', fileName: 'sheet.pdf', size: 5, sha256: 'aa', uploadedAt: '2026-12-14T10:00:00Z' } }
const open = (path: string, m: MyMeeting, more: Record<string, Route> = {}) => {
  const api = mockApi({ ...residentRoutes, 'GET /me/meetings': { body: [m] }, 'GET /me/meetings/7': { body: m }, 'GET /me/signatures/31': { body: signDoc }, ...more })
  return { ...api, ...renderApp(path) }
}

describe('Voting in the cabinet', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('asks for every answer before the sheet, then offers to sign it', async () => {
    let made = false
    const { calls, user } = open('/my/meetings/7/votes/9', meeting, {
      'GET /me/meetings/7': () => ({ body: made ? { ...meeting, votes: [{ ...vote, sheet: sheet() }] } : meeting }),
      'POST /me/meetings/7/votes/9/sheet': () => { made = true; return { status: 201, body: sheet() } },
    })
    await user.click(within(await screen.findByTestId('answer-1')).getByRole('button', { name: 'Підтримую' }))
    expect(screen.queryByTestId('answer-2')).not.toBeInTheDocument() // withdrawn
    expect(screen.getByTestId('answers-next')).toBeDisabled()
    await user.click(within(screen.getByTestId('answer-3')).getByRole('button', { name: 'Не підтримую' }))
    await user.click(screen.getByTestId('answers-next'))
    expect(await screen.findByTestId('my-sign-way')).toBeInTheDocument()
    expect(callsTo(calls, 'POST /me/meetings/7/votes/9/sheet')[0]?.body).toEqual({ answers: [{ questionId: 5, answer: 'for' }, { questionId: 8, answer: 'against' }] })
    expect(screen.getByTestId('given-answers')).toHaveTextContent('3. ДверіНе підтримую')
    expect(screen.getByTestId('sheet-open')).toHaveAttribute('href', '/api/v1/me/signatures/31/document')
  }, 20000)

  it('says why a signature came too late', async () => {
    const { user } = open('/my/meetings/7/votes/9', { ...meeting, votes: [{ ...vote, sheet: sheet() }] }, {
      'POST /me/signatures/31/sign': { status: 422, body: { error: { code: 'validation', fields: { file: 'vote_closed' } } } },
    })
    await screen.findByTestId('my-sign-way')
    await user.upload(document.querySelector<HTMLInputElement>('input[type=file]')!, new File(['s'], 'sheet.p7s'))
    await user.click(screen.getByTestId('my-sign-upload'))
    expect(await screen.findByText(words.no.closed)).toBeInTheDocument()
  }, 20000)

  it('keeps a counted vote unless the voting lets people change it', async () => {
    const counted: MyVote = { ...vote, no: 'already_voted', sheet: sheet({ state: 'counted' }),
      ballot: { way: 'sheet', electronic: true, documentId: 31, signedOn: '2026-12-14', answers: sheet()!.answers } }
    const first = open('/my/meetings/7/votes/9', { ...meeting, votes: [counted] })
    expect(await screen.findByText(words.given.electronic)).toBeInTheDocument()
    expect(screen.queryByTestId('vote-again')).not.toBeInTheDocument()
    first.unmount()
    const { user } = open('/my/meetings/7/votes/9', { ...meeting, revote: true, votes: [{ ...counted, no: '' }] })
    await user.click(await screen.findByTestId('vote-again'))
    expect(within(await screen.findByTestId('answer-1')).getByRole('button', { name: 'Підтримую' })).toHaveAttribute('aria-pressed', 'true')
  }, 20000)

  it("hides an owner's answers from their representative", async () => {
    open('/my/meetings/7/votes/9', { ...meeting, votes: [{ ...vote, rep: true, no: 'already_voted',
      ballot: { way: 'sheet', electronic: false, documentId: 0, signedOn: '2026-12-14', answers: null } }] })
    expect(await screen.findByText(words.given.hidden)).toBeInTheDocument()
    expect(screen.queryByTestId('given-answers')).not.toBeInTheDocument()
  })

  it('shows the count and the turnout only where the voting lets residents see them', async () => {
    const first = open('/my/meetings/7', meeting)
    expect(await screen.findByTestId('my-question-1')).toHaveTextContent('Кошторис!')
    expect(screen.queryByRole('tab')).not.toBeInTheDocument()
    expect(screen.queryByTestId('my-meeting-turnout')).not.toBeInTheDocument()
    expect(screen.getByTestId('paper-sheet')).toHaveAttribute('href', '/api/v1/me/meetings/7/votes/9/sheet')
    first.unmount()
    const { calls, user } = open('/my/meetings/7', { ...meeting, seeTurnout: true, turnout: { premises: 10, full: 5, part: 1, area: 50000, voted: 24999 },
      results: [{ questionId: 5, number: 1, base: 'area', majority: 50, for: 24999, against: 0, abstain: 0, total: 50000, missing: 2, verdict: 'waiting' }] }, {
      'GET /me/meetings/7/turnout': { body: { items: [{ premiseId: 2, house: '', number: '17', type: 'apartment', area: 5000, state: 'full', voted: 5000 }], total: 1 } },
    })
    expect(await screen.findByTestId('my-question-1')).toHaveTextContent('49,99')
    await user.click(screen.getByRole('tab', { name: new RegExp(uk.meetings.tabs.turnout) }))
    expect(within(await screen.findByTestId('turnout-17')).queryByRole('link')).not.toBeInTheDocument()
    expect(callsTo(calls, 'GET /me/meetings/7/turnout')).toHaveLength(1)
  }, 20000)
})
