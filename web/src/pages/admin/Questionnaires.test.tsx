import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { AdminModule } from '../../api/types'
import type { AdminQuestionnaire } from '../../api/questionnaires'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminRoutes, labels } from '../../test/fixtures'
import { currentLocation, renderApp } from '../../test/render'

const module: AdminModule = {
  code: 'polls', nameKey: 'modules.polls.name', descriptionKey: 'modules.polls.description',
  enabled: true, defaultEnabled: true, updatedAt: null, updatedBy: null,
}

function questionnaire(over: Partial<AdminQuestionnaire> = {}): AdminQuestionnaire {
  return {
    id: 7, title: 'Damage survey', description: '', audience: 'premise', houseIds: [], entranceIds: [], statusIds: [], premiseTypes: ['apartment'],
    targetLabelIds: [], labelIds: [], allowEdit: true, resultsVisible: false, endsAt: null, state: 'draft', publishedAt: null, closedAt: null,
    cancelReason: '', remindedAt: null, announceOnly: false, stats: { audience: 10, submitted: 0, drafts: 0 }, createdAt: '2026-12-07T10:00:00Z', updatedAt: '2026-12-07T10:00:00Z',
    createdBy: { id: 1, name: 'Admin' }, updatedBy: null,
    schema: { pages: [
      { id: 'p1', title: 'Windows', questions: [
        { id: 'q1', type: 'yes_no', title: 'Are the windows damaged?', required: true },
        { id: 'q2', type: 'phone', title: 'Contact phone' },
      ] },
      { id: 'p2', title: 'Damaged windows', show: { question: 'q1', op: 'equals', values: ['yes'] }, questions: [
        { id: 'q3', type: 'yes_no', title: 'Covered them yourself?' },
      ] },
    ] },
    ...over,
  }
}

const routes = {
  ...adminRoutes,
  'GET /admin/modules': { body: [module] },
  'GET /admin/labels': { body: labels },
  'GET /admin/questionnaires': { body: { items: [questionnaire({ state: 'open', stats: { audience: 10, submitted: 4, drafts: 1 } })], total: 1 } },
  'GET /admin/questionnaires/7': { body: questionnaire() },
}

