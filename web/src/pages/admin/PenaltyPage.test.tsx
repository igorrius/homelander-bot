import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { PenaltyDetail } from '../../api/penalties'
import { i18n } from '../../i18n'
import { formatDateTime } from '../../lib/format'
import uk from '../../locales/uk.json'
import { callsTo, mockApi, type Route } from '../../test/api'
import { adminRoutes, feedModule, penaltiesModule, penalty } from '../../test/fixtures'
import { renderApp } from '../../test/render'

const on = { 'GET /admin/modules': { body: [feedModule(), penaltiesModule({ enabled: true })] } }
const rule = { pageId: 5, edition: 2, anchor: '3.1', text: 'Без образ', title: 'Правила чату', url: 'https://example.com/p/rules?v=2#3.1',
  isCurrent: true, pageGone: false }
const detail = (over: Partial<PenaltyDetail> = {}): PenaltyDetail => ({ ...penalty(), evidence: null, notice: 'sent', noticeOff: false, audit: [], appeal: null, ...over })
const routes = (d: PenaltyDetail, over: Record<string, Route> = {}): Record<string, Route> => ({
  ...adminRoutes, ...on, 'GET /admin/penalties/7': { body: d },
  'GET /admin/penalties/settings': { body: { notifyPerson: true, quickDurations: ['1h', '1d', '7d'] } }, ...over,
})

