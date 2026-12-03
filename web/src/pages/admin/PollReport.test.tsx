import { screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminPoll, adminRoutes, feedModule, pollsModule } from '../../test/fixtures'
import { renderApp } from '../../test/render'

const routes = {
  ...adminRoutes,
  'GET /admin/modules': { body: [feedModule(), pollsModule()] },
  'GET /admin/polls/7': { body: adminPoll() },
  'GET /admin/polls/7/ballots': { body: { items: [], total: 0 } },
  'GET /admin/polls/7/report/svg': { body: '<svg/>' },
  'GET /admin/polls/7/report/pdf': { body: '%PDF' },
  'GET /admin/polls/7/report/png': { body: 'png' },
  'GET /admin/polls/7/report/csv': { body: 'csv' },
}

describe('The poll report in the admin panel', () => {
  const saved: string[] = []
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
    saved.length = 0
    URL.createObjectURL = vi.fn(() => 'blob:report')
    URL.revokeObjectURL = vi.fn()
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      saved.push(this.download)
    })
  })
  afterEach(() => vi.restoreAllMocks())

  it('previews the card, switches the level and downloads PDF, PNG and CSV', async () => {
    const { calls } = mockApi(routes)
    const { user } = renderApp('/admin/modules/polls/7')
    await user.click(await screen.findByRole('tab', { name: uk.admin.polls.page.tabs.report }))
    expect((await screen.findByTestId('report-preview')).getAttribute('src')).toMatch(/^data:/)
    expect(callsTo(calls, 'GET /admin/polls/7/report/svg')[0].query.get('level')).toBe('open')
    expect(callsTo(calls, 'GET /admin/polls/7/report/svg')[0].query.get('lang')).toBe('uk')
    expect(screen.getByText(uk.reports.level.openHint)).toBeInTheDocument()
    await user.click(screen.getByText(uk.reports.level.closed))
    await waitFor(() => expect(callsTo(calls, 'GET /admin/polls/7/report/svg').some((c) => c.query.get('level') === 'closed')).toBe(true))
    expect(screen.getByText(uk.reports.level.closedHint)).toBeInTheDocument()
    for (const f of ['pdf', 'png', 'csv'] as const) {
      await user.click(screen.getByRole('button', { name: uk.reports.format[f] }))
      await waitFor(() => expect(callsTo(calls, `GET /admin/polls/7/report/${f}`)).toHaveLength(1))
      expect(callsTo(calls, `GET /admin/polls/7/report/${f}`)[0].query.get('level')).toBe('closed')
    }
    await waitFor(() => expect(saved).toEqual(['poll-7-report-closed.pdf', 'poll-7-report-closed.png', 'poll-7-report-closed.csv']))
  })

  it('says the server is busy in words', async () => {
    mockApi({ ...routes, 'GET /admin/polls/7/report/pdf': { status: 503, body: { error: { code: 'report_busy' } } } })
    const { user } = renderApp('/admin/modules/polls/7?tab=report')
    await screen.findByTestId('report-preview')
    await user.click(screen.getByRole('button', { name: uk.reports.format.pdf }))
    expect(await screen.findByTestId('report-error')).toHaveTextContent(uk.errors.report_busy)
    expect(saved).toEqual([])
  })

  it('has no report tab for a cancelled poll', async () => {
    mockApi({ ...routes, 'GET /admin/polls/7': { body: adminPoll({ state: 'cancelled', cancelReason: 'x' }) } })
    renderApp('/admin/modules/polls/7')
    expect(await screen.findByRole('heading', { name: 'Cameras in the yard?' })).toBeInTheDocument()
    expect(screen.queryByRole('tab', { name: uk.admin.polls.page.tabs.report })).not.toBeInTheDocument()
  })
})
