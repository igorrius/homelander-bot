import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { Process, RequestCatalog, RequestItem, RequestRule, RequestSetup, RequestView } from '../../api/requests'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminPremiseSearch, adminRoutes, feedModule, residentRoutes } from '../../test/fixtures'
import { renderApp } from '../../test/render'

const names = (u: string, e: string) => ({ uk: u, en: e })
const process: Process = {
  id: 'basic', version: 1,
  nodes: [
    { id: 'new', kind: 'start', name: names('Нова', 'New'), public_name: names('Отримано', 'Received'), x: 0, y: 0 },
    { id: 'accepted', name: names('Прийнята', 'Accepted'), x: 1, y: 0 },
    { id: 'in_work', name: names('В роботі', 'In progress'), x: 2, y: 0 },
    { id: 'done', name: names('Виконана', 'Done'), x: 3, y: 0 },
    { id: 'closed', kind: 'final', name: names('Закрита', 'Closed'), x: 4, y: 0 },
    { id: 'rejected', kind: 'final', name: names('Відхилена', 'Rejected'), x: 2, y: 1 },
  ],
  edges: [],
}
const plumbing = { id: 1, name: 'Сантехніка', icon: 'droplet', defaultUrgencyId: 2, residentsMayFile: true, process: 'basic', teamRoleIds: [], distribution: 'team' as const, notifyLabelId: null, archived: false }
const urgent = { id: 1, name: 'Аварійна', color: 'red', archived: false }
const normal = { id: 2, name: 'Звичайна', color: 'blue', archived: false }
const catalog: RequestCatalog = {
  categories: [plumbing], urgencies: [urgent, normal], processes: [process], staff: true, fileFor: true,
  places: [{ scope: 'house', houseId: 3, houseName: 'Будинок 1' }, { scope: 'community' }],
}
const leak: RequestItem = {
  id: 7, number: 12, title: 'Тече зі стелі', categoryId: 1, urgencyId: 2, state: 'new', process: 'basic', processVersion: 1,
  place: { scope: 'premise', houseId: 3, houseName: 'Будинок 1', premiseId: 9, premiseNumber: '17' }, source: 'cabinet',
  authorUserId: 5, onBehalfUserId: null, assignees: [], team: true, own: false,
  createdAt: '2026-12-15T08:00:00Z', updatedAt: '2026-12-15T08:00:00Z', closedAt: null, duplicateOf: null, duplicates: 0, project: null, due: null,
}
const view = (over: Partial<RequestView> = {}): RequestView => ({
  ...leak, category: plumbing, urgency: normal, names: { 5: 'Олена Коваленко', 8: 'Андрій Мельник' }, following: false, followers: 0,
  entries: [
    { id: 1, kind: 'comment', public: true, authorUserId: 5, text: 'Капає у ванній', data: null, files: [], createdAt: '2026-12-15T08:00:00Z', erased: false },
    { id: 2, kind: 'comment', public: false, authorUserId: 8, text: 'Муфта на 6 поверсі', data: null, files: [], createdAt: '2026-12-15T08:10:00Z', erased: false },
  ],
  edges: [{ id: 'accept', to: 'accepted', label: names('Прийняти', 'Accept'), require: [{ key: 'assignee', type: 'assignee', required: true, label: names('Виконавець', 'Assignee') }] },
    { id: 'reject', to: 'rejected', label: names('Відхилити', 'Reject'), require: [{ key: 'reason', type: 'textarea', required: true, public: true, label: names('Причина', 'Reason') }] }],
  canMove: true, canAssign: true, canComment: true, canFollow: false, canTake: false, canMerge: true, canUnmerge: false, canLinkProject: true, main: null, duplicateList: [], approvals: [], fields: {}, dues: [],
  processGraph: process, ...over,
})
const requestsOn = feedModule({ code: 'requests', nameKey: 'modules.requests.name', descriptionKey: 'modules.requests.description', defaultEnabled: false })

