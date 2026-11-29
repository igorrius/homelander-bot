import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminRoutes, feedModule, penaltiesModule, penalty } from '../../test/fixtures'
import { renderApp } from '../../test/render'

const on = { 'GET /admin/modules': { body: [feedModule(), penaltiesModule({ enabled: true })] } }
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
      'GET /admin/penalties/settings': { body: { notifyPerson: true, quickDurations: ['1h', '1d', '7d'] } },
      'PUT /admin/penalties/settings': (req) => ({ body: req.body }) })
    const { user } = renderApp('/admin/modules/penalties?tab=settings')
    await user.click(await screen.findByRole('switch', { name: new RegExp(uk.admin.penalties.settings.notify) }))
    await user.click(screen.getByRole('button', { name: uk.admin.penalties.settings.save }))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/penalties/settings')).toHaveLength(1))
    expect(callsTo(calls, 'PUT /admin/penalties/settings')[0].body).toEqual({ notifyPerson: false, quickDurations: ['1h', '1d', '7d'] })
  })

  it('shows the server refusing forever as a quick duration', async () => {
    mockApi({ ...adminRoutes, ...on,
      'GET /admin/penalties/settings': { body: { notifyPerson: true, quickDurations: ['1h'] } },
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
})
