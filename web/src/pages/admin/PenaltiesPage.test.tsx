import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminRoutes, feedModule, penaltiesModule, penalty } from '../../test/fixtures'
import { renderApp } from '../../test/render'

const on = { 'GET /admin/modules': { body: [feedModule(), penaltiesModule({ enabled: true })] } }
const settings = { notifyPerson: true, quickDurations: ['1h', '1d', '7d'], appealsTo: 'admins', appealLabelIds: [] }
const warned = penalty({ id: 8, kind: 'warning', state: 'done', chats: [{ ...penalty().chats[0], id: 80, state: 'done', endsAt: null }], endsAt: null })

describe('PenaltiesPage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('shows the turned-off card while the module is off', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/modules': { body: [penaltiesModule()] } })
    renderApp('/admin/modules/penalties')
    expect(await screen.findByText(uk.admin.moduleOff.title)).toBeInTheDocument()
    expect(screen.queryByRole('tab')).not.toBeInTheDocument()
  })

  it('lists active penalties and lifts one', async () => {
    const { calls } = mockApi({
      ...adminRoutes, ...on,
      'GET /admin/penalties': (req) => ({ body: req.query.get('active') === '1' ? { items: [penalty()], total: 1 } : { items: [penalty(), warned], total: 2 } }),
      'POST /admin/penalties/7/lift': { status: 204 },
    })
    const { user } = renderApp('/admin/modules/penalties')
    const row = (await screen.findByRole('link', { name: 'Test Person' })).closest('tr')!
    expect(row.textContent).toContain(uk.admin.penalties.kind.mute)
    expect(row.textContent).toContain('Our yard')
    expect(row.textContent).toContain('Adam Admin')
    expect(screen.queryByText(uk.admin.penalties.kind.warning)).not.toBeInTheDocument()
    await user.click(within(row).getByRole('button', { name: uk.admin.penalties.lift }))
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/penalties/7/lift')).toHaveLength(1))
  })

  it('counts active penalties on the Active tab', async () => {
    mockApi({
      ...adminRoutes, ...on,
      'GET /admin/penalties': (req) => ({ body: req.query.get('active') === '1' ? { items: [penalty()], total: 3 } : { items: [penalty(), warned], total: 2 } }),
    })
    renderApp('/admin/modules/penalties')
    const badge = await screen.findByTestId('penalties-active-count')
    expect(badge).toHaveTextContent('3')
    expect(screen.getByRole('tab', { name: /Активні/ })).toContainElement(badge)
  })

  it('shows no count on the Active tab when nothing is active', async () => {
    mockApi({ ...adminRoutes, ...on, 'GET /admin/penalties': { body: { items: [], total: 0 } } })
    renderApp('/admin/modules/penalties')
    expect(await screen.findByText(uk.admin.penalties.empty.title)).toBeInTheDocument()
    expect(screen.queryByTestId('penalties-active-count')).not.toBeInTheDocument()
  })

  it('shows every state in the history', async () => {
    mockApi({ ...adminRoutes, ...on, 'GET /admin/penalties': { body: { items: [penalty(), warned], total: 2 } } })
    const { user } = renderApp('/admin/modules/penalties')
    await user.click(await screen.findByRole('tab', { name: uk.admin.penalties.tabs.history }))
    expect(await screen.findByText(uk.admin.penalties.kind.warning)).toBeInTheDocument()
    expect(screen.getByText(uk.admin.penalties.state.done)).toBeInTheDocument()
  })

  it('explains how to give penalties when there are none', async () => {
    mockApi({ ...adminRoutes, ...on, 'GET /admin/penalties': { body: { items: [], total: 0 } } })
    renderApp('/admin/modules/penalties')
    expect(await screen.findByText(uk.admin.penalties.empty.title)).toBeInTheDocument()
    expect(screen.getByText(/\/mute 24h/)).toBeInTheDocument()
  })

  it('has a button to give a penalty from the panel', async () => {
    mockApi({ ...adminRoutes, ...on, 'GET /admin/penalties': { body: { items: [], total: 0 } } })
    renderApp('/admin/modules/penalties')
    expect(await screen.findByRole('link', { name: uk.admin.penalties.issue.new })).toHaveAttribute('href', '/admin/modules/penalties/new')
  })

  it('opens the issue page for a person from their page', async () => {
    mockApi({ ...adminRoutes, ...on, 'GET /admin/penalties/people/telegram/2000001': { body: {
      person: { messenger: 'telegram', externalId: '2000001', name: 'Test Person', username: '', userId: null, chats: [] }, items: [], total: 0 } } })
    renderApp('/admin/modules/penalties/people/telegram/2000001')
    expect(await screen.findByRole('link', { name: uk.admin.penalties.issue.new }))
      .toHaveAttribute('href', '/admin/modules/penalties/new?messenger=telegram&externalId=2000001')
  })

  it('pages the history by 50', async () => {
    const many = Array.from({ length: 50 }, (_, i) => penalty({ id: 100 + i }))
    const { calls } = mockApi({ ...adminRoutes, ...on, 'GET /admin/penalties': { body: { items: many, total: 120 } } })
    const { user } = renderApp('/admin/modules/penalties?tab=history')
    await user.click(await screen.findByRole('button', { name: '2' }))
    await waitFor(() => expect(callsTo(calls, 'GET /admin/penalties').some((c) => c.query.get('offset') === '50')).toBe(true))
  })

  it('saves the module settings', async () => {
    const { calls } = mockApi({ ...adminRoutes, ...on,
      'GET /admin/penalties/settings': { body: settings },
      'PUT /admin/penalties/settings': (req) => ({ body: req.body }) })
    const { user } = renderApp('/admin/modules/penalties?tab=settings')
    await user.click(await screen.findByRole('switch', { name: new RegExp(uk.admin.penalties.settings.notify) }))
    await user.click(screen.getByRole('button', { name: uk.admin.penalties.settings.save }))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/penalties/settings')).toHaveLength(1))
    expect(callsTo(calls, 'PUT /admin/penalties/settings')[0].body).toEqual({ notifyPerson: false, quickDurations: ['1h', '1d', '7d'],
      appealsTo: 'admins', appealLabelIds: [] })
  })

  it('shows the server refusing forever as a quick duration', async () => {
    mockApi({ ...adminRoutes, ...on,
      'GET /admin/penalties/settings': { body: { ...settings, quickDurations: ['1h'] } },
      'PUT /admin/penalties/settings': { status: 422, body: { error: { code: 'validation', fields: { quickDurations: 'invalid' } } } } })
    const { user } = renderApp('/admin/modules/penalties?tab=settings')
    await user.click(await screen.findByRole('button', { name: uk.admin.penalties.settings.save }))
    expect(await screen.findByText(uk.admin.penalties.settings.quickInvalid)).toBeInTheDocument()
  })

  it('pages the penalties of a person', async () => {
    const many = Array.from({ length: 50 }, (_, i) => penalty({ id: 200 + i }))
    const { calls } = mockApi({ ...adminRoutes, ...on, 'GET /admin/penalties/people/telegram/2000001': { body: {
      person: { messenger: 'telegram', externalId: '2000001', name: 'Test Person', username: '', userId: null, chats: [] }, items: many, total: 60 } } })
    const { user } = renderApp('/admin/modules/penalties/people/telegram/2000001')
    await user.click(await screen.findByRole('button', { name: '2' }))
    await waitFor(() => expect(callsTo(calls, 'GET /admin/penalties/people/telegram/2000001').some((c) => c.query.get('offset') === '50')).toBe(true))
  })

  it('is in the menu only while the module is on', async () => {
    mockApi({ ...adminRoutes, ...on, 'GET /admin/penalties': { body: { items: [], total: 0 } } })
    renderApp('/admin')
    expect(await screen.findByRole('link', { name: uk.admin.nav.penalties })).toHaveAttribute('href', '/admin/modules/penalties')
  })
})

