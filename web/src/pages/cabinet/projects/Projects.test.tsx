import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { Project } from '../../../api/projects'
import { i18n } from '../../../i18n'
import uk from '../../../locales/uk.json'
import { callsTo, mockApi, type MockRequest } from '../../../test/api'
import { adminRoutes, publicRoutes, residentRoutes, site } from '../../../test/fixtures'
import { framedPage } from '../../../test/frame'
import { currentLocation, renderApp } from '../../../test/render'
import { choose } from '../../../test/select'
import { none, project } from '../../../test/projects'

const projectsModule = { code: 'projects', nav: [{ key: 'projects', path: '/my/projects', labelKey: 'cabinet.nav.projects', icon: 'project' }] }
const adminModule = { code: 'projects', nameKey: 'modules.projects.name', descriptionKey: 'modules.projects.description', enabled: true, defaultEnabled: true, updatedAt: null, updatedBy: null }

const options = { houses: [{ id: 1, name: 'House A' }], entrances: [], polls: [{ id: 7, question: 'Do we do it?', state: 'open' }] }

const cabinet = (extra: Record<string, unknown> = {}) => ({
  ...residentRoutes,
  'GET /modules': { body: [projectsModule] },
  'GET /projects': (req: { query: URLSearchParams }) => ({ body: req.query.get('tab') === 'mine'
    ? { items: [], total: 0, managesAny: false } : { items: [project()], total: 1, managesAny: false } }),
  'GET /projects/5': { body: project() },
  'GET /projects/options': { body: options },
  ...extra,
})

describe('Cabinet projects', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('lists projects and shows one read-only to a resident', async () => {
    mockApi(cabinet())
    const { user } = renderApp('/my/projects')
    expect(await screen.findByText('Battery for the lights')).toBeInTheDocument()
    expect(screen.queryByTestId('tab-mine')).not.toBeInTheDocument()
    await user.click(screen.getByTestId('project-5'))
    expect(await screen.findByRole('heading', { name: 'Battery for the lights' })).toBeInTheDocument()
    expect(screen.queryByTestId('manage')).not.toBeInTheDocument()
    expect(screen.getByTestId('project-progress')).toHaveTextContent('Wiring')
    expect(screen.getByTestId('project-pay')).toHaveTextContent('UA213223130000026007233566001')
    expect(screen.getByTestId('project-team')).toHaveTextContent(`Iryna Lead · ${uk.projects.perm.money}, ${uk.projects.perm.work}, ${uk.projects.perm.manage}`)
    expect(screen.getByRole('link', { name: 'Do we do it?' })).toHaveAttribute('href', '/my/polls/7')
  })

  it('offers My projects and Manage to the team', async () => {
    const lead = project({ can: { money: false, seeMoney: false, contribute: false, manage: true, edit: true, stageStatus: true, admin: false, expenses: false, seeExpenses: false, estimate: false, seeEstimate: false, export: false, postStatus: false, postUpdate: false }, myPerms: { money: true, work: true, manage: true } })
    mockApi(cabinet({
      'GET /projects': { body: { items: [lead], total: 1, managesAny: true } },
      'GET /projects/5': { body: lead },
    }))
    const { user } = renderApp('/my/projects?tab=mine')
    await user.click(await screen.findByTestId('project-5'))
    await waitFor(() => expect(currentLocation()).toBe('/my/projects/5/manage'))
    expect(await screen.findByTestId('manage-about')).toBeInTheDocument()
    expect(screen.getByTestId('manage-money')).toBeInTheDocument()
  })

  it('saves the details, a new way to pay and a stage status', async () => {
    const lead = project({ can: { money: false, seeMoney: false, contribute: false, manage: true, edit: true, stageStatus: true, admin: false, expenses: false, seeExpenses: false, estimate: false, seeEstimate: false, export: false, postStatus: false, postUpdate: false } })
    const { calls } = mockApi(cabinet({
      'GET /projects/5': { body: lead },
      'PATCH /projects/5': { body: lead },
      'PATCH /projects/5/stages/22': { body: lead },
    }))
    const { user } = renderApp('/my/projects/5/manage')
    const about = await screen.findByTestId('manage-about')
    const title = within(about).getByRole('textbox', { name: uk.manage.about.name })
    await user.clear(title)
    await user.type(title, 'Battery and inverter')
    await user.click(within(about).getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'PATCH /projects/5')[0]?.body).toMatchObject({ title: 'Battery and inverter', plannedStart: '2026-11-01' }))

    const money = screen.getByTestId('manage-money')
    await user.click(within(money).getByRole('button', { name: uk.manage.pay.add }))
    await user.type(within(money).getAllByRole('textbox', { name: uk.manage.pay.url })[0], 'https://send.monobank.ua/jar/x')
    await user.click(within(money).getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'PATCH /projects/5')[1]?.body).toEqual({ payWays: [...lead.payWays, { kind: 'jar', url: 'https://send.monobank.ua/jar/x' }], showContributors: false }))
  })

  it('shows a Work-only member just the stage statuses', async () => {
    const work = project({ can: { money: false, seeMoney: false, contribute: false, manage: true, edit: false, stageStatus: true, admin: false, expenses: false, seeExpenses: false, estimate: false, seeEstimate: false, export: false, postStatus: false, postUpdate: false }, myPerms: { ...none, work: true } })
    const { calls } = mockApi(cabinet({ 'GET /projects/5': { body: work }, 'PATCH /projects/5/stages/22': { body: work },
      'POST /projects/5/stages/22/close': { body: work } }))
    const { user } = renderApp('/my/projects/5/manage')
    const stages = await screen.findByTestId('manage-stages')
    expect(screen.queryByTestId('manage-about')).not.toBeInTheDocument()
    expect(screen.queryByTestId('manage-money')).not.toBeInTheDocument()
    expect(screen.queryByTestId('manage-expenses')).not.toBeInTheDocument()
    expect(within(stages).queryByTestId('add-stage')).not.toBeInTheDocument()
    await choose(user, uk.manage.stages.status.replace('{{name}}', 'Wiring'), uk.projects.status.preparation)
    await waitFor(() => expect(callsTo(calls, 'PATCH /projects/5/stages/22')[0]?.body).toEqual({ status: 'preparation' }))
    // Done opens the closing dialog: a note and photos, sent with the status.
    await choose(user, uk.manage.stages.status.replace('{{name}}', 'Wiring'), uk.projects.status.done)
    const dialog = await screen.findByTestId('close-stage-modal')
    await user.type(within(dialog).getByRole('textbox', { name: uk.manage.closing.note }), 'Wires are in')
    await user.click(within(dialog).getByTestId('close-stage-save'))
    await waitFor(() => expect(callsTo(calls, 'POST /projects/5/stages/22/close')).toHaveLength(1))
    expect(callsTo(calls, 'PATCH /projects/5/stages/22')).toHaveLength(1)
  }, 15000)

  it('sends a resident without rights from Manage back to the page', async () => {
    mockApi(cabinet())
    renderApp('/my/projects/5/manage')
    await waitFor(() => expect(currentLocation()).toBe('/my/projects/5'))
  })

  it('shows an admin outside the team a project as a resident: no My projects, To confirm or Manage', async () => {
    // The cabinet's answers treat an admin as a resident (owner, 2026-12-03); admins manage in the admin panel.
    mockApi({ ...cabinet(), 'GET /me': { body: { ...(adminRoutes['GET /me'].body), resident: false } },
      'GET /projects/queue': { body: { items: [], canConfirm: false } } })
    const { user } = renderApp('/my/projects')
    await user.click(await screen.findByTestId('project-5'))
    expect(await screen.findByRole('heading', { name: 'Battery for the lights' })).toBeInTheDocument()
    expect(screen.queryByTestId('manage')).not.toBeInTheDocument()
    await user.click(screen.getByRole('link', { name: new RegExp(uk.cabinet.projects.back) }))
    expect(await screen.findByTestId('project-5')).toBeInTheDocument()
    expect(screen.queryByTestId('tab-mine')).not.toBeInTheDocument()
    expect(screen.queryByTestId('tab-queue')).not.toBeInTheDocument()
    expect(screen.getByRole('tab', { name: uk.cabinet.projects.tabs.finished })).toBeInTheDocument()
  })
})

