import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminRoutes, chat, joinGuardModule, labels, penaltiesModule, yard } from '../../test/fixtures'
import { renderApp } from '../../test/render'
import { choose } from '../../test/select'

const routes = (chats = [chat(), yard]) => ({
  ...adminRoutes,
  'GET /admin/chats': { body: chats },
  'GET /admin/labels': { body: labels },
})

async function card(title: string) {
  return (await screen.findByText(title)).closest('[data-chat]') as HTMLElement
}

describe('ChatsPage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('lists new chats first and accepts one', async () => {
    const { calls } = mockApi({ ...routes(), 'POST /admin/chats/1/accept': { status: 204 } })
    const { user } = renderApp('/admin/chats')
    const cards = await screen.findAllByTestId('chat-card')
    expect(within(cards[0]).getByText('log')).toBeInTheDocument()
    expect(within(cards[0]).getByText(uk.admin.chats.state.new)).toBeInTheDocument()
    expect(screen.getByText(uk.admin.chats.newHint)).toBeInTheDocument()
    await user.click(within(cards[0]).getByRole('button', { name: uk.admin.chats.accept }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/chats/1/accept')).toHaveLength(1))
  })

  it('counts new chats on the Chats tab', async () => {
    mockApi({ ...routes(), 'GET /admin/summary': { body: { pendingApplications: 0, newChats: 2 } } })
    renderApp('/admin/chats')
    const badge = await screen.findByTestId('chats-new-count')
    expect(badge).toHaveTextContent('2')
    expect(screen.getByRole('tab', { name: new RegExp(uk.admin.chats.tabs.chats) })).toContainElement(badge)
  })

  it('leaves a chat after confirmation', async () => {
    const { calls } = mockApi({ ...routes(), 'POST /admin/chats/2/leave': { status: 204 } })
    const { user } = renderApp('/admin/chats')
    await user.click(within(await card('Our yard')).getByRole('button', { name: uk.admin.chats.leave }))
    expect(callsTo(calls, 'POST /admin/chats/2/leave')).toHaveLength(0)
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/chats/2/leave')).toHaveLength(1))
  })

  it('shows topics under their forum and renames an unnamed topic', async () => {
    const { calls } = mockApi({ ...routes(), 'PATCH /admin/topics/22': { status: 204 } })
    const { user } = renderApp('/admin/chats')
    const forum = await card('Our yard')
    expect(within(forum).getByText('Announcements')).toBeInTheDocument()
    const unnamed = within(forum).getByText(i18n.t('admin.chats.unnamedTopic', { id: '42' })).closest('[data-topic]') as HTMLElement
    await user.click(within(unnamed).getByRole('button', { name: uk.admin.chats.rename }))
    const input = await screen.findByLabelText(uk.admin.chats.topicTitle)
    await user.type(input, 'Parking')
    await user.click(screen.getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'PATCH /admin/topics/22')[0]?.body).toEqual({ title: 'Parking' }))
  })

  it('edits labels and creates a label', async () => {
    const created = { id: 3, name: 'gate', description: '', targets: [], users: [], usedByApplications: false }
    const { calls } = mockApi({ ...routes(), 'PUT /admin/chats/1/labels': { status: 204 }, 'POST /admin/labels': { status: 201, body: created } })
    const { user } = renderApp('/admin/chats')
    await user.click(within(await card('log')).getByRole('button', { name: uk.admin.chats.editLabels }))
    await choose(user, uk.admin.labels.title, 'journal')
    await user.type(screen.getByLabelText(uk.admin.labels.newLabel), 'gate')
    await user.click(screen.getByRole('button', { name: uk.admin.labels.create }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/labels')[0]?.body).toEqual({ name: 'gate', description: '' }))
    await user.click(screen.getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/chats/1/labels')[0]?.body).toEqual({ labelIds: [2, 3] }))
  })

  it('shows the empty state', async () => {
    mockApi(routes([]))
    renderApp('/admin/chats')
    expect(await screen.findByText(uk.admin.chats.emptyTitle)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: uk.admin.chats.setupGuide })).toHaveAttribute('href', expect.stringContaining('telegram-bot-setup.md'))
  })

  it('warns when the bot cannot send', async () => {
    mockApi(routes([chat({ state: 'accepted', canSend: false, botStatus: 'restricted' })]))
    renderApp('/admin/chats')
    expect(await screen.findByText(uk.admin.chats.cannotSend)).toBeInTheDocument()
  })

  it('warns about missing moderation rights while penalties are on', async () => {
    const weak = chat({ id: 3, title: 'Weak bot', kind: 'supergroup', state: 'accepted', botStatus: 'administrator', canRestrict: false, canDelete: true })
    mockApi({ ...routes([weak]), 'GET /admin/modules': { body: [penaltiesModule({ enabled: true })] } })
    renderApp('/admin/chats')
    expect(await screen.findByText(uk.admin.chats.noModerationRights)).toBeInTheDocument()
  })

  it('says nothing about moderation rights while penalties are off', async () => {
    const weak = chat({ id: 3, title: 'Weak bot', kind: 'supergroup', state: 'accepted', botStatus: 'administrator', canRestrict: false, canDelete: true })
    mockApi({ ...routes([weak]), 'GET /admin/modules': { body: [penaltiesModule()] } })
    renderApp('/admin/chats')
    await screen.findByText('Weak bot')
    expect(screen.queryByText(uk.admin.chats.noModerationRights)).not.toBeInTheDocument()
  })

  it('keeps left chats in a collapsed block with who added the bot', async () => {
    mockApi(routes([chat({ id: 9, title: 'Stranger group', state: 'left', addedBy: { externalId: '1000099', userId: null } })]))
    const { user } = renderApp('/admin/chats')
    const toggle = await screen.findByRole('button', { name: new RegExp(uk.admin.chats.leftChats) })
    expect(screen.queryByText('Stranger group')).not.toBeInTheDocument()
    await user.click(toggle)
    expect(await screen.findByText('Stranger group')).toBeInTheDocument()
    expect(screen.getByText(i18n.t('admin.chats.addedBy', { id: '1000099' }))).toBeInTheDocument()
    expect(screen.getByText(uk.admin.chats.leftWarning)).toBeInTheDocument()
  })

  it('reports a test send failure reason', async () => {
    mockApi({
      ...routes(),
      'POST /admin/chats/2/test': { status: 202, body: { outboxIds: [77] } },
      'GET /admin/outbox/77': { body: { state: 'failed', lastError: 'send permanent: not enough rights' } },
    })
    const { user } = renderApp('/admin/chats')
    const forum = await card('Our yard')
    await user.click(within(forum).getAllByRole('button', { name: uk.admin.chats.test })[0])
    expect(await within(forum).findByText(/not enough rights/)).toBeInTheDocument()
  })

  it('mutes an active chat with its switch', async () => {
    const { calls } = mockApi({ ...routes(), 'POST /admin/chats/2/mute': { status: 204 } })
    const { user } = renderApp('/admin/chats')
    const forum = await card('Our yard')
    const sw = within(forum).getByRole('switch', { name: i18n.t('admin.chats.writesHereIn', { title: 'Our yard' }) })
    expect(sw).toBeChecked()
    expect(within(forum).queryByText(uk.admin.chats.muted)).not.toBeInTheDocument()
    await user.click(sw)
    await waitFor(() => expect(callsTo(calls, 'POST /admin/chats/2/mute')).toHaveLength(1))
  })

  it('shows a muted chat and unmutes it', async () => {
    const { calls } = mockApi({ ...routes([chat(), { ...yard, muted: true }]), 'POST /admin/chats/2/unmute': { status: 204 } })
    const { user } = renderApp('/admin/chats')
    const forum = await card('Our yard')
    expect(within(forum).getByText(uk.admin.chats.muted)).toBeInTheDocument()
    expect(within(forum).getByText(uk.admin.chats.mutedHint)).toBeInTheDocument()
    expect(within(forum).queryByRole('button', { name: uk.admin.chats.test })).not.toBeInTheDocument()
    const sw = within(forum).getByRole('switch', { name: i18n.t('admin.chats.writesHereIn', { title: 'Our yard' }) })
    expect(sw).not.toBeChecked()
    await user.click(sw)
    await waitFor(() => expect(callsTo(calls, 'POST /admin/chats/2/unmute')).toHaveLength(1))
  })

  const joinGuardOn = { 'GET /admin/modules': { body: [joinGuardModule({ enabled: true })] } }

  it('names each switch after its chat', async () => {
    mockApi({ ...routes(), ...joinGuardOn })
    renderApp('/admin/chats')
    const forum = await card('Our yard')
    const [writes, joinForm] = within(forum).getAllByRole('switch')
    expect(writes).toHaveAccessibleName(i18n.t('admin.chats.writesHereIn', { title: 'Our yard' }))
    expect(joinForm).toHaveAccessibleName(i18n.t('admin.chats.joinFormIn', { title: 'Our yard' }))
  })

  it('turns the form for newcomers on (Guard Mode)', async () => {
    const { calls } = mockApi({ ...routes(), ...joinGuardOn, 'POST /admin/chats/2/join-form-on': { body: null } })
    const { user } = renderApp('/admin/chats')
    const forum = await card('Our yard')
    const toggle = within(forum).getByRole('switch', { name: i18n.t('admin.chats.joinFormIn', { title: 'Our yard' }) })
    expect(toggle).not.toBeChecked()
    await user.click(toggle)
    await waitFor(() => expect(callsTo(calls, 'POST /admin/chats/2/join-form-on')).toHaveLength(1))
  })

  it('hides the form for newcomers while the join requests module is off', async () => {
    mockApi({ ...routes(), 'GET /admin/modules': { body: [joinGuardModule()] } })
    renderApp('/admin/chats')
    const forum = await card('Our yard')
    expect(within(forum).getAllByRole('switch')).toHaveLength(1)
    expect(within(forum).queryByRole('switch', { name: i18n.t('admin.chats.joinFormIn', { title: 'Our yard' }) })).not.toBeInTheDocument()
  })

  it('keeps a form left on visible with the module off, so it can be turned off', async () => {
    mockApi({ ...routes([chat({ ...yard, joinForm: true })]), 'GET /admin/modules': { body: [joinGuardModule()] } })
    renderApp('/admin/chats')
    const forum = await card('Our yard')
    expect(within(forum).getByRole('switch', { name: i18n.t('admin.chats.joinFormIn', { title: 'Our yard' }) })).toBeChecked()
  })

  it('has no switch on a left chat', async () => {
    mockApi(routes([chat({ id: 3, title: 'gone', state: 'left', leftAt: '2026-11-28T10:00:00Z' }), yard]))
    const { user } = renderApp('/admin/chats')
    await card('Our yard')
    const toggle = screen.queryByRole('button', { name: new RegExp(uk.admin.chats.leftChats) })
    if (toggle) await user.click(toggle)
    const left = await card('gone')
    expect(within(left).queryByRole('switch')).not.toBeInTheDocument()
  })
})
