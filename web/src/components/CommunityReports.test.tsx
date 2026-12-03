import { screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { i18n } from '../i18n'
import uk from '../locales/uk.json'
import type { AdminModule } from '../api/types'
import type { CommunitySummary } from '../api/communityReports'
import { callsTo, mockApi } from '../test/api'
import { adminRoutes, residentRoutes } from '../test/fixtures'
import { currentLocation, renderApp } from '../test/render'

const propertyModule = (enabled = true): AdminModule => ({
  code: 'property', nameKey: 'modules.property.name', descriptionKey: 'modules.property.description', enabled,
  settings: {}, updatedAt: null, updatedBy: null,
} as unknown as AdminModule)

const files = (kind: string) => Object.fromEntries(['svg', 'pdf', 'png', 'csv'].map((f) => [`GET /admin/reports/${kind}/${f}`, { body: f === 'svg' ? '<svg/>' : f }]))
const admin = (property = true) => ({ ...adminRoutes, 'GET /admin/modules': { body: [propertyModule(property)] }, ...files('coverage'), ...files('register') })

const summary = (over: Partial<CommunitySummary> = {}): CommunitySummary => ({
  coverage: { apartments: true, premises: 219, covered: 15 },
  register: { premises: 295, verified: 6, pending: 4, none: 285 },
  ...over,
})

describe('The community reports', () => {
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

  it('has a Reports tab on the housing stock with both reports, the level switch and the files', async () => {
    const { calls } = mockApi(admin())
    const { user } = renderApp('/admin/stock/list')
    await user.click(await screen.findByRole('tab', { name: uk.admin.stock.reports }))
    await waitFor(() => expect(currentLocation()).toBe('/admin/stock/reports'))
    expect(await screen.findByTestId('coverage-report')).toBeInTheDocument()
    expect((await screen.findByTestId('report-preview')).getAttribute('src')).toMatch(/^data:/)
    expect(callsTo(calls, 'GET /admin/reports/coverage/svg')[0].query.get('level')).toBe('open')
    expect(screen.getByText(uk.reports.coverage.description)).toBeInTheDocument()
    await user.click(screen.getByText(uk.reports.level.closed))
    expect(await screen.findByText(uk.reports.coverage.closedHint)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: uk.reports.format.csv }))
    await waitFor(() => expect(saved).toEqual(['coverage-report-closed.csv']))
    expect(callsTo(calls, 'GET /admin/reports/coverage/csv')[0].query.get('level')).toBe('closed')

    await user.click(screen.getByRole('tab', { name: uk.reports.register.title }))
    expect(await screen.findByTestId('register-report')).toBeInTheDocument()
    expect(currentLocation()).toBe('/admin/stock/reports?report=register')
    await waitFor(() => expect(callsTo(calls, 'GET /admin/reports/register/svg')).toHaveLength(1))
    await user.click(screen.getByRole('button', { name: uk.reports.format.pdf }))
    await waitFor(() => expect(saved).toEqual(['coverage-report-closed.csv', 'register-report-open.pdf']))
  })

  it('has no register report while Property is off', async () => {
    const { calls } = mockApi(admin(false))
    renderApp('/admin/stock/reports?report=register')
    expect(await screen.findByTestId('coverage-report')).toBeInTheDocument()
    expect(screen.queryByRole('tab', { name: uk.reports.register.title })).not.toBeInTheDocument()
    expect(screen.queryByTestId('register-report')).not.toBeInTheDocument()
    expect(callsTo(calls, 'GET /admin/reports/register/svg')).toHaveLength(0)
  })

  it('has a Report tab on Property with the register report', async () => {
    const { calls } = mockApi(admin())
    const { user } = renderApp('/admin/property/export')
    await user.click(await screen.findByRole('tab', { name: uk.admin.property.report }))
    expect(await screen.findByTestId('register-report')).toBeInTheDocument()
    expect(currentLocation()).toBe('/admin/property/report')
    await waitFor(() => expect(callsTo(calls, 'GET /admin/reports/register/svg')).toHaveLength(1))
  })

  it('shows the counts on My home with each open PDF', async () => {
    const { calls } = mockApi({ ...residentRoutes, 'GET /reports': { body: summary() }, 'GET /reports/coverage/pdf': { body: '%PDF' },
      'GET /reports/register/pdf': { body: '%PDF' } })
    const { user } = renderApp('/my')
    const block = await screen.findByTestId('community-numbers')
    expect(block).toHaveTextContent(uk.cabinet.numbers.title)
    expect(screen.getByTestId('community-coverage')).toHaveTextContent(uk.cabinet.numbers.coverage)
    expect(screen.getByTestId('community-coverage')).toHaveTextContent('з 219 · 7%')
    expect(screen.getByTestId('community-register')).toHaveTextContent('Чекають перевірки: 4')
    await user.click(screen.getByRole('button', { name: uk.reports.register.button }))
    await waitFor(() => expect(saved).toEqual(['register-report-open.pdf']))
    expect(callsTo(calls, 'GET /reports/register/pdf')[0].query.get('lang')).toBe('uk')
    // Residents never get the admin's files.
    expect(calls.some((c) => c.path.startsWith('/admin/'))).toBe(false)
  })

  it('shows only coverage on My home while Property is off', async () => {
    mockApi({ ...residentRoutes, 'GET /reports': { body: summary({ register: null }) } })
    renderApp('/my')
    expect(await screen.findByTestId('community-coverage')).toBeInTheDocument()
    expect(screen.queryByTestId('community-register')).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: uk.reports.register.button })).not.toBeInTheDocument()
  })
})