describe('Admin projects', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  const admin = (extra: Record<string, unknown> = {}) => ({
    ...adminRoutes,
    'GET /admin/modules': { body: [adminModule] },
    'GET /admin/projects': { body: { items: [project({ published: false, team: [] })], total: 1 } },
    'GET /admin/projects/options': { body: options },
    'GET /admin/projects/queue': { body: { items: [], canConfirm: true } },
    ...extra,
  })
  const full = { money: true, seeMoney: true, contribute: false, manage: true, edit: true, stageStatus: true, admin: true, expenses: false, seeExpenses: false, estimate: false, seeEstimate: false, export: false, postStatus: false, postUpdate: false }

  it('creates a draft and opens it', async () => {
    const created = project({ id: 9, title: 'Barrier', published: false, team: [], can: { money: false, seeMoney: false, contribute: false, manage: true, edit: true, stageStatus: true, admin: true, expenses: false, seeExpenses: false, estimate: false, seeEstimate: false, export: false, postStatus: false, postUpdate: false } })
    const { calls } = mockApi(admin({ 'POST /admin/projects': { status: 201, body: created }, 'GET /admin/projects/9': { body: created } }))
    const { user } = renderApp('/admin/modules/projects')
    await user.click(await screen.findByRole('button', { name: uk.admin.projects.new }))
    const dialog = await screen.findByRole('dialog')
    await user.type(within(dialog).getByRole('textbox', { name: uk.manage.about.name }), 'Barrier')
    await user.click(within(dialog).getByRole('button', { name: uk.admin.projects.create }))
    await waitFor(() => expect(currentLocation()).toBe('/admin/modules/projects/9'))
    expect(callsTo(calls, 'POST /admin/projects')[0].body).toEqual({ title: 'Barrier', summary: '' })
  })

  it('lets an admin allow projects to show their balance', async () => {
    const settings = { currency: 'UAH', balanceAllowed: false }
    const { calls } = mockApi(admin({
      'GET /admin/projects/settings': { body: settings },
      'PUT /admin/projects/settings': { body: { ...settings, balanceAllowed: true } },
    }))
    const { user } = renderApp('/admin/modules/projects/settings')
    const sw = await screen.findByRole('switch', { name: new RegExp(uk.admin.projects.balanceAllowed) })
    expect(sw).not.toBeChecked()
    await user.click(sw)
    await user.click(screen.getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/projects/settings')[0]?.body).toEqual({ currency: 'UAH', balanceAllowed: true }))
  })

  it('sets the team and publishes', async () => {
    const draft = project({ published: false, can: { money: false, seeMoney: false, contribute: false, manage: true, edit: true, stageStatus: true, admin: true, expenses: false, seeExpenses: false, estimate: false, seeEstimate: false, export: false, postStatus: false, postUpdate: false },
      team: [{ userId: 3, name: 'Iryna Lead', money: false, work: false, manage: true }] })
    const { calls } = mockApi(admin({
      'GET /admin/projects/5': { body: draft },
      'PUT /admin/projects/5/team': { body: draft },
      'POST /admin/projects/5/publish': { body: { ...draft, published: true } },
    }))
    const { user } = renderApp('/admin/modules/projects/5')
    const member = await screen.findByTestId('member-3')
    await user.click(within(member).getByRole('checkbox', { name: `Iryna Lead: ${uk.projects.perm.work}` }))
    await user.click(screen.getByRole('button', { name: uk.admin.projects.team.save }))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/projects/5/team')[0]?.body).toEqual({ members: [{ userId: 3, money: false, work: true, manage: true }] }))
    await user.click(screen.getByRole('button', { name: uk.admin.projects.publish }))
    await user.click(within(await screen.findByRole('dialog')).getByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/projects/5/publish')).toHaveLength(1))
    expect(screen.queryByTestId('manage-in-cabinet')).not.toBeInTheDocument()
  })

  it('pages through a long list of contributions instead of cutting it off', async () => {
    const live = project({ can: full, totals: { target: 2500000, collected: 0, otherSources: 0, others: [], contributed: 0, pending: { amount: 0, count: 0 } } })
    const row = (id: number) => ({ id, stageId: 22, premise: null, otherName: `Donor ${id}`, amount: 100, day: '2026-12-02', way: 'other', note: '', state: 'confirmed',
      reason: '', origin: 'team', createdBy: 'Adam Admin', confirmedBy: '', updatedBy: '', createdAt: '2026-12-02T10:00:00Z', decidedAt: null, updatedAt: '2026-12-02T10:00:00Z' })
    const { calls } = mockApi(admin({
      'GET /admin/projects/5': { body: live },
      'GET /admin/projects/5/expenses': { body: { items: [], full: true } },
      'GET /admin/projects/5/contributions': (req: MockRequest) => {
        const page = Number(req.query.get('page') ?? '1')
        return { body: { items: [row(page * 1000)], total: 120 } }
      },
    }))
    const { user } = renderApp('/admin/modules/projects/5')
    const pages = await screen.findByTestId('contributions-pages')
    expect(await screen.findByText(/Donor 1000/)).toBeInTheDocument()
    await user.click(within(pages).getByRole('button', { name: '3' }))
    expect(await screen.findByText(/Donor 3000/)).toBeInTheDocument()
    expect(callsTo(calls, 'GET /admin/projects/5/contributions').at(-1)?.query.get('pageSize')).toBe('50')
  }, 20000)
  it('manages everything about the project in the admin panel, through the admin API', async () => {
    // The admin is not in the team (myPerms all false) and still runs the whole project (owner, 2026-12-03).
    const live = project({ can: full, team: [{ userId: 3, name: 'Iryna Lead', money: false, work: true, manage: false }],
      totals: { target: 2500000, collected: 0, otherSources: 0, others: [], contributed: 0, pending: { amount: 0, count: 0 } } })
    const confirmed = { id: 90, stageId: 22, premise: null, otherName: 'Sponsor', amount: 100000, day: '2026-12-02', way: 'other', note: '', state: 'confirmed',
      reason: '', origin: 'team', createdBy: 'Adam Admin', confirmedBy: '', updatedBy: '', createdAt: '2026-12-02T10:00:00Z', decidedAt: null, updatedAt: '2026-12-02T10:00:00Z' }
    const { calls } = mockApi(admin({
      'GET /admin/projects/5': { body: live },
      'PATCH /admin/projects/5': { body: live },
      'PATCH /admin/projects/5/stages/22': { body: live },
      'POST /admin/projects/5/stages/22/close': { body: live },
      'GET /admin/projects/5/expenses': { body: { items: [], full: true } },
      'GET /admin/projects/5/contributions': { body: { items: [], total: 0 } },
      'POST /admin/projects/5/contributions': { status: 201, body: confirmed },
    }))
    const { user } = renderApp('/admin/modules/projects/5')
    const about = await screen.findByTestId('manage-about')
    for (const id of ['project-admin-card', 'manage-status', 'manage-contributions', 'manage-expenses', 'manage-stages', 'manage-money', 'manage-scope', 'manage-residents', 'project-team-editor']) {
      expect(screen.getByTestId(id)).toBeInTheDocument()
    }
    expect(screen.queryByTestId('manage-in-cabinet')).not.toBeInTheDocument()
    expect(screen.getByRole('link', { name: uk.admin.projects.view })).toHaveAttribute('href', '/my/projects/5')

    const title = within(about).getByRole('textbox', { name: uk.manage.about.name })
    await user.clear(title)
    await user.type(title, 'Battery and inverter')
    await user.click(within(about).getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'PATCH /admin/projects/5')[0]?.body).toMatchObject({ title: 'Battery and inverter' }))

    await choose(user, uk.manage.stages.status.replace('{{name}}', 'Wiring'), uk.projects.status.done)
    await user.click(within(await screen.findByTestId('close-stage-modal')).getByTestId('close-stage-save'))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/projects/5/stages/22/close')).toHaveLength(1))

    await user.click(screen.getByTestId('record-contribution'))
    const dialog = await screen.findByTestId('record-modal')
    await user.click(within(dialog).getByText(uk.manage.contributions.fromOther))
    await user.type(within(dialog).getByRole('textbox', { name: uk.manage.contributions.otherName }), 'Sponsor')
    await user.type(within(dialog).getByRole('textbox', { name: new RegExp(uk.cabinet.contribute.amount.replace(', {{currency}}', '')) }), '1000')
    await user.click(within(dialog).getByTestId('record-save'))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/projects/5/contributions')[0]?.body).toMatchObject({ otherName: 'Sponsor', amount: 100000 }))
    // Nothing went through the cabinet's routes.
    expect(calls.some((c) => / \/projects\//.test(`${c.method} ${c.path}`))).toBe(false)
  }, 20000)

  it('confirms in the admins’ To confirm', async () => {
    const item = { id: 81, stageId: 22, premise: { id: 17, houseId: 1, houseName: 'House A', number: '17', type: 'apartment' }, otherName: '', amount: 62500,
      day: '2026-12-02', way: 'jar', note: '', state: 'pending', reason: '', origin: 'resident', createdBy: 'Emma Collins', confirmedBy: '', updatedBy: '',
      createdAt: '2026-12-02T10:00:00Z', decidedAt: null, updatedAt: '2026-12-02T10:00:00Z',
      project: { id: 5, title: 'Battery for the lights', currency: 'UAH' }, stageTitle: 'Wiring' }
    const { calls } = mockApi(admin({
      'GET /admin/projects/queue': { body: { items: [item], canConfirm: true } },
      'POST /admin/projects/5/contributions/81/confirm': { body: { ...item, state: 'confirmed' } },
    }))
    const { user } = renderApp('/admin/modules/projects?tab=queue')
    const card = await screen.findByTestId('queue-81')
    expect(screen.getByTestId('admin-tab-queue')).toHaveTextContent(`${uk.admin.projects.tabs.queue} · 1`)
    expect(screen.getByTestId('queue-hint')).toHaveTextContent(uk.admin.projects.queueHint)
    expect(within(card).getByRole('link', { name: 'Battery for the lights' })).toHaveAttribute('href', '/admin/modules/projects/5')
    await user.click(within(card).getByTestId('queue-confirm-81'))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/projects/5/contributions/81/confirm')).toHaveLength(1))
  })

  it('asks a reason to delete a published project', async () => {
    const live = project({ can: { money: false, seeMoney: false, contribute: false, manage: true, edit: true, stageStatus: true, admin: true, expenses: false, seeExpenses: false, estimate: false, seeEstimate: false, export: false, postStatus: false, postUpdate: false } })
    const { calls } = mockApi(admin({ 'GET /admin/projects/5': { body: live }, 'POST /admin/projects/5/delete': { status: 204 } }))
    const { user } = renderApp('/admin/modules/projects/5')
    await user.click(await screen.findByRole('button', { name: uk.admin.projects.delete }))
    const dialog = await screen.findByRole('dialog')
    const del = within(dialog).getByRole('button', { name: uk.admin.projects.delete })
    expect(del).toBeDisabled()
    await user.type(within(dialog).getByRole('textbox', { name: uk.admin.projects.deleteReason }), 'Duplicate')
    await user.click(del)
    await waitFor(() => expect(currentLocation()).toBe('/admin/modules/projects'))
    expect(callsTo(calls, 'POST /admin/projects/5/delete')[0].body).toEqual({ reason: 'Duplicate' })
  })
})

describe('Public projects pages', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  const row = {
    id: 5, title: 'Battery for the lights', summary: 'Lights during power cuts', description: '', status: 'execution', scope: 'House A',
    currency: 'UAH', target: 25000, collected: 0, counted: 40, page: '/projects/5',
    stages: JSON.stringify([{ title: 'Wiring', status: 'execution', target: 13000 }]), pay_ways: JSON.stringify([{ kind: 'cash', text: 'Emma, flat 17' }]),
  }
  const item = { kind: 'table', columns: [], rows: [row, { ...row, id: 6, title: 'Radiators', status: 'done', page: '/projects/6' }] }

  it('lists the projects of projects.list, active and finished', async () => {
    mockApi({ ...publicRoutes, 'GET /public/data/projects.list': { body: item } })
    renderApp('/projects')
    expect(await screen.findByTestId('public-project-5')).toHaveTextContent('Battery for the lights')
    expect(screen.getByRole('heading', { name: uk.cabinet.projects.tabs.finished })).toBeInTheDocument()
    expect(screen.getByTestId('public-project-6')).toHaveTextContent('Radiators')
  })

  it('shows one project with its stages and ways to pay', async () => {
    mockApi({ ...publicRoutes, 'GET /public/data/projects.list': { body: item } })
    renderApp('/projects/5')
    expect(await screen.findByRole('heading', { name: 'Battery for the lights' })).toBeInTheDocument()
    expect(screen.getByTestId('public-stages')).toHaveTextContent('Wiring')
    expect(screen.getByText('Emma, flat 17')).toBeInTheDocument()
  })

  it('asks a guest to log in when projects are for residents', async () => {
    mockApi({ ...publicRoutes })
    renderApp('/projects')
    expect(await screen.findByText(uk.projects.site.residentsOnly)).toBeInTheDocument()
  })

  it('lets the site’s own projects page win', async () => {
    mockApi({ ...publicRoutes, 'GET /site': { body: { ...site, pages: ['/', '/projects'] } } })
    renderApp('/projects')
    const frame = (await screen.findAllByTitle('Тестова громада')).find((el) => el.tagName === 'IFRAME')
    expect(framedPage(frame as HTMLIFrameElement)).toBe('/site/projects.html?lang=uk')
  })
})