describe('Requests in the panel', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('lists open requests and files a phone call from the intake', async () => {
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/modules': { body: [feedModule(), requestsOn] },
      'GET /me/requests/catalog': { body: catalog },
      'GET /admin/requests': { body: { items: [leak], total: 1 } },
      'POST /admin/requests': { status: 201, body: { id: 8, number: 13 } },
      'GET /me/requests/8': { body: view({ id: 8, number: 13 }) },
    })
    const { user } = renderApp('/admin/requests')
    const row = await screen.findByTestId('request-7')
    expect(within(row).getByText('Тече зі стелі')).toBeInTheDocument()
    expect(within(row).getByText('Будинок 1 · № 17')).toBeInTheDocument()
    expect(callsTo(calls, 'GET /admin/requests')[0].query.get('open')).toBe('true')

    await user.click(screen.getByTestId('intake'))
    await user.click(await screen.findByTestId('category-1'))
    await user.click(screen.getByRole('radio', { name: uk.requests.scope.community }))
    await user.click(screen.getByRole('combobox', { name: uk.requests.form.place }))
    await user.click(await screen.findByRole('option', { name: uk.requests.place.community }))
    await user.type(screen.getByLabelText(uk.requests.form.callerName), 'Ольга')
    await user.type(screen.getByLabelText(uk.requests.form.callerPhone), '0671234567')
    await user.type(screen.getByLabelText(new RegExp(uk.requests.form.title)), 'Ліфт стоїть')
    await user.click(screen.getByTestId('file-request'))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/requests')[0]?.body).toMatchObject({
      categoryId: 1, scope: 'community', title: 'Ліфт стоїть', callerName: 'Ольга', callerPhone: '0671234567',
    }))
  }, 20000)

  it('fills the caller from the flat\'s residents and files for them', async () => {
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/modules': { body: [feedModule(), requestsOn] },
      'GET /me/requests/catalog': { body: catalog },
      'GET /admin/requests': { body: { items: [], total: 0 } },
      'GET /admin/premises': adminPremiseSearch,
      'GET /admin/requests/premise-people': { body: [
        { id: 21, name: 'Олена Коваленко', phone: '+380671234567', status: 'Власник' },
        { id: 22, name: 'Петро Коваленко', phone: '+38 067 ••• •• 99', status: 'Орендар' },
      ] },
      'POST /admin/requests': { status: 201, body: { id: 8, number: 13 } },
      'GET /me/requests/8': { body: view({ id: 8, number: 13 }) },
    })
    const { user } = renderApp('/admin/requests')
    await user.click(await screen.findByTestId('intake'))
    await user.click(await screen.findByTestId('category-1'))
    await user.type(screen.getByRole('combobox', { name: uk.requests.form.premise }), '120')
    await user.click((await screen.findAllByRole('option'))[0])
    await waitFor(() => expect(callsTo(calls, 'GET /admin/requests/premise-people')[0]?.query.get('premiseId')).toBe('120'))
    await user.click(screen.getByRole('combobox', { name: uk.requests.form.who }))
    await user.click(await screen.findByRole('option', { name: /Олена Коваленко/ }))
    expect(screen.getByLabelText(uk.requests.form.callerName)).toHaveValue('Олена Коваленко')
    expect(screen.getByLabelText(uk.requests.form.callerPhone)).toHaveValue('+380671234567')
    // A masked phone is not copied into the field.
    await user.click(screen.getByRole('combobox', { name: uk.requests.form.who }))
    await user.click(await screen.findByRole('option', { name: /Петро Коваленко/ }))
    expect(screen.getByLabelText(uk.requests.form.callerPhone)).toHaveValue('')
    await user.type(screen.getByLabelText(new RegExp(uk.requests.form.title)), 'Тече кран')
    await user.click(screen.getByTestId('file-request'))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/requests')[0]?.body).toMatchObject({
      scope: 'premise', premiseId: 120, onBehalfUserId: 22, callerName: 'Петро Коваленко',
    }))
  }, 20000)

  it('lets a team member take a new request', async () => {
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/modules': { body: [feedModule(), requestsOn] },
      'GET /me/requests/7': { body: view({ canTake: true, canMove: false, canAssign: false, edges: [] }) },
      'POST /me/requests/7/take': { status: 409, body: { error: { code: 'conflict' } } },
    })
    const { user } = renderApp('/admin/requests/7')
    await user.click(await screen.findByTestId('take'))
    await waitFor(() => expect(callsTo(calls, 'POST /me/requests/7/take')).toHaveLength(1))
    expect(await screen.findByText(uk.requests.takenAlready)).toBeInTheDocument()
  }, 20000)

  it('shows the public and closed parts apart and asks for an assignee to accept', async () => {
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/modules': { body: [feedModule(), requestsOn] },
      'GET /me/requests/7': { body: view() },
      'GET /admin/requests/assignable': { body: [{ id: 8, name: 'Андрій Мельник' }] },
      'POST /me/requests/7/transitions': { body: view({ state: 'accepted', assignees: [8], edges: [] }) },
    })
    const { user } = renderApp('/admin/requests/7')
    expect(await screen.findByText('Капає у ванній')).toBeInTheDocument()
    expect(screen.getByTestId('entry-2')).toHaveTextContent('Муфта на 6 поверсі')
    expect(screen.getByText(uk.requests.teamPart)).toBeInTheDocument()

    await user.click(screen.getByTestId('edge-accept'))
    await user.click(await screen.findByRole('combobox', { name: /Виконавець/ }))
    await user.click(await screen.findByRole('option', { name: 'Андрій Мельник' }))
    await user.click(screen.getAllByRole('button', { name: 'Прийняти' }).at(-1)!)
    await waitFor(() => expect(callsTo(calls, 'POST /me/requests/7/transitions')[0]?.body).toMatchObject({ edge: 'accept', assignees: [8] }))
  }, 20000)

  it('counts overdue requests and keeps only them', async () => {
    const late = { at: '2026-12-15T10:00:00Z', paused: false, overdue: true, whole: false }
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/modules': { body: [feedModule(), requestsOn] },
      'GET /me/requests/catalog': { body: catalog },
      'GET /admin/requests': { body: { items: [{ ...leak, due: late }], total: 3 } },
      'GET /me/requests/7': { body: view({
        dues: [{ ...late, autoEdge: 'reject' }, { at: null, paused: true, overdue: false, whole: true }],
        processGraph: { ...process, edges: [{ id: 'reject', from: '*', to: 'rejected', label: names('Відхилити', 'Reject') }] },
        entries: [
          { id: 4, kind: 'system', public: false, authorUserId: null, text: '', data: { deadline_passed: true, whole: false, due: '2026-12-15T10:00:00Z' }, files: [], createdAt: '2026-12-15T10:00:10Z', erased: false },
          { id: 5, kind: 'transition', public: true, authorUserId: null, text: '', data: { deadline: true, to: 'rejected' }, files: [], createdAt: '2026-12-15T10:00:10Z', erased: false },
        ],
      }) },
    })
    const { user } = renderApp('/admin/requests')
    const row = await screen.findByTestId('request-7')
    expect(within(row).getByTestId('due-badge')).toHaveTextContent(/Прострочено/)
    const filter = await screen.findByRole('checkbox', { name: /Прострочені\s*3/ })
    await user.click(filter)
    await waitFor(() => expect(callsTo(calls, 'GET /admin/requests').some((c) => c.query.get('overdue') === 'true' && c.query.get('limit') === '50')).toBe(true))
    await user.click(within(await screen.findByTestId('request-7')).getByText('Тече зі стелі'))
    const dues = await screen.findAllByTestId('request-due')
    expect(dues[0]).toHaveTextContent('далі автоматично: Відхилити')
    expect(dues[1]).toHaveTextContent(uk.requests.due.pausedHint)
    expect(screen.getByText(uk.requests.due.paused)).toBeInTheDocument()
    expect(screen.getByTestId('entry-4')).toHaveTextContent(uk.requests.automatic)
    expect(screen.getByTestId('entry-5')).toHaveTextContent('Автоматично за строком: Відхилена')
  }, 20000)

  it('sets a deadline that closes a step by itself', async () => {
    const closing: Process = { ...process, edges: [
      { id: 'close', from: 'done', to: 'closed', label: names('Закрити', 'Close'), require: [{ key: 'outcome', type: 'textarea', required: true, public: true, label: names('Підсумок', 'Outcome') }] },
      { id: 'again', from: 'done', to: 'in_work', label: names('Знову в роботу', 'Again'), require: [{ key: 'assignee', type: 'assignee', required: true }] },
    ] }
    const setup: RequestSetup = {
      categories: [plumbing], urgencies: [urgent, normal], fieldTypes: [], conditionOps: [], icons: ['droplet'], colors: ['red'],
      processes: [{ key: 'basic', name: names('Базовий', 'Basic'), published: closing, draft: null, versions: [], categories: [1], open: [], builtIn: true, updatedAt: null }],
      deadlines: [{ id: 5, categoryId: 1, urgencyId: null, process: '', state: '', limit: 4320, workHours: false, enabled: true, steps: [{ after: -120, do: 'remind' }] }],
      workHours: { days: [{ from: '09:00', to: '18:00' }, null, null, null, null, null, null], daysOff: [] },
      rules: [], topics: [],
    }
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/modules': { body: [feedModule(), requestsOn] },
      'GET /admin/roles': { body: [] },
      'GET /admin/request-setup': { body: setup },
      'POST /admin/request-setup/deadlines': { body: { ...setup.deadlines[0], id: 6 } },
      'PUT /admin/request-setup/work-hours': { body: setup.workHours },
    })
    const { user } = renderApp('/admin/requests?tab=setup')
    const row = await screen.findByTestId('setup-deadline-5')
    expect(row).toHaveTextContent('3 дн')
    expect(row).toHaveTextContent('За 2 год до строку: Нагадати тим, на кого чекає')

    await user.click(screen.getByTestId('new-deadline'))
    await user.click(await screen.findByRole('combobox', { name: uk.requests.deadlines.target }))
    await user.click(await screen.findByRole('option', { name: 'Виконана' }))
    await user.click(screen.getByRole('combobox', { name: uk.requests.deadlines.do }))
    await user.click(await screen.findByRole('option', { name: uk.requests.deadlines.actions.edge }))
    await user.click(screen.getByRole('combobox', { name: uk.requests.deadlines.edge }))
    expect(await screen.findByRole('option', { name: 'Знову в роботу' })).toHaveAttribute('data-combobox-disabled')
    await user.click(screen.getByRole('option', { name: 'Закрити' }))
    await user.type(screen.getByLabelText(/Підсумок/), 'Немає відповіді')
    await user.click(screen.getByTestId('deadline-save'))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/request-setup/deadlines')[0]?.body).toEqual({
      categoryId: null, urgencyId: null, process: 'basic', state: 'done', limit: 1440, workHours: false, enabled: true,
      steps: [{ after: 0, do: 'edge', edge: 'close', text: 'Немає відповіді' }],
    }))

    await user.click(await screen.findByTestId('work-hours'))
    await user.click(await screen.findByRole('switch', { name: 'Вівторок' }))
    await user.click(screen.getByTestId('hours-save'))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/request-setup/work-hours')[0]?.body).toMatchObject({
      days: [{ from: '09:00', to: '18:00' }, { from: '09:00', to: '18:00' }, null, null, null, null, null],
    }))
  }, 30000)

  it('writes a rule that opens a request from an event, and tries it', async () => {
    const rule: RequestRule = {
      id: 4, name: 'Ліфти', enabled: true, topic: 'telemetry.state_changed', only: [{ field: 'kind', op: 'eq', value: 'lift' }],
      when: [{ field: 'state', op: 'eq', value: 'off' }], hold: 10, key: 'lift:{{id}}', categoryId: 1, title: 'Ліфт {{id}} зупинився',
      place: { scope: 'community' }, until: [{ field: 'state', op: 'eq', value: 'on' }], untilText: 'Ліфт {{id}} працює', lastError: 'rate_limited', firedAt: null,
    }
    const setup = {
      categories: catalog.categories, urgencies: catalog.urgencies, processes: [], fieldTypes: [], conditionOps: [], deadlines: [], icons: [], colors: [],
      workHours: { days: [null, null, null, null, null, null, null], daysOff: [] }, rules: [rule],
      topics: [{ topic: 'telemetry.state_changed', module: 'telemetry', name: { uk: 'Телеметрія' }, fields: { kind: 'string', id: 'string', state: 'string' } }],
    }
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/modules': { body: [feedModule(), requestsOn] },
      'GET /admin/roles': { body: [] },
      'GET /me/requests/catalog': { body: catalog },
      'GET /admin/request-setup': { body: setup },
      'POST /admin/request-setup/rules': { body: { ...rule, id: 5 } },
      'POST /admin/request-setup/rules/try': { body: { only: true, when: true, until: false, key: 'event', title: 'Насос став', text: '', place: {}, placeFound: true, untilText: '' } },
    })
    const { user } = renderApp('/admin/requests?tab=setup')
    const card = await screen.findByTestId('setup-rule-4')
    expect(card).toHaveTextContent('Якщо state дорівнює off уже 10 хв')
    expect(card).toHaveTextContent('Відкрити «Ліфт {{id}} зупинився»')
    expect(card).toHaveTextContent(uk.requests.rules.errors.rate_limited)

    await user.click(screen.getByTestId('new-rule'))
    await user.type(await screen.findByTestId('rule-name'), 'Насоси')
    await user.click(screen.getByTestId('rule-topic'))
    await user.click(await screen.findByRole('option', { name: 'telemetry.state_changed' }))
    const when = within(screen.getByTestId('rule-when-0'))
    await user.type(when.getByRole('combobox', { name: uk.requests.rules.field }), 'state')
    await user.type(when.getByRole('textbox', { name: uk.requests.process.condValue }), 'off')
    await user.click(screen.getByTestId('rule-category'))
    await user.click(await screen.findByRole('option', { name: catalog.categories[0].name }))
    await user.type(screen.getByTestId('rule-title'), 'Насос став')
    await user.click(screen.getByTestId('rule-try-open'))
    await user.click(screen.getByTestId('rule-try'))
    expect(await screen.findByTestId('rule-trial')).toHaveTextContent('Відкриється звернення «Насос став»')
    await user.click(screen.getByTestId('rule-save'))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/request-setup/rules')[0]?.body).toMatchObject({
      name: 'Насоси', topic: 'telemetry.state_changed', when: [{ field: 'state', op: 'eq', value: 'off' }], categoryId: catalog.categories[0].id, title: 'Насос став', enabled: true,
    }))
  }, 30000)
})

