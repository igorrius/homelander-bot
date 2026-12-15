import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { Process, RequestCatalog, RequestItem, RequestView } from '../../api/requests'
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
  categories: [plumbing], urgencies: [urgent, normal], process, staff: true, fileFor: true,
  places: [{ scope: 'house', houseId: 3, houseName: 'Будинок 1' }, { scope: 'community' }],
}
const leak: RequestItem = {
  id: 7, number: 12, title: 'Тече зі стелі', categoryId: 1, urgencyId: 2, state: 'new', process: 'basic',
  place: { scope: 'premise', houseId: 3, houseName: 'Будинок 1', premiseId: 9, premiseNumber: '17' }, source: 'cabinet',
  authorUserId: 5, onBehalfUserId: null, assignees: [], team: true, own: false,
  createdAt: '2026-12-15T08:00:00Z', updatedAt: '2026-12-15T08:00:00Z', closedAt: null,
}
const view = (over: Partial<RequestView> = {}): RequestView => ({
  ...leak, category: plumbing, urgency: normal, names: { 5: 'Олена Коваленко', 8: 'Андрій Мельник' }, following: false, followers: 0,
  entries: [
    { id: 1, kind: 'comment', public: true, authorUserId: 5, text: 'Капає у ванній', data: null, files: [], createdAt: '2026-12-15T08:00:00Z', erased: false },
    { id: 2, kind: 'comment', public: false, authorUserId: 8, text: 'Муфта на 6 поверсі', data: null, files: [], createdAt: '2026-12-15T08:10:00Z', erased: false },
  ],
  edges: [{ id: 'accept', to: 'accepted', label: names('Прийняти', 'Accept'), require: [{ key: 'assignee', type: 'assignee', required: true, label: names('Виконавець', 'Assignee') }] },
    { id: 'reject', to: 'rejected', label: names('Відхилити', 'Reject'), require: [{ key: 'reason', type: 'textarea', required: true, public: true, label: names('Причина', 'Reason') }] }],
  canMove: true, canAssign: true, canComment: true, canFollow: false, canTake: false, processGraph: process, ...over,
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
})