describe('PenaltyPage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('shows the evidence, per-chat states and an undelivered notice', async () => {
    const failed = { ...penalty().chats[0], id: 71, chatId: 3, title: 'Second yard', state: 'failed' as const, liftReason: 'refused:refused', error: 'user is an administrator' }
    const detail = { ...penalty({ chats: [penalty().chats[0], failed] }), evidence: { kind: 'text', text: 'you are all idiots', at: '2026-11-27T11:59:00Z', chatId: 2, messageId: '77' },
      notice: 'failed', audit: [] }
    mockApi({ ...adminRoutes, ...on, 'GET /admin/penalties/7': { body: detail } })
    renderApp('/admin/modules/penalties/7')
    expect(await screen.findByText('you are all idiots')).toBeInTheDocument()
    expect(screen.getByText('Second yard').parentElement!.textContent).toContain(uk.admin.penalties.state.failed)
    expect(screen.getByText('user is an administrator')).toBeInTheDocument()
    expect(screen.getByText(uk.admin.penalties.notice.failed)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Test Person' })).toHaveAttribute('href', '/admin/modules/penalties/people/telegram/2000001')
  })
})

describe('PenaltyPersonPage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('shows an unregistered person with where they were seen', async () => {
    mockApi({ ...adminRoutes, ...on, 'GET /admin/penalties/people/telegram/2000001': { body: {
      person: { messenger: 'telegram', externalId: '2000001', name: 'Test Person', username: 'tester', userId: null,
        chats: [{ chatId: 2, title: 'Our yard', lastSeenAt: '2026-11-27T12:00:00Z' }] },
      items: [penalty()] } } })
    renderApp('/admin/modules/penalties/people/telegram/2000001')
    expect(await screen.findByRole('heading', { name: 'Test Person' })).toBeInTheDocument()
    expect(screen.getByText(uk.admin.penalties.person.notRegistered)).toBeInTheDocument()
    expect(screen.getByText('@tester')).toBeInTheDocument()
  })

  it('lists appeals with the open count', async () => {
    const appeal = (id: number, state: 'open' | 'rejected') => ({ appeal: { id, via: 'telegram', state, text: `Appeal ${id}`, answer: '',
      createdAt: '2026-11-27T13:00:00Z', decidedAt: null, decidedBy: null, delivery: '' }, penalty: penalty({ id: 10 + id }) })
    const { calls } = mockApi({ ...adminRoutes, ...on, 'GET /admin/penalties': { body: { items: [], total: 0 } },
      'GET /admin/penalties/appeals': { body: { items: [appeal(1, 'open'), appeal(2, 'rejected')], total: 2, open: 1 } } })
    const { user } = renderApp('/admin/modules/penalties')
    const tab = await screen.findByRole('tab', { name: new RegExp(uk.admin.penalties.tabs.appeals) })
    await waitFor(() => expect(tab.textContent).toContain('1'))
    // The badge asks for one row only: it needs the count, not the list.
    expect(callsTo(calls, 'GET /admin/penalties/appeals').every((c) => c.query.get('limit') === '1')).toBe(true)
    await user.click(tab)
    expect(await screen.findByText('Appeal 1')).toBeInTheDocument()
    expect(screen.getByText(uk.admin.penalties.appeal.state.open)).toBeInTheDocument()
    expect(screen.getByText(uk.admin.penalties.appeal.state.rejected)).toBeInTheDocument()
    expect(screen.getAllByRole('link', { name: uk.admin.penalties.kind.mute })[0]).toHaveAttribute('href', '/admin/modules/penalties/11')
  })

  it('says when there are no appeals', async () => {
    mockApi({ ...adminRoutes, ...on, 'GET /admin/penalties/appeals': { body: { items: [], total: 0, open: 0 } } })
    renderApp('/admin/modules/penalties?tab=appeals')
    expect(await screen.findByText(uk.admin.penalties.appeals.empty)).toBeInTheDocument()
  })

  it('sends appeals to chosen labels', async () => {
    const { calls } = mockApi({ ...adminRoutes, ...on,
      'GET /admin/penalties/settings': { body: settings },
      'GET /admin/labels': { body: [{ id: 4, name: 'Admins chat', description: '', targets: [{ type: 'chat', id: 2 }], users: [], usedByApplications: false }] },
      'PUT /admin/penalties/settings': (req) => ((req.body as { appealLabelIds: number[] }).appealLabelIds.length === 0
        ? { status: 422, body: { error: { code: 'validation', fields: { appealLabelIds: 'required' } } } }
        : { body: req.body }) })
    const { user } = renderApp('/admin/modules/penalties?tab=settings')
    await user.click(await screen.findByRole('radio', { name: uk.admin.penalties.settings.appealsLabels }))
    await user.click(screen.getByRole('button', { name: uk.admin.penalties.settings.save }))
    expect(await screen.findByText(uk.admin.penalties.settings.appealLabelsRequired)).toBeInTheDocument()
    await user.click(screen.getByRole('combobox', { name: uk.admin.penalties.settings.appealLabels }))
    await user.click(await screen.findByRole('option', { name: 'Admins chat' }))
    await user.click(screen.getByRole('button', { name: uk.admin.penalties.settings.save }))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/penalties/settings')).toHaveLength(2))
    expect(callsTo(calls, 'PUT /admin/penalties/settings')[1].body).toEqual({ ...settings, appealsTo: 'labels', appealLabelIds: [4] })
  })
})