describe('Requests in the cabinet', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('shows a resident only the public part, with the team unnamed', async () => {
    mockApi({
      ...residentRoutes,
      'GET /me/requests/7': {
        body: view({
          team: false, own: true, names: { 5: 'Олена Коваленко' }, canMove: false, canAssign: false, edges: [],
          entries: [
            { id: 1, kind: 'comment', public: true, authorUserId: 5, text: 'Капає у ванній', data: null, files: [], createdAt: '2026-12-15T08:00:00Z', erased: false },
            { id: 3, kind: 'comment', public: true, authorUserId: 8, text: 'Майстер прийде о 18:00', data: null, files: [], createdAt: '2026-12-15T08:20:00Z', erased: false },
          ],
        }),
      },
    })
    renderApp('/my/requests/7')
    expect(await screen.findByText('Майстер прийде о 18:00')).toBeInTheDocument()
    expect(screen.getByTestId('entry-3')).toHaveTextContent(uk.requests.team)
    expect(screen.queryByText(uk.requests.teamPart)).not.toBeInTheDocument()
    expect(screen.getByText('Отримано')).toBeInTheDocument()
  })

  it("files a request about the resident's own premise", async () => {
    const { calls } = mockApi({
      ...residentRoutes,
      'GET /me/requests/catalog': { body: { ...catalog, staff: false, fileFor: false, places: [{ scope: 'premise', premiseId: 9, houseName: 'Будинок 1', premiseNumber: '17' }] } },
      'POST /me/requests': { status: 201, body: { id: 7, number: 12 } },
      'GET /me/requests/7': { body: view({ team: false, own: true, edges: [] }) },
    })
    const { user } = renderApp('/my/requests/new')
    await user.click(await screen.findByTestId('category-1'))
    await user.type(screen.getByLabelText(new RegExp(uk.requests.form.title)), 'Тече зі стелі')
    await user.click(screen.getByTestId('file-request'))
    await waitFor(() => expect(callsTo(calls, 'POST /me/requests')[0]?.body).toEqual({
      categoryId: 1, title: 'Тече зі стелі', text: '', fileIds: [], scope: 'premise', premiseId: 9,
    }))
  }, 15000)

  const dupRoutes = () => ({
    ...adminRoutes,
    'GET /admin/modules': { body: [feedModule(), requestsOn] },
    'GET /me/requests/catalog': { body: catalog },
    'GET /admin/requests': { body: { items: [{ ...leak, duplicates: 2 }], total: 1 } },
    'GET /me/requests/7': { body: view({ duplicates: 2, duplicateList: [{ id: 30, number: 31, title: 'Ліфт не їде' }, { id: 32, number: 33, title: 'Ліфт' }] }) },
    'GET /me/requests/30': { body: view({ id: 30, number: 31 }) },
    'PUT /admin/requests/30/merge': { status: 422, body: { error: { code: 'validation', fields: { main: 'not_found' } } } },
  })

  it('shows a main request with its duplicates folded and counted', async () => {
    mockApi(dupRoutes())
    const { user } = renderApp('/admin/requests')
    const row = await screen.findByTestId('request-7')
    expect(within(row).getByTestId('duplicates-badge')).toHaveTextContent('+2')
    await user.click(within(row).getByText('Тече зі стелі'))
    await user.click(await screen.findByText(uk.requests.duplicates.replace('{{count}}', '2')))
    expect(await screen.findByText('Ліфт не їде')).toBeInTheDocument()
  }, 20000)

  it('marks a request a duplicate of one picked by its title', async () => {
    const { calls } = mockApi(dupRoutes())
    const { user } = renderApp('/admin/requests/30')
    await user.click(await screen.findByTestId('merge'))
    await user.click(await screen.findByRole('combobox', { name: new RegExp(uk.requests.merge.main) }))
    await user.click(await screen.findByRole('option', { name: /Тече зі стелі/ }))
    await user.click(screen.getByTestId('merge-submit'))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/requests/30/merge')[0]?.body).toEqual({ main: 12 }))
    expect(callsTo(calls, 'GET /admin/requests')[0].query.get('categoryId')).toBe('1')
    expect(await screen.findByText(uk.requests.merge.errors.not_found)).toBeInTheDocument()
  }, 20000)

  it('offers "me too" on a neighbour\'s open request about the same place', async () => {
    const { calls } = mockApi({
      ...residentRoutes,
      'GET /me/requests/catalog': { body: { ...catalog, staff: false, fileFor: false, places: [{ scope: 'house', houseId: 3, houseName: 'Будинок 1' }] } },
      'GET /me/requests': { body: { items: [{ ...leak, id: 40, number: 41, title: 'Ліфт стоїть', team: false, own: false, place: { scope: 'house', houseId: 3, houseName: 'Будинок 1' } }], total: 1 } },
      'PUT /me/requests/40/follow': { status: 204 },
    })
    const { user } = renderApp('/my/requests/new')
    const box = await screen.findByTestId('same-problem')
    expect(within(box).getByText('Ліфт стоїть')).toBeInTheDocument()
    await user.click(within(box).getByTestId('same-40'))
    await waitFor(() => expect(callsTo(calls, 'PUT /me/requests/40/follow')).toHaveLength(1))
    expect(await within(box).findByText(uk.requests.same.following)).toBeInTheDocument()
  }, 15000)
})
