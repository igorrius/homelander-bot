import { screen, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../i18n'
import uk from '../locales/uk.json'
import { callsTo, mockApi } from '../test/api'
import { residentRoutes } from '../test/fixtures'
import { renderApp, renderWithProviders } from '../test/render'
import { project } from '../test/projects'
import { PostToChats } from './PostToChats'
import userEvent from '@testing-library/user-event'
import type { ReactElement } from 'react'

const render = (ui: ReactElement) => ({ ...renderWithProviders(ui), user: userEvent.setup() })
const preview = (over: object = {}) => ({ labelIds: [3], places: [{ title: 'Двір' }, { title: 'Будинок 1 › Оголошення' }], people: 0, cards: 0, ...over })
const fill = (s: string, count: number) => s.replace('{{count}}', String(count))

describe('Post to chats', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('shows the chats it reaches, posts pinned and says how it went', async () => {
    const { calls } = mockApi({
      'GET /admin/reports/poll/7/post': { body: preview({ cards: 1 }) },
      'POST /admin/reports/poll/7/post': { body: { chats: 2, replaced: 1 } },
    })
    const { user } = render(<PostToChats base="/admin/reports/poll/7/post" />)
    await user.click(screen.getByRole('button', { name: uk.reports.post.button }))
    const dialog = await screen.findByRole('dialog')
    expect(await within(dialog).findByTestId('report-post-places')).toHaveTextContent('Двір')
    expect(within(dialog).getByText('Будинок 1 › Оголошення')).toBeInTheDocument()
    expect(within(dialog).getByText(fill(uk.reports.post.places, 2))).toBeInTheDocument()
    expect(within(dialog).getByText(fill(uk.reports.post.replaces, 1))).toBeInTheDocument()
    await user.click(within(dialog).getByRole('switch', { name: new RegExp(uk.reports.post.pin) }))
    await user.click(within(dialog).getByTestId('report-post-confirm'))
    expect(await within(dialog).findByTestId('report-post-result')).toHaveTextContent(fill(uk.reports.post.sent, 2))
    expect(within(dialog).getByTestId('report-post-result')).toHaveTextContent(fill(uk.reports.post.replacedN, 1))
    expect(callsTo(calls, 'POST /admin/reports/poll/7/post')[0].body).toEqual({ pin: true })
  })

  it('lets the admin pick the labels of a community report', async () => {
    const { calls } = mockApi({
      'GET /admin/labels': { body: [{ id: 3, name: 'мешканці', description: '', targets: [], users: [], usedByApplications: false }] },
      'GET /admin/reports/coverage/0/post': (req) => ({ body: req.query.get('labels') === '3' ? preview() : preview({ labelIds: [], places: [] }) }),
      'POST /admin/reports/coverage/0/post': { body: { chats: 2, replaced: 0 } },
    })
    const { user } = render(<PostToChats base="/admin/reports/coverage/0/post" pickLabels />)
    await user.click(screen.getByRole('button', { name: uk.reports.post.button }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByTestId('report-post-confirm')).toBeDisabled()
    await user.click(within(dialog).getByLabelText(uk.reports.post.labels, { selector: 'input' }))
    await user.click(await screen.findByRole('option', { name: 'мешканці' }))
    expect(await within(dialog).findByTestId('report-post-places')).toHaveTextContent('Двір')
    await user.click(within(dialog).getByTestId('report-post-confirm'))
    await within(dialog).findByTestId('report-post-result')
    expect(callsTo(calls, 'POST /admin/reports/coverage/0/post')[0].body).toEqual({ pin: false, labelIds: [3] })
  })

  it('says why it cannot post: no labels, no chats, a busy server', async () => {
    mockApi({ 'GET /a/post': { body: preview({ labelIds: [], places: [] }) } })
    const { user, unmount } = render(<PostToChats base="/a/post" />)
    await user.click(screen.getByRole('button', { name: uk.reports.post.button }))
    expect(await screen.findByTestId('report-post-refusal')).toHaveTextContent(uk.reports.post.noLabels)
    expect(screen.getByTestId('report-post-confirm')).toBeDisabled()
    unmount()

    mockApi({ 'GET /b/post': { body: preview({ places: [] }) } })
    const b = render(<PostToChats base="/b/post" />)
    await b.user.click(screen.getByRole('button', { name: uk.reports.post.button }))
    expect(await screen.findByTestId('report-post-refusal')).toHaveTextContent(uk.reports.post.noChats)
    b.unmount()

    // A label on people only, such as "admins": no chat, yet the card has somewhere to go.
    mockApi({ 'GET /p/post': { body: preview({ places: [], people: 2 }) } })
    const pp = render(<PostToChats base="/p/post" />)
    await pp.user.click(screen.getByRole('button', { name: uk.reports.post.button }))
    expect(await screen.findByTestId('report-post-people')).toHaveTextContent(fill(uk.reports.post.people, 2))
    expect(screen.queryByTestId('report-post-places')).not.toBeInTheDocument()
    expect(screen.queryByTestId('report-post-refusal')).not.toBeInTheDocument()
    expect(screen.getByTestId('report-post-confirm')).toBeEnabled()
    pp.unmount()

    mockApi({ 'GET /c/post': { body: preview() }, 'POST /c/post': { status: 503, body: { error: { code: 'report_busy' } } } })
    const c = render(<PostToChats base="/c/post" />)
    await c.user.click(screen.getByRole('button', { name: uk.reports.post.button }))
    await screen.findByTestId('report-post-places')
    await c.user.click(screen.getByTestId('report-post-confirm'))
    expect(await screen.findByTestId('report-post-error')).toHaveTextContent(uk.errors.report_busy)
  })

  it('is on the project report for the Project tick in the cabinet, not for the Money tick', async () => {
    const projectsModule = { code: 'projects', nav: [{ key: 'projects', path: '/my/projects', labelKey: 'cabinet.nav.projects', icon: 'project' }] }
    const svg = { 'GET /projects/5/report/svg': { body: '<svg/>' } }
    mockApi({ ...residentRoutes, 'GET /modules': { body: [projectsModule] }, ...svg, 'GET /projects/5/report/post': { body: preview() },
      'GET /projects/5': { body: project({ report: { levels: ['open', 'closed'], formats: ['svg', 'pdf', 'csv'], post: true } }) } })
    const { user, unmount } = renderApp('/my/projects/5')
    await user.click(await screen.findByTestId('project-report-open'))
    const dialog = await screen.findByRole('dialog')
    await user.click(await within(dialog).findByTestId('report-post'))
    expect(await screen.findByTestId('report-post-places')).toHaveTextContent('Двір')
    unmount()

    mockApi({ ...residentRoutes, 'GET /modules': { body: [projectsModule] }, ...svg,
      'GET /projects/5': { body: project({ report: { levels: ['open', 'closed'], formats: ['svg', 'pdf', 'csv'], post: false } }) } })
    const money = renderApp('/my/projects/5')
    await money.user.click(await screen.findByTestId('project-report-open'))
    const d2 = await screen.findByRole('dialog')
    expect(await within(d2).findByTestId('project-report')).toBeInTheDocument()
    expect(within(d2).queryByTestId('report-post')).not.toBeInTheDocument()
  })
})