describe('The collection', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  const home = (id: number, number: string, over: Record<string, unknown> = {}) => ({
    premise: { id, houseId: 1, houseName: 'House A', number, type: 'apartment' as const }, counted: true, contributed: 0, suggested: 62500, ...over,
  })
  const collecting = (over: Partial<Project> = {}) => project({
    can: { money: false, seeMoney: false, contribute: true, manage: false, edit: false, stageStatus: false, admin: false, expenses: false, seeExpenses: false, estimate: false, seeEstimate: false, export: false, postStatus: false, postUpdate: false },
    openCollection: { stageId: 22, title: 'Wiring', target: 1300000, suggest: 'equal' },
    totals: { target: 2500000, collected: 1840000, otherSources: 1000000, others: [{ name: 'State programme', amount: 1000000 }],
      contributed: 23 },
    mine: [home(17, '17', { contributed: 50000 })],
    ...over,
  })

  it('shows a resident the totals, the suggestion and what they gave, never a debt', async () => {
    mockApi(cabinet({ 'GET /projects/5': { body: collecting() } }))
    renderApp('/my/projects/5')
    const card = await screen.findByTestId('collection-card')
    expect(within(card).getByTestId('other-sources')).toHaveTextContent('State programme')
    expect(within(card).getByTestId('contributed')).toHaveTextContent('23 з 40')
    expect(within(card).getByTestId('open-collection')).toHaveTextContent('Wiring')
    expect(within(card).getByTestId('my-homes')).toHaveTextContent(/625.*ви внесли 500/)
    expect(within(card).queryByTestId('pending')).not.toBeInTheDocument()
    expect(card).not.toHaveTextContent(/борг|винні/i)
    expect(screen.queryByTestId('project-contributors')).not.toBeInTheDocument()
  })

  it('sends "I contributed" for the only premise and lists it as waiting', async () => {
    const after = collecting({ mySubmissions: [{ id: 81, premise: home(17, '17').premise, amount: 62500, day: '2026-12-02', way: 'account', note: '',
      state: 'pending', reason: '', createdAt: '2026-12-02T10:00:00Z' }] })
    let now = collecting()
    const { calls } = mockApi(cabinet({ 'GET /projects/5': () => ({ body: now }),
      'POST /projects/5/contribute': () => { now = after; return { status: 201, body: after } },
      'POST /projects/5/contributions/81/withdraw': () => { now = collecting(); return { body: now } } }))
    const { user } = renderApp('/my/projects/5')
    await user.click(await screen.findByTestId('i-contributed'))
    const dialog = await screen.findByTestId('contribute-modal')
    expect(within(dialog).queryByRole('combobox', { name: uk.cabinet.contribute.premise })).not.toBeInTheDocument()
    await user.type(within(dialog).getByRole('textbox', { name: new RegExp(uk.cabinet.contribute.amount.replace(', {{currency}}', '')) }), '625')
    await user.click(within(dialog).getByTestId('contribute-send'))
    await waitFor(() => expect(callsTo(calls, 'POST /projects/5/contribute')[0]?.body).toMatchObject({ premiseId: 17, amount: 62500, way: 'account' }))
    const mine = await screen.findByTestId('submission-81')
    expect(mine).toHaveTextContent(uk.projects.money.state.pending)
    await user.click(within(mine).getByRole('button', { name: uk.projects.money.withdraw }))
    await user.click(within(await screen.findByRole('dialog')).getByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'POST /projects/5/contributions/81/withdraw')).toHaveLength(1))
  }, 15000)

  it('asks for consent before the first "I contributed" and sends it again', async () => {
    let agreed = false
    const consent = { purpose: 'projects.contributions', category: 'finance', title: 'Облік внесків', description: '', data: [], optional: false,
      given: false, renewal: false, last: null, documentId: 44, version: 1, html: '<p>Я погоджуюсь на облік моїх внесків.</p>' }
    const { calls } = mockApi(cabinet({ 'GET /projects/5': { body: collecting() },
      'GET /me/consents/projects.contributions': { body: consent },
      'POST /me/consents': () => { agreed = true; return { status: 201, body: {} } },
      'POST /projects/5/contribute': () => agreed ? { status: 201, body: collecting() }
        : { status: 409, body: { error: { code: 'consent_required', details: { purpose: 'projects.contributions', documentId: '44', renewal: 'false' } } } } }))
    const { user } = renderApp('/my/projects/5')
    await user.click(await screen.findByTestId('i-contributed'))
    const dialog = await screen.findByTestId('contribute-modal')
    await user.type(within(dialog).getByRole('textbox', { name: new RegExp(uk.cabinet.contribute.amount.replace(', {{currency}}', '')) }), '625')
    await user.click(within(dialog).getByTestId('contribute-send'))
    const ask = await screen.findByTestId('consent-dialog')
    expect(await within(ask).findByText('Я погоджуюсь на облік моїх внесків.')).toBeInTheDocument()
    await user.click(within(ask).getByRole('button', { name: uk.consent.agree }))
    await waitFor(() => expect(callsTo(calls, 'POST /projects/5/contribute')).toHaveLength(2))
    expect(callsTo(calls, 'POST /me/consents')[0].body).toEqual({ purpose: 'projects.contributions', documentId: 44 })
  }, 15000)

  it('asks which premise when the resident has several', async () => {
    const { calls } = mockApi(cabinet({ 'GET /projects/5': { body: collecting({ mine: [home(17, '17'), home(18, '18')] }) },
      'POST /projects/5/contribute': { status: 201, body: collecting() } }))
    const { user } = renderApp('/my/projects/5')
    await user.click(await screen.findByTestId('i-contributed'))
    const dialog = await screen.findByTestId('contribute-modal')
    await user.type(within(dialog).getByRole('textbox', { name: new RegExp(uk.cabinet.contribute.amount.replace(', {{currency}}', '')) }), '100')
    expect(within(dialog).getByTestId('contribute-send')).toBeDisabled()
    await choose(user, uk.cabinet.contribute.premise, 'House A · кв. 18')
    await user.click(within(dialog).getByTestId('contribute-send'))
    await waitFor(() => expect(callsTo(calls, 'POST /projects/5/contribute')[0]?.body).toMatchObject({ premiseId: 18, amount: 10000 }))
  })

  it('shows the open collection to residents without amounts', async () => {
    const open = collecting({ showContributors: true, contributors: [home(17, '17').premise, { id: 40, houseId: 2, houseName: 'House B', number: '40', type: 'apartment' }] })
    mockApi(cabinet({ 'GET /projects/5': { body: open } }))
    renderApp('/my/projects/5')
    const who = await screen.findByTestId('contributors')
    expect(who).toHaveTextContent('House A')
    expect(who).toHaveTextContent('кв. 40')
    expect(who).not.toHaveTextContent('500')
  })

  const contribution = (over: Record<string, unknown> = {}) => ({
    id: 81, stageId: 22, premise: home(17, '17').premise, otherName: '', amount: 62500, day: '2026-12-02', way: 'jar', note: 'from the jar', state: 'pending',
    reason: '', origin: 'resident', createdBy: 'Emma Collins', confirmedBy: '', updatedBy: '', createdAt: '2026-12-02T10:00:00Z', decidedAt: null,
    updatedAt: '2026-12-02T10:00:00Z', ...over,
  })

  it('confirms and rejects from the queue', async () => {
    const item = { ...contribution(), project: { id: 5, title: 'Battery for the lights', currency: 'UAH' }, stageTitle: 'Wiring' }
    const { calls } = mockApi(cabinet({
      'GET /projects/queue': { body: { items: [item, { ...item, id: 82 }], canConfirm: true } },
      'POST /projects/5/contributions/81/confirm': { body: contribution({ state: 'confirmed' }) },
      'POST /projects/5/contributions/82/reject': { body: contribution({ id: 82, state: 'rejected' }) },
    }))
    const { user } = renderApp('/my/projects?tab=queue')
    const card = await screen.findByTestId('queue-81')
    expect(screen.getByTestId('queue-hint')).toHaveTextContent(uk.cabinet.queue.hint)
    expect(within(card).getByRole('link', { name: 'Battery for the lights' })).toHaveAttribute('href', '/my/projects/5/manage')
    expect(screen.getByTestId('tab-queue')).toHaveTextContent('2')
    expect(card).toHaveTextContent('Emma Collins')
    await user.click(within(card).getByTestId('queue-confirm-81'))
    await waitFor(() => expect(callsTo(calls, 'POST /projects/5/contributions/81/confirm')).toHaveLength(1))
    await user.click(within(screen.getByTestId('queue-82')).getByRole('button', { name: uk.manage.contributions.reject }))
    const dialog = await screen.findByTestId('reason-modal')
    await user.type(within(dialog).getByRole('textbox'), 'Not in the jar')
    await user.click(within(dialog).getByRole('button', { name: uk.manage.contributions.reject }))
    await waitFor(() => expect(callsTo(calls, 'POST /projects/5/contributions/82/reject')[0]?.body).toEqual({ reason: 'Not in the jar' }))
  })

  it('lets the Money team record another source and correct with a reason', async () => {
    const money = collecting({ can: { money: true, seeMoney: true, contribute: false, manage: true, edit: false, stageStatus: false, admin: false, expenses: false, seeExpenses: false, estimate: false, seeEstimate: false, export: false, postStatus: false, postUpdate: false },
      myPerms: { ...none, money: true }, totals: { ...collecting().totals!, pending: { amount: 62500, count: 1 } },
      teamSuggest: { perPremise: null, areaMissing: 12 } })
    const confirmed = contribution({ id: 90, state: 'confirmed', origin: 'team', premise: null, otherName: 'Sponsor', note: '' })
    const { calls } = mockApi(cabinet({
      'GET /projects/5': { body: money },
      'GET /projects/5/contributions': { body: { items: [contribution(), confirmed], total: 2 } },
      'POST /projects/5/contributions': { status: 201, body: confirmed },
      'PATCH /projects/5/contributions/90': { body: confirmed },
    }))
    const { user } = renderApp('/my/projects/5/manage')
    const block = await screen.findByTestId('manage-contributions')
    expect(within(block).getByTestId('pending')).toHaveTextContent('625')
    expect(within(block).getByTestId('area-missing')).toHaveTextContent('12')
    expect(await within(block).findByTestId('contribution-81')).toHaveTextContent('Emma Collins')

    await user.click(within(block).getByTestId('record-contribution'))
    const dialog = await screen.findByTestId('record-modal')
    await user.click(within(dialog).getByText(uk.manage.contributions.fromOther))
    await user.type(within(dialog).getByRole('textbox', { name: uk.manage.contributions.otherName }), 'State programme')
    await user.type(within(dialog).getByRole('textbox', { name: new RegExp(uk.cabinet.contribute.amount.replace(', {{currency}}', '')) }), '10000')
    await user.click(within(dialog).getByTestId('record-save'))
    await waitFor(() => expect(callsTo(calls, 'POST /projects/5/contributions')[0]?.body).toMatchObject({ otherName: 'State programme', premiseId: null,
      amount: 1000000, stageId: 22, way: 'cash' }))

    const row = await within(block).findByTestId('contribution-90')
    await user.click(within(row).getByRole('button', { name: uk.manage.contributions.edit }))
    const edit = await screen.findByTestId('record-modal')
    expect(within(edit).getByTestId('record-save')).toBeDisabled()
    await user.type(within(edit).getByRole('textbox', { name: uk.manage.contributions.editReason }), 'Typo in the amount')
    await user.click(within(edit).getByTestId('record-save'))
    await waitFor(() => expect(callsTo(calls, 'PATCH /projects/5/contributions/90')[0]?.body).toMatchObject({ otherName: 'Sponsor', reason: 'Typo in the amount' }))
  })

  it('shows a Work-only member no contributions list', async () => {
    const work = collecting({ can: { money: false, seeMoney: false, contribute: true, manage: true, edit: false, stageStatus: true, admin: false, expenses: false, seeExpenses: false, estimate: false, seeEstimate: false, export: false, postStatus: false, postUpdate: false } })
    mockApi(cabinet({ 'GET /projects/5': { body: work } }))
    renderApp('/my/projects/5/manage')
    expect(await screen.findByTestId('manage-stages')).toBeInTheDocument()
    expect(screen.queryByTestId('manage-contributions')).not.toBeInTheDocument()
  })
})