describe('Questionnaires in the admin panel', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('lists advanced polls in the polls section and opens one', async () => {
    mockApi({ ...routes, 'GET /admin/polls': { body: { items: [], total: 0 } } })
    const { user } = renderApp('/admin/modules/questionnaires')
    // The old address leads to the one polls section.
    await waitFor(() => expect(currentLocation()).toBe('/admin/modules/polls'))
    const nav = await screen.findByRole('navigation')
    expect(await within(nav).findByRole('link', { name: uk.admin.nav.polls })).toHaveAttribute('href', '/admin/modules/polls')
    expect(within(nav).queryByRole('link', { name: /Анкет/ })).toBeNull()
    expect(await screen.findByText('Відповіли 4 з 10')).toBeInTheDocument()
    expect(screen.getByText(uk.admin.polls.kind.advanced)).toBeInTheDocument()
    await user.click(screen.getByRole('link', { name: 'Damage survey' }))
    await waitFor(() => expect(currentLocation()).toBe('/admin/modules/questionnaires/7'))
  })

  it('builds a form: adds a page and a choice question, saves the draft', async () => {
    const { calls } = mockApi({ ...routes, 'POST /admin/questionnaires': { status: 201, body: questionnaire({ id: 9 }) },
      'GET /admin/questionnaires/9': { body: questionnaire({ id: 9 }) } })
    const { user } = renderApp('/admin/modules/questionnaires/new')
    await user.type(await screen.findByLabelText(new RegExp(uk.admin.questionnaires.form.title)), 'Parking census')
    await user.click(screen.getByRole('button', { name: uk.questionnaire.builder.addQuestion }))
    await user.click(await screen.findByRole('menuitem', { name: uk.questionnaire.types.single }))
    await user.type(screen.getByLabelText(uk.questionnaire.builder.question), 'Do you have a car?')
    await user.type(screen.getByRole('textbox', { name: 'Варіант 1' }), 'One')
    await user.type(screen.getByRole('textbox', { name: 'Варіант 2' }), 'Two')
    await user.click(screen.getByRole('button', { name: uk.questionnaire.builder.addPage }))
    await user.click(screen.getByRole('button', { name: uk.admin.questionnaires.form.saveDraft }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/questionnaires')).toHaveLength(1))
    const body = callsTo(calls, 'POST /admin/questionnaires')[0].body as Record<string, unknown>
    expect(body).toMatchObject({ title: 'Parking census', audience: 'premise', clearEnd: true, schema: { pages: [
      { id: 'p1', questions: [{ id: 'q1', type: 'single', title: 'Do you have a car?', options: [{ id: 'o1', text: 'One' }, { id: 'o2', text: 'Two' }] }] },
      { id: 'p2', questions: [] },
    ] } })
    await waitFor(() => expect(currentLocation()).toBe('/admin/modules/questionnaires/9'))
  }, 20000)

  it('saves "announcement only" so residents get no personal invitation', async () => {
    const { calls } = mockApi({ ...routes, 'PATCH /admin/questionnaires/7': { body: questionnaire({ announceOnly: true }) } })
    const { user } = renderApp('/admin/modules/questionnaires/7')
    await user.click(await screen.findByRole('tab', { name: uk.admin.questionnaires.tabs.settings }))
    await user.click(await screen.findByRole('switch', { name: new RegExp(uk.admin.questionnaires.form.announceOnly) }))
    await user.click(screen.getByRole('button', { name: uk.admin.questionnaires.form.saveDraft }))
    await waitFor(() => expect(callsTo(calls, 'PATCH /admin/questionnaires/7')[0]?.body).toMatchObject({ announceOnly: true }))
  }, 20000)

  it('previews the form with Back/Next, required answers and a conditional page', async () => {
    mockApi(routes)
    const { user } = renderApp('/admin/modules/questionnaires/7')
    await user.click(await screen.findByRole('tab', { name: uk.admin.questionnaires.tabs.preview }))
    // The windows page is hidden until windows are damaged: one page, so Send is on it.
    const send = await screen.findByRole('button', { name: uk.admin.questionnaires.form.previewSubmit })
    expect(screen.queryByText('Сторінка 1 з 2')).not.toBeInTheDocument()
    await user.click(send)
    expect(await screen.findByText(uk.validation.required)).toBeInTheDocument()
    await user.click(screen.getByRole('radio', { name: uk.questionnaire.fill.yes }))
    expect(await screen.findByText('Сторінка 1 з 2')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: uk.questionnaire.fill.next }))
    expect(await screen.findByText('Covered them yourself?')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: uk.questionnaire.fill.back }))
    expect(await screen.findByText('Are the windows damaged?')).toBeInTheDocument()
  }, 20000)

  it('previews a phone question filled with the admin\'s own phone, as residents get theirs', async () => {
    mockApi(routes)
    const { user } = renderApp('/admin/modules/questionnaires/7')
    await user.click(await screen.findByRole('tab', { name: uk.admin.questionnaires.tabs.preview }))
    const phone = await screen.findByRole('textbox', { name: /Contact phone/ })
    await waitFor(() => expect(phone).toHaveValue('+380500000001'))
    await user.clear(phone)
    expect(phone).toHaveValue('')
  }, 20000)

  it('shows server errors on the question they are about', async () => {
    mockApi({ ...routes, 'POST /admin/questionnaires/7/publish': { status: 422,
      body: { error: { code: 'validation', fields: { 'pages.0.questions.1.title': 'required' } } } } ,
      'PATCH /admin/questionnaires/7': { body: questionnaire() } })
    const { user } = renderApp('/admin/modules/questionnaires/7')
    await user.click(await screen.findByRole('button', { name: uk.admin.questionnaires.form.publish }))
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    expect(await screen.findByText(uk.admin.questionnaires.form.formErrors)).toBeInTheDocument()
    expect(within(screen.getByTestId('question-q2')).getByText(uk.validation.required)).toBeInTheDocument()
  }, 20000)
  it('shows the answers of an open questionnaire: summary, responses and one response', async () => {
    const row = { unit: 'p3', premiseId: 3, houseName: '1', number: '3', type: 'apartment', entranceNumber: 2, entranceName: '', floor: 1,
      personName: '', state: 'submitted', answers: { q1: { choices: ['no'] }, q2: { text: '+380501234567' } }, byName: 'Olena K', via: 'cabinet',
      updatedAt: '2026-12-07T10:00:00Z', submittedAt: '2026-12-07T10:00:00Z', files: [], inAudience: true }
    const results = { audience: 2, submitted: 1, drafts: 0, rows: [row, { ...row, unit: 'p4', number: '4', state: 'none', answers: {}, byName: '', submittedAt: null, updatedAt: null }],
      summary: [{ id: 'q1', title: 'Are the windows damaged?', type: 'yes_no', shown: 1, answered: 1, options: [{ id: 'yes', text: '', count: 0 }, { id: 'no', text: '', count: 1 }],
        otherTexts: [], avg: null, min: null, max: null, texts: [], files: 0, checked: 0 }] }
    mockApi({ ...routes, 'GET /admin/questionnaires/7': { body: questionnaire({ state: 'open' }) }, 'GET /admin/questionnaires/7/results': { body: results } })
    const { user } = renderApp('/admin/modules/questionnaires/7')
    const card = await screen.findByTestId('summary-q1')
    expect(within(card).getByText(/1 · 100%/)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /XLSX/ })).toHaveAttribute('href', '/api/v1/admin/questionnaires/7/export/xlsx?lang=uk')
    await user.click(screen.getByText(/Відповіді \(2\)/))
    expect(screen.getByTestId('row-p4')).toHaveTextContent(uk.questionnaire.results.state.none)
    await user.click(screen.getByTestId('row-p3'))
    const drawer = await screen.findByRole('dialog')
    expect(within(drawer).getByText('+380501234567')).toBeInTheDocument()
    // The conditional page was not shown to this flat.
    expect(within(drawer).queryByText('Covered them yourself?')).not.toBeInTheDocument()
  })
  it('keeps the summary short: phones go to the table, long text lists fold', async () => {
    const row = { unit: 'p3', premiseId: 3, houseName: '1', number: '3', type: 'apartment', entranceNumber: 2, entranceName: '', floor: 1,
      personName: '', state: 'submitted', answers: { q1: { choices: ['no'] }, q2: { text: '+380501234567' } }, byName: 'Olena K', via: 'cabinet',
      updatedAt: '2026-12-07T10:00:00Z', submittedAt: '2026-12-07T10:00:00Z', files: [], inAudience: true }
    const base = { options: [], otherTexts: [], avg: null, min: null, max: null, files: 0, checked: 0, shown: 7, answered: 7 }
    const texts = ['one', 'two', 'three', 'four', 'five', 'six', 'seven']
    const results = { audience: 1, submitted: 1, drafts: 0, rows: [row], summary: [
      { ...base, id: 'q2', title: 'Contact phone', type: 'phone', texts: ['+380501234567'] },
      { ...base, id: 'q9', title: 'Comment', type: 'short_text', texts },
    ] }
    mockApi({ ...routes, 'GET /admin/questionnaires/7': { body: questionnaire({ state: 'open' }) }, 'GET /admin/questionnaires/7/results': { body: results } })
    const { user } = renderApp('/admin/modules/questionnaires/7')
    const comments = await screen.findByTestId('summary-q9')
    expect(within(comments).getByText('• five')).toBeInTheDocument()
    expect(within(comments).queryByText('• six')).not.toBeInTheDocument()
    await user.click(within(comments).getByRole('button', { name: 'Показати всі (7)' }))
    expect(within(comments).getByText('• seven')).toBeInTheDocument()
    const phones = screen.getByTestId('summary-q2')
    expect(within(phones).queryByText(/\+380501234567/)).not.toBeInTheDocument()
    await user.click(within(phones).getByRole('button', { name: uk.questionnaire.results.contactsInTable }))
    expect(within(screen.getByTestId('row-p3')).getByRole('link', { name: '+380501234567' })).toHaveAttribute('href', 'tel:+380501234567')
  })
  it('pages through a long table of responses', async () => {
    const row = (n: number) => ({ unit: `p${n}`, premiseId: n, houseName: '1', number: String(n), type: 'apartment', entranceNumber: 1, entranceName: '', floor: 1,
      personName: '', state: 'none', answers: {}, byName: '', via: '', updatedAt: null, submittedAt: null, files: [], inAudience: true })
    const results = { audience: 120, submitted: 0, drafts: 0, rows: Array.from({ length: 120 }, (_, i) => row(i + 1)), summary: [] }
    mockApi({ ...routes, 'GET /admin/questionnaires/7': { body: questionnaire({ state: 'open' }) }, 'GET /admin/questionnaires/7/results': { body: results } })
    const { user } = renderApp('/admin/modules/questionnaires/7')
    await user.click(await screen.findByText(/Відповіді \(120\)/))
    expect(screen.getByTestId('row-p50')).toBeInTheDocument()
    expect(screen.queryByTestId('row-p51')).not.toBeInTheDocument()
    await user.click(within(screen.getByTestId('responses-pages')).getByRole('button', { name: '3' }))
    expect(screen.getByTestId('row-p120')).toBeInTheDocument()
    expect(screen.queryByTestId('row-p1')).not.toBeInTheDocument()
  })
  it('finds a flat by number or a phone, and filters the responses by an answer', async () => {
    const row = (n: number, damaged: boolean, phone: string) => ({ unit: `p${n}`, premiseId: n, houseName: '1', number: String(n), type: 'apartment',
      entranceNumber: 1, entranceName: '', floor: 1, personName: '', state: 'submitted', answers: { q1: { choices: [damaged ? 'yes' : 'no'] }, q2: { text: phone } },
      byName: `Resident ${n}`, via: 'cabinet', updatedAt: '2026-12-07T10:00:00Z', submittedAt: '2026-12-07T10:00:00Z', files: [], inAudience: true })
    const none = { ...row(30, false, ''), answers: {}, state: 'none', byName: '', submittedAt: null, updatedAt: null }
    const results = { audience: 4, submitted: 3, drafts: 0, rows: [row(3, true, '+380501112233'), row(13, false, '+380503334455'), row(130, true, '+38 050 765-43-21'), none],
      summary: [{ id: 'q1', title: 'Are the windows damaged?', type: 'yes_no', shown: 3, answered: 3, options: [{ id: 'yes', text: '', count: 2 }, { id: 'no', text: '', count: 1 }],
        otherTexts: [], avg: null, min: null, max: null, texts: [], files: 0, checked: 0 }] }
    mockApi({ ...routes, 'GET /admin/questionnaires/7': { body: questionnaire({ state: 'open' }) }, 'GET /admin/questionnaires/7/results': { body: results } })
    const { user } = renderApp('/admin/modules/questionnaires/7')
    // A choice in the summary opens the responses with that answer.
    const card = await screen.findByTestId('summary-q1')
    await user.click(within(card).getByRole('button', { name: uk.questionnaire.fill.yes }))
    expect(screen.getByTestId('row-p3')).toBeInTheDocument()
    expect(screen.getByTestId('row-p130')).toBeInTheDocument()
    expect(screen.queryByTestId('row-p13')).not.toBeInTheDocument()
    expect(screen.getByTestId('responses-found')).toHaveTextContent('2')
    // Clearing the answer leaves "any answer to this question": the flat that did not answer stays hidden.
    await user.click(within(screen.getByTestId('answer-option').parentElement!).getByRole('button', { hidden: true }))
    expect(screen.getByTestId('row-p13')).toBeInTheDocument()
    expect(screen.queryByTestId('row-p30')).not.toBeInTheDocument()
    await user.click(within(screen.getByTestId('answer-question').parentElement!).getByRole('button', { hidden: true }))
    expect(screen.getByTestId('row-p30')).toBeInTheDocument()
    // A short number finds that flat only, not 130 or 13.
    const search = screen.getByRole('textbox', { name: uk.questionnaire.results.search })
    await user.type(search, '3')
    expect(screen.getByTestId('row-p3')).toBeInTheDocument()
    expect(screen.queryByTestId('row-p13')).not.toBeInTheDocument()
    expect(screen.queryByTestId('row-p130')).not.toBeInTheDocument()
    // A longer number is looked for in phones; a name works too.
    await user.clear(search)
    await user.type(search, '0507654')
    expect(screen.getByTestId('row-p130')).toBeInTheDocument()
    expect(screen.queryByTestId('row-p3')).not.toBeInTheDocument()
    await user.clear(search)
    await user.type(search, 'resident 13')
    expect(screen.queryByTestId('row-p3')).not.toBeInTheDocument()
  })
  it('reminds those who have not answered', async () => {
    const empty = { audience: 0, submitted: 0, drafts: 0, rows: [], summary: [] }
    const { calls } = mockApi({ ...routes, 'GET /admin/questionnaires/7': { body: questionnaire({ state: 'open' }) },
      'GET /admin/questionnaires/7/results': { body: empty }, 'GET /admin/questionnaires/7/remind': { body: { people: 1234 } },
      'POST /admin/questionnaires/7/remind': { body: { people: 3 } } })
    const { user } = renderApp('/admin/modules/questionnaires/7')
    await user.click(await screen.findByRole('button', { name: uk.admin.questionnaires.form.remind }))
    const dialog = await screen.findByRole('dialog')
    // The admin sees how many people the reminder goes to before sending it.
    expect(await within(dialog).findByText(uk.admin.questionnaires.form.remindPeople.replace('{{count}}', '1234'))).toBeInTheDocument()
    await user.click(within(dialog).getByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/questionnaires/7/remind')).toHaveLength(1))
  })
})
