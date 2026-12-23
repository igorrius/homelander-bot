import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { PersonChat, RulePage } from '../../api/penalties'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi, type Route } from '../../test/api'
import { adminRoutes, feedModule, penaltiesModule, penalty } from '../../test/fixtures'
import { renderApp } from '../../test/render'

const on = { 'GET /admin/modules': { body: [feedModule(), penaltiesModule({ enabled: true })] } }
const settings = { notifyPerson: true, quickDurations: ['1h', '1d', '7d'] }
const chats: PersonChat[] = [
  { chatId: 2, title: 'Our yard', kind: 'supergroup', seen: true, disabledReason: '' },
  { chatId: 3, title: 'Parking', kind: 'supergroup', seen: false, disabledReason: '' },
  { chatId: 4, title: 'Old group', kind: 'group', seen: false, disabledReason: 'needs_supergroup' },
]
const yardRules: RulePage = { pageId: 5, edition: 2, title: 'Правила будинку', chatIds: [2], items: [
  { anchor: '3', text: '3. Повага', level: 2, kind: 'heading' }, { anchor: '3.1', text: 'Без образ', level: 2, kind: 'item' }] }
const parkingRules: RulePage = { pageId: 6, edition: 1, title: 'Правила паркінгу', chatIds: [3], items: [
  { anchor: '1', text: 'Ставити рівно', level: 1, kind: 'item' }] }
const person = {
  person: { messenger: 'telegram', externalId: '2000001', name: 'Test Person', username: 'tester', userId: null,
    chats: [{ chatId: 2, title: 'Our yard', lastSeenAt: '2026-11-27T12:00:00Z' }] },
  items: [], total: 0,
}

function routes(over: Record<string, Route> = {}): Record<string, Route> {
  return {
    ...adminRoutes, ...on,
    'GET /admin/penalties/settings': { body: settings },
    'GET /admin/penalties/people/telegram/2000001': { body: person },
    'GET /admin/penalties/people/telegram/2000001/chats': (req) => ({
      body: { items: req.query.get('kind') === 'warning' ? chats.map((c) => ({ ...c, disabledReason: '' })) : chats } }),
    'GET /admin/penalties/rules': (req) => {
      const ids = req.query.getAll('chatId')
      // No chats: the community's default rules page.
      if (ids.length === 0) return { body: { pages: [{ ...yardRules, chatIds: [] }] } }
      return { body: { pages: [ids.includes('2') && yardRules, ids.includes('3') && parkingRules].filter(Boolean) } }
    },
    'POST /admin/penalties/preview': (req) => {
      const b = req.body as { note: string }
      return { body: { notice: `Вам заборонено писати.\n${b.note}`, recent: { warnings: 2, mutes: 1 } } }
    },
    'GET /admin/penalties/people': { body: { items: [] } },
    ...over,
  }
}

const prefilled = '/admin/modules/penalties/new?messenger=telegram&externalId=2000001'