describe('A project without money', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  // A clean-up day: no collection, no stages, the team's percentage.
  const cleanup = (over: Partial<Project> = {}) => project({
    title: 'Clean-up day', collectionOn: false, totals: null, counted: null, collection: null, payWays: [], stages: [],
    progress: { kind: 'percent', percent: 60 }, progressPercent: 60, ...over,
  })
  const moneyTexts = [uk.projects.howToPay, uk.projects.money.iContributed, uk.projects.money.title, 'Зібрано', 'Долучилися', '₴']

  it('shows residents the progress and no money anywhere', async () => {
    mockApi(cabinet({
      'GET /projects': { body: { items: [cleanup()], total: 1, managesAny: false } },
      'GET /projects/5': { body: cleanup() },
    }))
    const { user } = renderApp('/my/projects')
    const card = await screen.findByTestId('project-5')
    expect(card).toHaveTextContent('Виконано на 60%')
    for (const w of moneyTexts) expect(card).not.toHaveTextContent(w)
    await user.click(card)
    expect(await screen.findByTestId('project-progress')).toHaveTextContent('Виконано на 60%')
    expect(screen.queryByTestId('collection-card')).not.toBeInTheDocument()
    for (const w of moneyTexts) expect(document.body).not.toHaveTextContent(w)
  })

  it('counts the progress from the stages, cancelled ones left out', async () => {
    mockApi(cabinet({ 'GET /projects/5': { body: cleanup({ stages: project().stages.map((s) => ({ id: s.id, title: s.title, status: s.status })),
      progress: { kind: 'stages', done: 1, total: 2, percent: 50 } }) } }))
    renderApp('/my/projects/5')
    const progress = await screen.findByTestId('project-progress')
    expect(progress).toHaveTextContent('Етапи: виконано 1 з 2')
    expect(progress).toHaveTextContent('Wiring')
    expect(progress).not.toHaveTextContent('ціль')
  })

  it('lets the Project tick switch the collection on and set the percentage', async () => {
    const lead = cleanup({ can: { money: false, seeMoney: false, contribute: false, manage: true, edit: true, stageStatus: true, admin: false, expenses: false, seeExpenses: false, estimate: false, seeEstimate: false, export: false, postStatus: false, postUpdate: false } })
    const { calls } = mockApi(cabinet({ 'GET /projects/5': { body: lead }, 'PATCH /projects/5': { body: lead } }))
    const { user } = renderApp('/my/projects/5/manage')
    const money = await screen.findByTestId('manage-money')
    expect(within(money).queryByRole('textbox', { name: uk.manage.pay.url })).not.toBeInTheDocument()
    expect(within(money).queryByText(uk.manage.pay.title)).not.toBeInTheDocument()
    expect(screen.queryByTestId('counted')).not.toBeInTheDocument()
    expect(screen.queryByText(uk.manage.residents.expenses)).not.toBeInTheDocument()

    const percent = within(screen.getByTestId('manage-status')).getByRole('textbox', { name: new RegExp(uk.manage.status.progress) })
    await user.clear(percent)
    await user.type(percent, '75')
    await user.click(within(screen.getByTestId('manage-status')).getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'PATCH /projects/5')[0]?.body).toEqual({ progressPercent: 75 }))

    await user.click(within(money).getByRole('switch', { name: new RegExp(uk.manage.money.switch) }))
    await waitFor(() => expect(callsTo(calls, 'PATCH /projects/5')[1]?.body).toEqual({ collectionOn: true }))
  })

  it('shows the team a fresh draft without money: no contributions, no counted premises, no money card', async () => {
    const draft = cleanup({ published: false, status: 'idea', progress: null, progressPercent: null,
      can: { money: false, seeMoney: false, contribute: false, manage: true, edit: true, stageStatus: true, admin: false, expenses: false, seeExpenses: false, estimate: false, seeEstimate: false, export: false, postStatus: false, postUpdate: false } })
    mockApi(cabinet({ 'GET /projects/5': { body: draft } }))
    const { user } = renderApp('/my/projects/5')
    expect(await screen.findByText(uk.projects.draft)).toBeInTheDocument()
    expect(screen.queryByTestId('collection-card')).not.toBeInTheDocument()
    expect(screen.queryByTestId('project-progress')).not.toBeInTheDocument()
    for (const w of moneyTexts) expect(document.body).not.toHaveTextContent(w)
    await user.click(screen.getByTestId('manage'))
    expect(await screen.findByTestId('manage-money')).toBeInTheDocument()
    expect(screen.queryByText(uk.manage.contributions.title)).not.toBeInTheDocument()
    expect(screen.queryByTestId('counted')).not.toBeInTheDocument()
    for (const w of ['Зібрано', 'Долучилися', uk.manage.contributions.record]) expect(document.body).not.toHaveTextContent(w)
  })

  it('shows the money fields once the collection is on', async () => {
    const lead = project({ stages: [], collection: { target: 4800000, open: true, suggest: 'area' },
      can: { money: false, seeMoney: false, contribute: false, manage: true, edit: true, stageStatus: true, admin: false, expenses: false, seeExpenses: false, estimate: false, seeEstimate: false, export: false, postStatus: false, postUpdate: false } })
    mockApi(cabinet({ 'GET /projects/5': { body: lead } }))
    renderApp('/my/projects/5/manage')
    const money = await screen.findByTestId('manage-money')
    expect(within(money).getByRole('switch', { name: new RegExp(uk.manage.money.switch) })).toBeChecked()
    expect(money).toHaveTextContent(uk.manage.money.switchHintOn)
    expect(money).not.toHaveTextContent(uk.manage.money.switchHint)
    expect(within(money).getByText(uk.manage.pay.title)).toBeInTheDocument()
    expect(screen.getByTestId('counted')).toBeInTheDocument()
  })

  it('shows the public page without money', async () => {
    const row = {
      id: 9, title: 'Clean-up day', summary: '', description: '', status: 'execution', scope: 'House A', currency: 'UAH', page: '/projects/9',
      collection: false, expenses: false, progress: 60, stages_done: null, stages_total: null,
      target: null, collected: null, counted: null, pay_ways: null, stages: '[]',
    }
    mockApi({ ...publicRoutes, 'GET /public/data/projects.list': { body: { kind: 'table', columns: [], rows: [row] } } })
    const { user } = renderApp('/projects')
    const card = await screen.findByTestId('public-project-9')
    expect(card).toHaveTextContent('Виконано на 60%')
    await user.click(card)
    expect(await screen.findByTestId('public-stages')).toHaveTextContent('Виконано на 60%')
    expect(screen.queryByTestId('public-money')).not.toBeInTheDocument()
    for (const w of [uk.projects.howToPay, 'Зібрано', 'Долучилися', '₴']) expect(document.body).not.toHaveTextContent(w)
  })
})

