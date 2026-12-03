import { screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { i18n } from '../../../i18n'
import uk from '../../../locales/uk.json'
import { callsTo, mockApi } from '../../../test/api'
import { adminRoutes, residentRoutes } from '../../../test/fixtures'
import { renderApp } from '../../../test/render'
import { project } from '../../../test/projects'

const projectsModule = { code: 'projects', nav: [{ key: 'projects', path: '/my/projects', labelKey: 'cabinet.nav.projects', icon: 'project' }] }
const adminModule = { code: 'projects', nameKey: 'modules.projects.name', descriptionKey: 'modules.projects.description', enabled: true, defaultEnabled: true, updatedAt: null, updatedBy: null }
const files = (base: string) => Object.fromEntries((['svg', 'pdf', 'png', 'csv'] as const).map((f) => [`GET ${base}/report/${f}`, { body: f }]))

describe('The project report', () => {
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

  it('has a Report tab in the admin panel: preview, level switch, PDF, PNG and CSV', async () => {
    const live = project({ report: { levels: ['open', 'closed'], formats: ['svg', 'pdf', 'png', 'csv'], post: true } })
    const { calls } = mockApi({
      ...adminRoutes, 'GET /admin/modules': { body: [adminModule] }, 'GET /admin/projects/5': { body: live },
      'GET /admin/projects/5/expenses': { body: { items: [], full: true } }, 'GET /admin/projects/5/contributions': { body: { items: [], total: 0 } },
      ...files('/admin/projects/5'),
    })
    const { user } = renderApp('/admin/modules/projects/5')
    await user.click(await screen.findByRole('tab', { name: uk.admin.projects.pageTabs.report }))
    expect((await screen.findByTestId('report-preview')).getAttribute('src')).toMatch(/^data:/)
    expect(callsTo(calls, 'GET /admin/projects/5/report/svg')[0].query.get('level')).toBe('open')
    await user.click(screen.getByText(uk.reports.level.closed))
    await waitFor(() => expect(callsTo(calls, 'GET /admin/projects/5/report/svg').some((c) => c.query.get('level') === 'closed')).toBe(true))
    expect(screen.getByText(uk.reports.project.closedHint)).toBeInTheDocument()
    for (const f of ['pdf', 'png', 'csv'] as const) {
      await user.click(screen.getByRole('button', { name: uk.reports.format[f] }))
      await waitFor(() => expect(callsTo(calls, `GET /admin/projects/5/report/${f}`)).toHaveLength(1))
      expect(callsTo(calls, `GET /admin/projects/5/report/${f}`)[0].query.get('level')).toBe('closed')
    }
    await waitFor(() => expect(saved).toEqual(['project-5-report-closed.pdf', 'project-5-report-closed.png', 'project-5-report-closed.csv']))
  })

  it('has no Report tab for a draft', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/modules': { body: [adminModule] }, 'GET /admin/projects/5': { body: project({ published: false, report: null }) },
      'GET /admin/projects/5/expenses': { body: { items: [], full: true } }, 'GET /admin/projects/5/contributions': { body: { items: [], total: 0 } } })
    renderApp('/admin/modules/projects/5')
    expect(await screen.findByTestId('project-admin-card')).toBeInTheDocument()
    expect(screen.queryByRole('tab', { name: uk.admin.projects.pageTabs.report })).not.toBeInTheDocument()
  })

  it('gives a resident the open PDF in the cabinet', async () => {
    const { calls } = mockApi({ ...residentRoutes, 'GET /modules': { body: [projectsModule] },
      'GET /projects/5': { body: project({ report: { levels: ['open'], formats: ['pdf'], post: false } }) }, ...files('/projects/5') })
    const { user } = renderApp('/my/projects/5')
    await user.click(await screen.findByRole('button', { name: uk.reports.button }))
    await waitFor(() => expect(saved).toEqual(['project-5-report-open.pdf']))
    const call = callsTo(calls, 'GET /projects/5/report/pdf')[0]
    expect(call.query.get('level')).toBe('open')
    expect(call.query.get('lang')).toBe('uk')
    expect(screen.queryByTestId('project-report-open')).not.toBeInTheDocument()
  })

  it('shows no button without a report', async () => {
    mockApi({ ...residentRoutes, 'GET /modules': { body: [projectsModule] }, 'GET /projects/5': { body: project() } })
    renderApp('/my/projects/5')
    expect(await screen.findByRole('heading', { name: 'Battery for the lights' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: uk.reports.button })).not.toBeInTheDocument()
  })

  it('gives the Money team both levels with PDF and CSV in the cabinet', async () => {
    const { calls } = mockApi({ ...residentRoutes, 'GET /modules': { body: [projectsModule] },
      'GET /projects/5': { body: project({ report: { levels: ['open', 'closed'], formats: ['svg', 'pdf', 'csv'], post: false } }) }, ...files('/projects/5') })
    const { user } = renderApp('/my/projects/5')
    await user.click(await screen.findByTestId('project-report-open'))
    const dialog = await screen.findByRole('dialog')
    expect(await within(dialog).findByTestId('report-preview')).toBeInTheDocument()
    expect(within(dialog).queryByRole('button', { name: uk.reports.format.png })).not.toBeInTheDocument()
    await user.click(within(dialog).getByText(uk.reports.level.closed))
    await user.click(within(dialog).getByRole('button', { name: uk.reports.format.csv }))
    await waitFor(() => expect(saved).toEqual(['project-5-report-closed.csv']))
    expect(callsTo(calls, 'GET /projects/5/report/csv')[0].query.get('level')).toBe('closed')
  })

  it('says the server is busy in words', async () => {
    mockApi({ ...residentRoutes, 'GET /modules': { body: [projectsModule] },
      'GET /projects/5': { body: project({ report: { levels: ['open'], formats: ['pdf'], post: false } }) },
      'GET /projects/5/report/pdf': { status: 503, body: { error: { code: 'report_busy' } } } })
    const { user } = renderApp('/my/projects/5')
    await user.click(await screen.findByRole('button', { name: uk.reports.button }))
    expect(await screen.findByTestId('report-error')).toHaveTextContent(uk.errors.report_busy)
  })
})
