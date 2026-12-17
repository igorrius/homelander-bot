import { screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi, type MockRequest } from '../../test/api'
import { adminRoutes } from '../../test/fixtures'
import { renderApp } from '../../test/render'

const base = { targetName: '', targetNames: null, actorUserId: null, actorName: '', details: null, ip: '127.0.0.1' }
const entries = [
  { ...base, id: 2, at: '2026-11-21T09:00:00Z', action: 'user.approved', target: 'user:5', targetName: 'Olena Test', targetPath: '/admin/users/5', actorUserId: 1, actorName: 'Adam Admin' },
  { ...base, id: 1, at: '2026-11-21T08:00:00Z', action: 'module.x', target: 'house:1' },
]
const lastQuery = (calls: MockRequest[]) => callsTo(calls, 'GET /admin/audit').at(-1)!.query

describe('AuditPage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('lists entries with translated actions', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/audit': { body: { items: entries, total: 2 } } })
    renderApp('/admin/audit')
    expect(await screen.findByText(uk.audit.action.user.approved)).toBeInTheDocument()
    expect(screen.getByText('module.x')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Olena Test' })).toHaveAttribute('href', '/admin/users/5')
    expect(screen.getByRole('link', { name: 'Adam Admin' })).toHaveAttribute('href', '/admin/users/1')
    // Names are not unique: the user's number stays visible beside it.
    const row = screen.getByRole('link', { name: 'Olena Test' }).closest('tr')!
    expect(row.textContent).toContain('#5')
    expect(row.textContent).toContain('#1')
    // No name came with it: the raw target stays.
    expect(screen.getByText('house:1')).toBeInTheDocument()
  })

  it('marks actions done through MCP with the agent name', async () => {
    const viaMcp = [{ id: 7, at: '2026-11-27T10:00:00Z', action: 'data.created', target: 'data:house.address', targetName: '', targetNames: null,
      actorUserId: 1, actorName: 'Adam Admin', details: { via: 'mcp', client: 'Claude' }, ip: '' }]
    mockApi({ ...adminRoutes, 'GET /admin/audit': { body: { items: viaMcp, total: 1 } } })
    renderApp('/admin/audit')
    const link = await screen.findByRole('link', { name: 'Adam Admin' })
    expect(link.closest('td')!.textContent).toContain(i18n.t('admin.audit.viaMcp', { client: 'Claude' }))
  })

  it('names a module acting by itself', async () => {
    const byModule = [{ ...base, id: 8, at: '2026-11-29T10:00:00Z', action: 'penalty.expired', target: 'penalty:1', targetPath: '/admin/modules/penalties/1', actorService: 'penalties' }]
    mockApi({ ...adminRoutes, 'GET /admin/audit': { body: { items: byModule, total: 1 } } })
    renderApp('/admin/audit')
    expect(await screen.findByText(i18n.t('admin.audit.moduleActor', { name: uk.modules.penalties.name }))).toBeInTheDocument()
    expect(screen.getByText(uk.audit.action.penalty.expired)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'penalty:1' })).toHaveAttribute('href', '/admin/modules/penalties/1')
  })

  it('names houses and statuses with links', async () => {
    const named = [
      { ...base, id: 3, at: '2026-11-21T09:00:00Z', action: 'house.created', target: 'house:2', targetName: 'House B', targetPath: '/admin/houses/2' },
      { ...base, id: 4, at: '2026-11-21T09:00:00Z', action: 'status.updated', target: 'status:2', targetNames: { uk: 'Орендар', en: 'Tenant' }, targetPath: '/admin/statuses' },
    ]
    mockApi({ ...adminRoutes, 'GET /admin/audit': { body: { items: named, total: 2 } } })
    renderApp('/admin/audit')
    expect(await screen.findByRole('link', { name: 'House B' })).toHaveAttribute('href', '/admin/houses/2')
    expect(screen.getByRole('link', { name: 'Орендар' })).toHaveAttribute('href', '/admin/statuses')
  })

  it('names chats, topics and labels with links', async () => {
    const named = [
      { ...base, id: 5, at: '2026-11-21T09:00:00Z', action: 'chat.accepted', target: 'chat:3', targetName: 'Test chat', targetPath: '/admin/chats' },
      { ...base, id: 6, at: '2026-11-21T09:00:00Z', action: 'topic.renamed', target: 'topic:7', targetName: 'Test chat › Parking', targetPath: '/admin/chats' },
      { ...base, id: 7, at: '2026-11-21T09:00:00Z', action: 'label.created', target: 'label:2', targetName: 'news', targetPath: '/admin/chats/labels' },
    ]
    mockApi({ ...adminRoutes, 'GET /admin/audit': { body: { items: named, total: 3 } } })
    renderApp('/admin/audit')
    expect(await screen.findByRole('link', { name: 'Test chat' })).toHaveAttribute('href', '/admin/chats')
    expect(screen.getByRole('link', { name: 'Test chat › Parking' })).toHaveAttribute('href', '/admin/chats')
    expect(screen.getByRole('link', { name: 'news' })).toHaveAttribute('href', '/admin/chats/labels')
  })

  it('names modules and links modules and feed posts to their pages', async () => {
    const named = [
      { ...base, id: 8, at: '2026-11-21T09:00:00Z', action: 'module.disabled', target: 'module:feed', targetPath: '/admin/modules/feed' },
      { ...base, id: 9, at: '2026-11-21T09:00:00Z', action: 'feed.post_published', target: 'feed_post:12', targetPath: '/admin/modules/feed/posts/12' },
      { ...base, id: 10, at: '2026-11-21T09:00:00Z', action: 'feed.post_updated', target: 'feed_post:13', targetName: 'Water is off', targetPath: '/admin/modules/feed/posts/13' },
    ]
    mockApi({ ...adminRoutes, 'GET /admin/audit': { body: { items: named, total: 3 } } })
    renderApp('/admin/audit')
    expect(await screen.findByText(uk.audit.action.module.disabled)).toBeInTheDocument()
    expect(screen.getByText(uk.audit.action.feed.post_published)).toBeInTheDocument()
    expect(await screen.findByRole('link', { name: uk.modules.feed.name })).toHaveAttribute('href', '/admin/modules/feed')
    expect(screen.getByRole('link', { name: 'feed_post:12' })).toHaveAttribute('href', '/admin/modules/feed/posts/12')
    expect(screen.getByRole('link', { name: 'Water is off' })).toHaveAttribute('href', '/admin/modules/feed/posts/13')
  })

  it('names roles, questionnaires and modules an agent built, and marks deleted objects', async () => {
    const named = [
      { ...base, id: 11, at: '2026-12-17T19:19:00Z', action: 'role.updated', target: 'role:4', targetName: 'Board', targetPath: '/admin/roles/4' },
      { ...base, id: 12, at: '2026-12-17T19:18:00Z', action: 'role.deleted', target: 'role:6', targetName: 'Guards', targetGone: true },
      { ...base, id: 13, at: '2026-12-17T19:17:00Z', action: 'questionnaire.closed', target: 'questionnaire:9', targetGone: true },
      { ...base, id: 14, at: '2026-12-17T19:16:00Z', action: 'module.member_removed', target: 'user:5', actorService: 'k7-residents',
        actorServiceNames: { uk: 'Мешканці K7', en: 'K7 residents' } },
    ]
    mockApi({ ...adminRoutes, 'GET /admin/audit': { body: { items: named, total: 4 } } })
    renderApp('/admin/audit')
    expect(await screen.findByRole('link', { name: 'Board' })).toHaveAttribute('href', '/admin/roles/4')
    // A deleted object keeps the name it had, without a link; one the log kept no name for stays raw.
    expect(screen.getByText(`Guards ${uk.admin.audit.deleted}`)).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: /Guards/ })).toBeNull()
    expect(screen.getByText(`questionnaire:9 ${uk.admin.audit.deleted}`)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: i18n.t('admin.audit.moduleActor', { name: 'Мешканці K7' }) }))
      .toHaveAttribute('href', '/admin/modules/installed/k7-residents')
  })

  it('pages', async () => {
    const { calls } = mockApi({ ...adminRoutes, 'GET /admin/audit': { body: { items: entries, total: 60 } } })
    const { user } = renderApp('/admin/audit')
    await user.click(await screen.findByRole('button', { name: '2' }))
    await waitFor(() => expect(lastQuery(calls).get('page')).toBe('2'))
  })

  it('filters by user from the URL', async () => {
    const { calls } = mockApi({ ...adminRoutes, 'GET /admin/audit': { body: { items: entries, total: 2 } } })
    const { user } = renderApp('/admin/audit?userId=5')
    await waitFor(() => expect(lastQuery(calls).get('userId')).toBe('5'))
    await user.click(await screen.findByRole('button', { name: uk.admin.audit.clearFilter }))
    await waitFor(() => expect(lastQuery(calls).has('userId')).toBe(false))
  })
})