describe('Admin project without money', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('shows the progress, the money switch and no money', async () => {
    const p = project({ collectionOn: false, totals: null, counted: null, payWays: [], progress: { kind: 'percent', percent: 30 }, stages: [], progressPercent: 30,
      can: { money: false, seeMoney: false, contribute: false, manage: true, edit: true, stageStatus: true, admin: true, expenses: false, seeExpenses: false, estimate: false, seeEstimate: false, export: false, postStatus: false, postUpdate: false } })
    mockApi({ ...adminRoutes, 'GET /admin/modules': { body: [adminModule] }, 'GET /admin/projects/5': { body: p },
      'GET /admin/projects/options': { body: options } })
    renderApp('/admin/modules/projects/5')
    expect(await screen.findByText('Виконано на 30%')).toBeInTheDocument()
    expect(screen.getByRole('switch', { name: new RegExp(uk.manage.money.switch) })).not.toBeChecked()
    expect(screen.queryByTestId('manage-contributions')).not.toBeInTheDocument()
    expect(screen.queryByTestId('counted')).not.toBeInTheDocument()
    expect(document.body).not.toHaveTextContent(uk.projects.counted.replace(': {{count}}', ''))
    for (const w of ['Зібрано', 'Долучилися', '₴']) expect(document.body).not.toHaveTextContent(w)
  })
})