describe('PenaltyPage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('shows the cited rule with its link', async () => {
    mockApi(routes(detail({ rule })))
    renderApp('/admin/modules/penalties/7')
    const link = await screen.findByRole('link', { name: /п\. 3\.1/ })
    expect(link).toHaveAttribute('href', rule.url)
    expect(screen.getByText('Без образ')).toBeInTheDocument()
    expect(screen.queryByText(uk.admin.penalties.rule.oldEdition)).not.toBeInTheDocument()
  })

  it('marks an old edition of the rules', async () => {
    mockApi(routes(detail({ rule: { ...rule, isCurrent: false } })))
    renderApp('/admin/modules/penalties/7')
    expect(await screen.findByText(uk.admin.penalties.rule.oldEdition)).toBeInTheDocument()
  })

  it('changes the end', async () => {
    const { calls } = mockApi(routes(detail(), { 'POST /admin/penalties/7/end': { body: penalty() } }))
    const { user } = renderApp('/admin/modules/penalties/7')
    await user.click(await screen.findByRole('button', { name: uk.admin.penalties.end.button }))
    const dialog = await screen.findByRole('dialog')
    await user.click(within(dialog).getByRole('radio', { name: '1 д' }))
    await user.type(within(dialog).getByRole('textbox', { name: uk.admin.penalties.end.reason }), 'знову')
    await user.click(within(dialog).getByRole('button', { name: uk.admin.penalties.end.save }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/penalties/7/end')).toHaveLength(1))
    expect(callsTo(calls, 'POST /admin/penalties/7/end')[0].body).toEqual({ duration: '1d', reason: 'знову' })
  })

  it('offers no end change for warnings or finished penalties', async () => {
    mockApi(routes(detail({ kind: 'warning', state: 'done' })))
    renderApp('/admin/modules/penalties/7')
    expect(await screen.findByRole('heading', { name: uk.admin.penalties.kind.warning })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: uk.admin.penalties.end.button })).not.toBeInTheDocument()
  })

  it('cancels a ban that waits for the admin', async () => {
    const waiting = detail({ kind: 'ban', state: 'pending', confirmBy: '2026-11-27T12:10:00Z',
      chats: [{ ...penalty().chats[0], state: 'pending' }] })
    const { calls } = mockApi(routes(waiting, { 'POST /admin/penalties/7/lift': { status: 204 } }))
    const { user } = renderApp('/admin/modules/penalties/7')
    expect(await screen.findByText(new RegExp(uk.admin.penalties.waitingBan.split('{{')[0].trim()))).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: uk.admin.penalties.cancelBan }))
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/penalties/7/lift')).toHaveLength(1))
  })

  it('says when notices were off', async () => {
    mockApi(routes(detail({ notice: '', noticeOff: true })))
    renderApp('/admin/modules/penalties/7')
    expect(await screen.findByText(uk.admin.penalties.notice.off)).toBeInTheDocument()
  })

  it('shows the current end after it was changed', async () => {
    const changed = detail({ endsAt: '2026-11-28T12:00:00Z', chats: [{ ...penalty().chats[0], endsAt: '2026-12-01T12:00:00Z' }] })
    mockApi(routes(changed))
    renderApp('/admin/modules/penalties/7')
    expect(await screen.findByText(formatDateTime('2026-12-01T12:00:00Z', 'uk'))).toBeInTheDocument()
  })

  it('rejects an appeal only with an answer', async () => {
    const appeal = { id: 3, via: 'telegram' as const, state: 'open' as const, text: 'It was a joke', answer: '',
      createdAt: '2026-11-27T13:00:00Z', decidedAt: null, decidedBy: null, delivery: '' as const }
    const { calls } = mockApi(routes(detail({ appeal }), { 'POST /admin/penalties/7/appeal': (req) => ({ body: { ...appeal, state: 'rejected', answer: (req.body as { answer: string }).answer } }) }))
    const { user } = renderApp('/admin/modules/penalties/7')
    expect(await screen.findByText('It was a joke')).toBeInTheDocument()
    const reject = screen.getByRole('button', { name: uk.admin.penalties.appeal.reject })
    expect(reject).toBeDisabled()
    await user.type(screen.getByRole('textbox', { name: new RegExp(uk.admin.penalties.appeal.answer) }), 'Rules are rules')
    await user.click(reject)
    await waitFor(() => expect(callsTo(calls, 'POST /admin/penalties/7/appeal')).toHaveLength(1))
    expect(callsTo(calls, 'POST /admin/penalties/7/appeal')[0].body).toEqual({ accept: false, answer: 'Rules are rules' })
  })

  it('accepts an appeal without an answer', async () => {
    const appeal = { id: 3, via: 'cabinet' as const, state: 'open' as const, text: 'It was a joke', answer: '',
      createdAt: '2026-11-27T13:00:00Z', decidedAt: null, decidedBy: null, delivery: '' as const }
    const { calls } = mockApi(routes(detail({ appeal }), { 'POST /admin/penalties/7/appeal': { body: { ...appeal, state: 'accepted' } } }))
    const { user } = renderApp('/admin/modules/penalties/7')
    await user.click(await screen.findByRole('button', { name: uk.admin.penalties.appeal.accept }))
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/penalties/7/appeal')).toHaveLength(1))
    expect(callsTo(calls, 'POST /admin/penalties/7/appeal')[0].body).toEqual({ accept: true, answer: '' })
    await waitFor(() => expect(callsTo(calls, 'GET /admin/penalties/7').length).toBeGreaterThan(1))
  })

  it('shows a decided appeal and the annulled badge', async () => {
    const appeal = { id: 3, via: 'cabinet' as const, state: 'accepted' as const, text: 'It was a joke', answer: 'Sorry',
      createdAt: '2026-11-27T13:00:00Z', decidedAt: '2026-11-27T14:00:00Z', decidedBy: { id: 1, name: 'Adam Admin' }, delivery: 'sent' as const }
    mockApi(routes(detail({ appeal, state: 'lifted', annulledAt: '2026-11-27T14:00:00Z' })))
    renderApp('/admin/modules/penalties/7')
    expect(await screen.findByText('Sorry')).toBeInTheDocument()
    expect(screen.getAllByText(uk.admin.penalties.annulled).length).toBeGreaterThan(0)
    expect(screen.getByText(uk.admin.penalties.appeal.state.accepted)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: uk.admin.penalties.appeal.accept })).not.toBeInTheDocument()
  })
})
