import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { Meeting } from '../../api/meetings'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminRoutes, feedModule } from '../../test/fixtures'
import { renderApp } from '../../test/render'

const on = feedModule({ code: 'meetings', nameKey: 'modules.meetings.name', descriptionKey: 'modules.meetings.description', defaultEnabled: false })
const draft: Meeting = {
  id: 7, title: 'Збори 2026', state: 'draft', heldOn: '2026-12-12', surveyFrom: '2026-12-13', surveyTo: '2027-01-20', questionCount: 1,
  startedAt: null, cancelledAt: null, updatedAt: '2026-12-10T10:00:00Z', organisation: 'ОСББ', heldAt: '18:00', place: '', intro: '', surveyor: '',
  cancelReason: '', rev: 3, ready: false,
  settings: { answers: { for: 'За', against: 'Проти', abstain: '' }, sheet: 'each', revote: false, results: 'residents', turnout: 'residents',
    houseIds: [], types: ['apartment'], fieldIds: [] },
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
    await user.type(within(q).getByLabelText(uk.meetings.question.resolution), 'Затвердити.')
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