describe('Project expenses and stage closing', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  const can = { money: false, seeMoney: false, contribute: false, manage: false, edit: false, stageStatus: false, admin: false, expenses: false, seeExpenses: false, estimate: false, seeEstimate: false, export: false, postStatus: false, postUpdate: false }
  const receipt = { id: 301, name: 'receipt.pdf', contentType: 'application/pdf', size: 1000, url: '/api/v1/projects/5/files/301' }
  const photo = { id: 302, name: 'done.png', contentType: 'image/png', size: 1000, url: '/api/v1/projects/5/files/302' }
  const expense = { id: 41, stageId: 21, what: 'Battery 200 Ah', amount: 1150000, day: '2026-11-20', state: 'live', reason: '', files: [receipt] }
  const closed = (over: Partial<Project> = {}) => project({
    expensesOn: true, spent: 1150000,
    stages: [
      { id: 21, title: 'Battery and inverter', status: 'done', target: 1200000, collectionOpen: false, suggest: 'none', collected: 0, otherSources: [], contributed: 0,
        spent: 1150000, closing: { note: 'Installed in the basement', closedBy: 'Petro Work', closedAt: '2026-11-25T10:00:00Z', files: [photo] } },
      { id: 22, title: 'Wiring', status: 'execution', target: 1300000, collectionOpen: true, suggest: 'none', collected: 0, otherSources: [], contributed: 0, spent: 0 },
    ],
    ...over,
  })

  it('shows a resident the spent total, the closing record and, with the switch on, the lines', async () => {
    const { calls } = mockApi(cabinet({ 'GET /projects/5': { body: closed() } }))
    renderApp('/my/projects/5')
    expect(await screen.findByTestId('collection-card')).toHaveTextContent(uk.projects.expenses.spent.replace(' {{amount}}', ''))
    expect(screen.getByTestId('closing')).toHaveTextContent('Installed in the basement')
    expect(screen.getByRole('img', { name: 'done.png' })).toHaveAttribute('src', photo.url)
    // Show expense lines is off: no lines and no request for them.
    expect(screen.queryByTestId('expenses-card')).not.toBeInTheDocument()
    expect(callsTo(calls, 'GET /projects/5/expenses')).toHaveLength(0)
  })

  it('lists the expense lines with receipts when they are shown to residents', async () => {
    mockApi(cabinet({
      'GET /projects/5': { body: closed({ showExpenses: true, can: { ...can, seeExpenses: true } }) },
      'GET /projects/5/expenses': { body: { items: [expense], full: false } },
    }))
    renderApp('/my/projects/5')
    const card = await screen.findByTestId('expenses-card')
    expect(await within(card).findByText('Battery 200 Ah')).toBeInTheDocument()
    expect(within(card).getByRole('link', { name: 'receipt.pdf' })).toHaveAttribute('href', receipt.url)
    expect(within(card).queryByText(/додав/)).not.toBeInTheDocument()
  })

  it('shows spent without a collection', async () => {
    mockApi(cabinet({ 'GET /projects/5': { body: closed({ collectionOn: false, totals: null, counted: null, payWays: [] }) } }))
    renderApp('/my/projects/5')
    expect(await screen.findByTestId('expenses-card')).toHaveTextContent(uk.projects.expenses.spent.replace(' {{amount}}', ''))
    expect(screen.queryByTestId('collection-card')).not.toBeInTheDocument()
  })

  it('lets the Money team add, correct and delete expenses', async () => {
    const money = closed({ can: { ...can, manage: true, money: true, seeMoney: true, expenses: true, seeExpenses: true, estimate: false, seeEstimate: false, export: true, postStatus: false, postUpdate: false }, myPerms: { ...none, money: true },
      balance: -1150000 })
    const { calls } = mockApi(cabinet({
      'GET /projects/5': { body: money },
      'GET /projects/5/contributions': { body: { items: [], total: 0 } },
      'GET /projects/5/expenses': { body: { items: [{ ...expense, createdBy: 'Olena Money' }], full: true } },
      'POST /projects/5/expenses': { status: 201, body: expense },
      'PATCH /projects/5/expenses/41': { body: expense },
      'POST /projects/5/expenses/41/delete': { body: { ...expense, state: 'deleted' } },
    }))
    const { user } = renderApp('/my/projects/5/manage')
    const block = await screen.findByTestId('manage-expenses')
    expect(within(block).queryByTestId('expenses-switch')).not.toBeInTheDocument()
    expect(within(block).getByTestId('expenses-csv')).toHaveAttribute('href', '/api/v1/projects/5/expenses.csv?lang=uk')
    expect(screen.getByTestId('contributions-csv')).toHaveAttribute('href', '/api/v1/projects/5/contributions.csv?lang=uk')
    expect(await within(block).findByText(/Olena Money/)).toBeInTheDocument()

    await user.click(within(block).getByTestId('add-expense'))
    let dialog = await screen.findByTestId('expense-modal')
    await user.type(within(dialog).getByRole('textbox', { name: uk.manage.expenses.what }), 'Cable 30 m')
    await user.type(within(dialog).getByRole('textbox', { name: new RegExp(uk.manage.expenses.amount.replace(', {{currency}}', '')) }), '950')
    const input = dialog.querySelector('input[type=file]') as HTMLInputElement
    await user.upload(input, new File(['%PDF-1.4'], 'cable.pdf', { type: 'application/pdf' }))
    await user.click(within(dialog).getByTestId('expense-save'))
    await waitFor(() => expect(callsTo(calls, 'POST /projects/5/expenses')).toHaveLength(1))
    const sent = callsTo(calls, 'POST /projects/5/expenses')[0].body as FormData
    expect(sent.get('what')).toBe('Cable 30 m')
    expect(sent.get('amount')).toBe('95000')
    expect((sent.get('files') as File).name).toBe('cable.pdf')

    // A correction asks for a reason.
    await user.click(within(screen.getByTestId('expense-41')).getByRole('button', { name: uk.manage.expenses.edit }))
    dialog = await screen.findByTestId('expense-modal')
    expect(within(dialog).getByTestId('expense-save')).toBeDisabled()
    await user.type(within(dialog).getByRole('textbox', { name: uk.manage.expenses.reason }), 'price')
    await user.click(within(dialog).getByTestId('expense-save'))
    await waitFor(() => expect(callsTo(calls, 'PATCH /projects/5/expenses/41')).toHaveLength(1))
    expect((callsTo(calls, 'PATCH /projects/5/expenses/41')[0].body as FormData).get('reason')).toBe('price')

    await user.click(within(screen.getByTestId('expense-41')).getByRole('button', { name: uk.manage.expenses.delete }))
    const reason = await screen.findByTestId('reason-modal')
    await user.type(within(reason).getByRole('textbox'), 'paid twice')
    await user.click(within(reason).getByRole('button', { name: uk.manage.expenses.delete }))
    await waitFor(() => expect(callsTo(calls, 'POST /projects/5/expenses/41/delete')[0]?.body).toEqual({ reason: 'paid twice' }))
  }, 20000)

  it('lets the Project team switch expenses on and show the lines', async () => {
    const lead = project({ can: { ...can, manage: true, edit: true, stageStatus: true }, myPerms: { money: false, work: false, manage: true } })
    const { calls } = mockApi(cabinet({ 'GET /projects/5': { body: lead }, 'PATCH /projects/5': { body: { ...lead, expensesOn: true, spent: 0 } } }))
    const { user } = renderApp('/my/projects/5/manage')
    const block = await screen.findByTestId('manage-expenses')
    await user.click(within(block).getByRole('switch', { name: new RegExp(uk.manage.expenses.switch) }))
    await waitFor(() => expect(callsTo(calls, 'PATCH /projects/5')[0]?.body).toEqual({ expensesOn: true }))
    await user.click(await within(block).findByRole('switch', { name: new RegExp(uk.manage.expenses.showLines) }))
    await waitFor(() => expect(callsTo(calls, 'PATCH /projects/5')[1]?.body).toEqual({ showExpenses: true }))
  })

  it('offers the balance switch only when the module allows it', async () => {
    const leadCan = { ...can, manage: true, edit: true, stageStatus: true }
    const off = closed({ can: leadCan, myPerms: { money: false, work: false, manage: true } })
    mockApi(cabinet({ 'GET /projects/5': { body: off } }))
    const first = renderApp('/my/projects/5/manage')
    await screen.findByTestId('manage-expenses')
    expect(screen.queryByTestId('show-balance')).not.toBeInTheDocument()
    first.unmount()

    const allowed = { ...off, balanceAllowed: true }
    const { calls } = mockApi(cabinet({ 'GET /projects/5': { body: allowed }, 'PATCH /projects/5': { body: { ...allowed, showBalance: true } } }))
    const { user } = renderApp('/my/projects/5/manage')
    const block = await screen.findByTestId('manage-expenses')
    await user.click(within(block).getByRole('switch', { name: new RegExp(uk.manage.expenses.showBalance) }))
    await waitFor(() => expect(callsTo(calls, 'PATCH /projects/5')[0]?.body).toEqual({ showBalance: true }))
  })

  it('shows a resident the balance when the project shows it', async () => {
    mockApi(cabinet({ 'GET /projects/5': { body: closed({ balanceAllowed: true, showBalance: true, balance: 50000 }) } }))
    renderApp('/my/projects/5')
    expect(await screen.findByTestId('spent')).toHaveTextContent(uk.projects.expenses.balance.replace(' {{amount}}', ''))
  })
})

