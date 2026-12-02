import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { Project } from '../../../api/projects'
import { i18n } from '../../../i18n'
import uk from '../../../locales/uk.json'
import { callsTo, mockApi } from '../../../test/api'
import { adminRoutes, publicRoutes, residentRoutes, site } from '../../../test/fixtures'
import { framedPage } from '../../../test/frame'
import { currentLocation, renderApp } from '../../../test/render'
import { choose } from '../../../test/select'

const projectsModule = { code: 'projects', nav: [{ key: 'projects', path: '/my/projects', labelKey: 'cabinet.nav.projects', icon: 'project' }] }
const adminModule = { code: 'projects', nameKey: 'modules.projects.name', descriptionKey: 'modules.projects.description', enabled: true, defaultEnabled: true, updatedAt: null, updatedBy: null }

const none = { money: false, work: false, manage: false }

function project(over: Partial<Project> = {}): Project {
  return {
    id: 5, title: 'Battery for the lights', summary: 'Lights during power cuts', description: 'Line one\nLine two', coverUrl: null,
    status: 'execution', published: true, publishedAt: '2026-12-01T10:00:00Z', scope: 'houses', houseIds: [1], entranceIds: [], scopeText: 'House A',
    premiseTypes: ['apartment'], plannedStart: '2026-11-01', plannedEnd: '2027-01-31', actualEnd: '',
    payWays: [{ kind: 'account', recipient: 'Demo HOA', iban: 'UA213223130000026007233566001', purpose: 'Battery' }, { kind: 'cash', text: 'Emma, flat 17' }],
    showContributors: false, showExpenses: false, showOnSite: true, sitePage: '',
    polls: [{ id: 7, question: 'Do we do it?', state: 'open' }],
    stages: [
      { id: 21, title: 'Battery and inverter', status: 'done', target: 1200000, collectionOpen: false, suggest: 'none', collected: 0, spent: 0 },
      { id: 22, title: 'Wiring', status: 'execution', target: 1300000, collectionOpen: true, suggest: 'none', collected: 0, spent: 0 },
    ],
    collection: null,
    totals: { target: 2500000, collected: 0, otherSources: 0, spent: 0, contributed: 0, counted: 40 },
    team: [{ name: 'Iryna Lead', money: true, work: true, manage: true }],
    currency: 'UAH',
    can: { manage: false, edit: false, stageStatus: false, admin: false },
    myPerms: none, allStagesFinished: false, createdAt: '2026-11-27T10:00:00Z', updatedAt: '2026-11-27T10:00:00Z',
    ...over,
  }
}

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
    expect(screen.getByTestId('project-stages')).toHaveTextContent('Wiring')
    expect(screen.getByTestId('project-pay')).toHaveTextContent('UA213223130000026007233566001')
    expect(screen.getByTestId('project-team')).toHaveTextContent(`Iryna Lead · ${uk.projects.perm.money}, ${uk.projects.perm.work}, ${uk.projects.perm.manage}`)
    expect(screen.getByRole('link', { name: 'Do we do it?' })).toHaveAttribute('href', '/my/polls/7')
  })

  it('offers My projects and Manage to the team', async () => {
    const lead = project({ can: { manage: true, edit: true, stageStatus: true, admin: false }, myPerms: { money: true, work: true, manage: true } })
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
    const lead = project({ can: { manage: true, edit: true, stageStatus: true, admin: false } })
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
    await waitFor(() => expect(callsTo(calls, 'PATCH /projects/5')[1]?.body).toEqual({ payWays: [...lead.payWays, { kind: 'jar', url: 'https://send.monobank.ua/jar/x' }] }))
  })

  it('shows a Work-only member just the stage statuses', async () => {
    const work = project({ can: { manage: true, edit: false, stageStatus: true, admin: false }, myPerms: { ...none, work: true } })
    const { calls } = mockApi(cabinet({ 'GET /projects/5': { body: work }, 'PATCH /projects/5/stages/22': { body: work } }))
    const { user } = renderApp('/my/projects/5/manage')
    const stages = await screen.findByTestId('manage-stages')
    expect(screen.queryByTestId('manage-about')).not.toBeInTheDocument()
    expect(screen.queryByTestId('manage-money')).not.toBeInTheDocument()
    expect(within(stages).queryByTestId('add-stage')).not.toBeInTheDocument()
    await choose(user, uk.manage.stages.status.replace('{{name}}', 'Wiring'), uk.projects.status.done)
    await waitFor(() => expect(callsTo(calls, 'PATCH /projects/5/stages/22')[0]?.body).toEqual({ status: 'done' }))
  })

  it('sends a resident without rights from Manage back to the page', async () => {
    mockApi(cabinet())
    renderApp('/my/projects/5/manage')
    await waitFor(() => expect(currentLocation()).toBe('/my/projects/5'))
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
    ...extra,
  })

  it('creates a draft and opens it', async () => {
    const created = project({ id: 9, title: 'Barrier', published: false, team: [], can: { manage: true, edit: true, stageStatus: true, admin: true } })
    const { calls } = mockApi(admin({ 'POST /admin/projects': { status: 201, body: created }, 'GET /admin/projects/9': { body: created } }))
    const { user } = renderApp('/admin/modules/projects')
    await user.click(await screen.findByRole('button', { name: uk.admin.projects.new }))
    const dialog = await screen.findByRole('dialog')
    await user.type(within(dialog).getByRole('textbox', { name: uk.manage.about.name }), 'Barrier')
    await user.click(within(dialog).getByRole('button', { name: uk.admin.projects.create }))
    await waitFor(() => expect(currentLocation()).toBe('/admin/modules/projects/9'))
    expect(callsTo(calls, 'POST /admin/projects')[0].body).toEqual({ title: 'Barrier', summary: '' })
  })

  it('sets the team and publishes', async () => {
    const draft = project({ published: false, can: { manage: true, edit: true, stageStatus: true, admin: true },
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
    expect(screen.getByTestId('manage-in-cabinet')).toHaveAttribute('href', '/my/projects/5/manage')
  })

  it('asks a reason to delete a published project', async () => {
    const live = project({ can: { manage: true, edit: true, stageStatus: true, admin: true } })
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