describe('PenaltyIssuePage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('prefills the person from the query and ticks chats where they were seen', async () => {
    mockApi(routes())
    renderApp(prefilled)
    expect(await screen.findByDisplayValue(/Test Person/)).toBeInTheDocument()
    const yard = await screen.findByRole('checkbox', { name: 'Our yard' })
    await waitFor(() => expect(yard).toBeChecked())
    expect(screen.getByRole('checkbox', { name: 'Parking' })).not.toBeChecked()
  })

  it('disables a chat that cannot take the penalty, with its reason', async () => {
    mockApi(routes())
    renderApp(prefilled)
    expect(await screen.findByRole('checkbox', { name: 'Old group' })).toBeDisabled()
    expect(screen.getByText(uk.admin.penalties.issue.disabled.needs_supergroup)).toBeInTheDocument()
  })

  it('hides the duration for warnings and kicks and warns about bans', async () => {
    mockApi(routes())
    const { user } = renderApp(prefilled)
    expect(await screen.findByText(uk.admin.penalties.issue.duration)).toBeInTheDocument()
    expect(screen.queryByText(uk.admin.penalties.issue.banWarning)).not.toBeInTheDocument()
    expect(screen.getByRole('checkbox', { name: uk.admin.penalties.issue.purge })).toBeInTheDocument()
    await user.click(screen.getByRole('radio', { name: uk.admin.penalties.kind.warning }))
    expect(screen.queryByText(uk.admin.penalties.issue.duration)).not.toBeInTheDocument()
    await user.click(screen.getByRole('radio', { name: uk.admin.penalties.kind.ban }))
    expect(screen.getByText(uk.admin.penalties.issue.banWarning)).toBeInTheDocument()
    // A ban deletes the last 48 hours anyway: nothing to choose.
    expect(screen.queryByRole('checkbox', { name: uk.admin.penalties.issue.purge })).not.toBeInTheDocument()
    expect(screen.getByText(uk.admin.penalties.issue.duration)).toBeInTheDocument()
  })

  it('groups the rule items by page when the chats have different rules', async () => {
    mockApi(routes())
    const { user } = renderApp(prefilled)
    await user.click(await screen.findByRole('checkbox', { name: 'Parking' }))
    await user.click(screen.getByRole('combobox', { name: uk.admin.penalties.issue.rule }))
    expect(await screen.findByText('Правила будинку')).toBeInTheDocument()
    expect(screen.getByText('Правила паркінгу')).toBeInTheDocument()
    expect(screen.getByRole('option', { name: /3\.1.*Без образ/ })).toBeInTheDocument()
  })

  it('offers the default rules before a person is chosen', async () => {
    mockApi(routes())
    const { user } = renderApp('/admin/modules/penalties/new')
    await user.click(await screen.findByRole('combobox', { name: uk.admin.penalties.issue.rule }))
    expect(await screen.findByRole('option', { name: /3\.1.*Без образ/ })).toBeInTheDocument()
  })

  it('disables the rule picker when the chats have no rules', async () => {
    mockApi(routes({ 'GET /admin/penalties/rules': { body: { pages: [] } } }))
    renderApp(prefilled)
    const rule = await screen.findByRole('combobox', { name: uk.admin.penalties.issue.rule })
    await waitFor(() => expect(rule).toBeDisabled())
    expect(screen.getByText(uk.admin.penalties.issue.noRules)).toBeInTheDocument()
  })

  it('shows the notice text from the server in the preview', async () => {
    mockApi(routes())
    const { user } = renderApp(prefilled)
    await user.type(await screen.findByRole('textbox', { name: uk.admin.penalties.issue.note }), 'образи')
    const preview = await screen.findByTestId('penalty-preview')
    await waitFor(() => expect(preview.textContent).toContain('образи'))
    expect(preview.textContent).toContain('Вам заборонено писати.')
    expect(preview.textContent).toContain(i18n.t('admin.penalties.issue.preview.recent', { warnings: 2, mutes: 1 }))
  })

  it('says in the preview that notices are off', async () => {
    mockApi(routes({ 'POST /admin/penalties/preview': { body: { notice: null, recent: { warnings: 0, mutes: 0 } } } }))
    renderApp(prefilled)
    expect(await screen.findByText(uk.admin.penalties.issue.preview.off)).toBeInTheDocument()
  })

  it('requires a chat', async () => {
    mockApi(routes({ 'GET /admin/penalties/people/telegram/2000001': { body: { ...person, person: { ...person.person, chats: [] } } },
      'GET /admin/penalties/people/telegram/2000001/chats': { body: { items: chats.map((c) => ({ ...c, seen: false })) } } }))
    renderApp(prefilled)
    expect(await screen.findByText(uk.admin.penalties.issue.chatsNone)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: uk.admin.penalties.issue.submit })).toBeDisabled()
  })

  it('issues the penalty and opens it', async () => {
    const { calls } = mockApi(routes({ 'POST /admin/penalties': { status: 201, body: penalty({ id: 41 }) },
      'GET /admin/penalties/41': { body: { ...penalty({ id: 41 }), evidence: null, notice: 'pending', noticeOff: false, audit: [] } } }))
    const { user } = renderApp(prefilled)
    await waitFor(async () => expect(await screen.findByRole('checkbox', { name: 'Our yard' })).toBeChecked())
    await user.click(screen.getByRole('combobox', { name: uk.admin.penalties.issue.rule }))
    await user.click(await screen.findByRole('option', { name: /3\.1/ }))
    await user.click(await screen.findByRole('option', { name: /3\. Повага/ }))
    await user.click(screen.getByRole('button', { name: uk.admin.penalties.issue.submit }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/penalties')).toHaveLength(1))
    expect(callsTo(calls, 'POST /admin/penalties')[0].body).toMatchObject({
      kind: 'mute', messenger: 'telegram', externalId: '2000001', name: 'Test Person', chatIds: [2], duration: '1h',
      rule: { pageId: 5, edition: 2, anchors: ['3', '3.1'] }, purgeHours: 0,
    })
    expect(await screen.findByRole('heading', { name: uk.admin.penalties.kind.mute })).toBeInTheDocument()
  })

  it('shows a rule error and refetches the rules', async () => {
    const { calls } = mockApi(routes({ 'POST /admin/penalties': { status: 422, body: { error: { code: 'validation', fields: { rule: 'invalid' } } } } }))
    const { user } = renderApp(prefilled)
    await waitFor(async () => expect(await screen.findByRole('checkbox', { name: 'Our yard' })).toBeChecked())
    await user.click(screen.getByRole('combobox', { name: uk.admin.penalties.issue.rule }))
    await user.click(await screen.findByRole('option', { name: /3\.1/ }))
    const before = callsTo(calls, 'GET /admin/penalties/rules').length
    await user.click(screen.getByRole('button', { name: uk.admin.penalties.issue.submit }))
    expect(await screen.findByText(uk.admin.penalties.issue.error.rule)).toBeInTheDocument()
    await waitFor(() => expect(callsTo(calls, 'GET /admin/penalties/rules').length).toBeGreaterThan(before))
  })

  it('finds a person by search', async () => {
    mockApi(routes({ 'GET /admin/penalties/people': (req) => ({ body: { items: req.query.get('q') === 'Те' ? [] : [
      { messenger: 'telegram', externalId: '2000001', name: 'Test Person', username: 'tester', userId: 9, house: 'Будинок 1', premise: '12', premiseType: 'apartment', chatIds: [2] }] } }) }))
    const { user } = renderApp('/admin/modules/penalties/new')
    await user.type(await screen.findByRole('combobox', { name: uk.admin.penalties.issue.person }), 'Test')
    const option = await screen.findByRole('option', { name: /Test Person/ })
    expect(within(option).getByText(/кв\. 12/)).toBeInTheDocument()
    await user.click(option)
    await waitFor(async () => expect(await screen.findByRole('checkbox', { name: 'Our yard' })).toBeChecked())
  })

  it('shows a refusal the form has no field for', async () => {
    mockApi(routes({ 'POST /admin/penalties': { status: 422, body: { error: { code: 'validation', fields: { rights: 'no_restrict' } } } } }))
    const { user } = renderApp(prefilled)
    await waitFor(async () => expect(await screen.findByRole('checkbox', { name: 'Our yard' })).toBeChecked())
    await user.click(screen.getByRole('button', { name: uk.admin.penalties.issue.submit }))
    expect(await screen.findByText(uk.admin.penalties.issue.error.other)).toBeInTheDocument()
  })

  it('does not keep the chats of the previous person while the next one loads', async () => {
    const other = { messenger: 'telegram', externalId: '2000002', name: 'Other Person', username: '', userId: null, house: '', premise: '', premiseType: '' as const, chatIds: [] }
    mockApi(routes({
      'GET /admin/penalties/people': { body: { items: [other] } },
      'GET /admin/penalties/people/telegram/2000002/chats': { delay: 2000, body: { items: chats.map((c) => ({ ...c, seen: false })) } },
    }))
    const { user } = renderApp(prefilled)
    await waitFor(async () => expect(await screen.findByRole('checkbox', { name: 'Our yard' })).toBeChecked())
    const field = screen.getByRole('combobox', { name: uk.admin.penalties.issue.person })
    await user.clear(field)
    await user.type(field, 'Other')
    await user.click(await screen.findByRole('option', { name: /Other Person/ }))
    expect(screen.queryByRole('checkbox', { name: 'Our yard' })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: uk.admin.penalties.issue.submit })).toBeDisabled()
  })

  it('shows a chat the bot cannot reach as disabled', async () => {
    mockApi(routes({ 'GET /admin/penalties/people/telegram/2000001/chats': { body: { items: [
      { chatId: 2, title: 'Our yard', kind: 'supergroup', seen: true, disabledReason: 'unreachable' }] } } }))
    renderApp(prefilled)
    expect(await screen.findByRole('checkbox', { name: 'Our yard' })).toBeDisabled()
    expect(screen.getByText(uk.admin.penalties.issue.disabled.unreachable)).toBeInTheDocument()
  })
})