describe('Status in the chats, updates and the finish hint', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  const leadCan = { money: false, seeMoney: false, contribute: false, manage: true, edit: true, stageStatus: true, admin: false, expenses: false,
    seeExpenses: false, estimate: false, seeEstimate: false, export: false, postStatus: true, postUpdate: true }
  const opts = { ...options, labels: [{ id: 3, name: 'residents' }, { id: 4, name: 'news' }], feedLabelIds: [4] }
  const status = {
    text: '🏗 <b>Battery for the lights</b>\nHouse A · Виконання\n\nЕтапи: виконано 1 з 2  ▓▓▓▓▓░░░░░ 50%\nЗібрано 0 &lt;₴&gt;',
    buttons: [{ text: '💰 Я вніс(ла)', url: 'https://t.me/bot?start=project_5' }, { text: 'Детальніше', url: 'https://t.me/bot?start=project_5' }],
    posted: null,
  }
  const update = { id: 41, body: 'Poles are in.', imageUrl: null, publishedAt: '2026-12-02T10:00:00Z', authorName: 'Iryna', important: false, pinned: false,
    relevantUntil: null, project: { id: 5, title: 'Battery for the lights' } }

  it('lets the lead choose Announce to, preview the message and post it, pinned', async () => {
    const lead = project({ can: leadCan, labelIds: [3], feedOn: true })
    const { calls } = mockApi(cabinet({
      'GET /projects/5': { body: lead },
      'GET /projects/options': { body: opts },
      'GET /projects/5/status': { body: status },
      'POST /projects/5/status': { body: { chats: 2 } },
      'PATCH /projects/5': { body: lead },
    }))
    const { user } = renderApp('/my/projects/5/manage')
    const block = await screen.findByTestId('manage-telegram')
    const preview = await within(block).findByTestId('status-preview')
    expect(preview).toHaveTextContent('Battery for the lights')
    expect(preview).toHaveTextContent('Зібрано 0 <₴>')
    expect(within(preview).getByText('Battery for the lights').tagName).toBe('B')
    expect(preview).toHaveTextContent('Детальніше')
    expect(within(block).getByTestId('status-posted')).toHaveTextContent(uk.manage.telegram.never)
    await user.click(within(block).getByRole('switch', { name: new RegExp(uk.manage.telegram.pin) }))
    await user.click(within(block).getByTestId('post-status'))
    await user.click(within(await screen.findByRole('dialog')).getByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'POST /projects/5/status')[0]?.body).toEqual({ pin: true }))
    expect(await within(block).findByText(uk.manage.telegram.sent.replace('{{count}}', '2'))).toBeInTheDocument()
  })

  it('writes an update and lists it on the project page', async () => {
    const lead = project({ can: leadCan, labelIds: [3], feedOn: true })
    const { calls } = mockApi(cabinet({
      'GET /projects/5': { body: lead },
      'GET /projects/options': { body: opts },
      'GET /projects/5/updates': { body: { items: [update] } },
      'POST /projects/5/updates': { status: 201, body: update },
    }))
    const { user } = renderApp('/my/projects/5')
    const block = await screen.findByTestId('project-updates')
    expect(await within(block).findByText('Poles are in.')).toBeInTheDocument()
    expect(within(block).queryByTestId('post-project')).not.toBeInTheDocument()
    await user.click(within(block).getByTestId('write-update'))
    const dialog = await screen.findByRole('dialog')
    await user.type(within(dialog).getByTestId('update-body'), 'Cameras ordered.')
    await user.click(within(dialog).getByRole('switch', { name: new RegExp(uk.projects.updates.important) }))
    await user.click(within(dialog).getByTestId('update-publish'))
    // The Feed's default labels come first.
    await waitFor(() => expect(callsTo(calls, 'POST /projects/5/updates')[0]?.body).toEqual({ body: 'Cameras ordered.', labelIds: [4], important: true }))
  })

  it('shows a resident the updates, but no buttons, no Telegram block and no hint', async () => {
    const seen = project({ feedOn: true, readyToFinish: false })
    mockApi(cabinet({ 'GET /projects/5': { body: seen }, 'GET /projects/5/updates': { body: { items: [update] } } }))
    renderApp('/my/projects/5')
    const block = await screen.findByTestId('project-updates')
    expect(await within(block).findByText('Poles are in.')).toBeInTheDocument()
    expect(screen.queryByTestId('write-update')).not.toBeInTheDocument()
    expect(screen.queryByTestId('finish-hint')).not.toBeInTheDocument()
    expect(screen.queryByTestId('manage-telegram')).not.toBeInTheDocument()
  })

  it('hides updates while the Feed is off, and when there are none for a resident', async () => {
    mockApi(cabinet({ 'GET /projects/5': { body: project({ feedOn: false }) } }))
    renderApp('/my/projects/5')
    expect(await screen.findByRole('heading', { name: 'Battery for the lights' })).toBeInTheDocument()
    expect(screen.queryByTestId('project-updates')).not.toBeInTheDocument()
  })

  it('offers the lead to finish the project when its stages are done', async () => {
    const lead = project({ can: leadCan, readyToFinish: true })
    const { calls } = mockApi(cabinet({ 'GET /projects/5': { body: lead }, 'PATCH /projects/5': { body: { ...lead, status: 'done', readyToFinish: false } } }))
    const { user } = renderApp('/my/projects/5')
    const hint = await screen.findByTestId('finish-hint')
    expect(hint).toHaveTextContent(uk.manage.finish.hint)
    await user.click(within(hint).getByTestId('finish-project'))
    await waitFor(() => expect(callsTo(calls, 'PATCH /projects/5')[0]?.body).toEqual({ status: 'done' }))
  })

  it('gives a Money member no Post status and no Write an update', async () => {
    const money = project({ can: { ...leadCan, edit: false, money: true, seeMoney: true, postStatus: false, postUpdate: false }, feedOn: true, readyToFinish: true })
    mockApi(cabinet({ 'GET /projects/5': { body: money }, 'GET /projects/5/updates': { body: { items: [update] } },
      'GET /projects/5/contributions': { body: { items: [], total: 0 } } }))
    renderApp('/my/projects/5/manage')
    expect(await screen.findByTestId('manage-contributions')).toBeInTheDocument()
    expect(screen.queryByTestId('manage-telegram')).not.toBeInTheDocument()
    expect(screen.queryByTestId('finish-hint')).not.toBeInTheDocument()
  })

  it('posts the status and writes updates in the admin panel for an admin outside the team', async () => {
    const live = project({ can: { ...leadCan, admin: true, money: true, seeMoney: true }, labelIds: [3], feedOn: true, readyToFinish: true })
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/modules': { body: [adminModule] },
      'GET /admin/projects/5': { body: live },
      'GET /admin/projects/options': { body: opts },
      'GET /admin/projects/queue': { body: { items: [], canConfirm: true } },
      'GET /admin/projects/5/status': { body: { ...status, posted: { at: '2026-12-02T10:00:00Z', by: 'Iryna Lead', pin: true, chats: 2, final: false } } },
      'POST /admin/projects/5/status': { body: { chats: 2 } },
      'GET /admin/projects/5/updates': { body: { items: [update] } },
      'GET /admin/projects/5/contributions': { body: { items: [], total: 0 } },
      'PATCH /admin/projects/5': { body: live },
    })
    const { user } = renderApp('/admin/modules/projects/5')
    const block = await screen.findByTestId('manage-telegram')
    expect(await within(block).findByTestId('status-posted')).toHaveTextContent('Iryna Lead')
    expect(within(block).getByTestId('status-posted')).toHaveTextContent(uk.manage.telegram.pinned)
    await user.click(within(block).getByTestId('post-status'))
    expect(await screen.findByText(uk.manage.telegram.repostConfirm)).toBeInTheDocument()
    await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/projects/5/status')).toHaveLength(1))
    expect(await screen.findByTestId('project-updates')).toHaveTextContent('Poles are in.')
    await user.click(within(screen.getByTestId('finish-hint')).getByTestId('finish-project'))
    await waitFor(() => expect(callsTo(calls, 'PATCH /admin/projects/5')[0]?.body).toEqual({ status: 'done' }))
  })
})
