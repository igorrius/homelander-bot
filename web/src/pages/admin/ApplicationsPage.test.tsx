import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminRoutes, adminUser, statuses, userCard } from '../../test/fixtures'
import { renderApp } from '../../test/render'

const pending = adminUser({ status: 'pending_approval', hasTelegram: false })
const routes = {
  ...adminRoutes,
  'GET /admin/summary': { body: { pendingApplications: 1 } },
  'GET /admin/users': { body: { items: [pending], total: 1 } },
  'POST /admin/users/5/approve': { body: userCard({ status: 'awaiting_activation' }) },
  'POST /admin/users/5/reject': { body: userCard({ status: 'rejected' }) },
}

describe('ApplicationsPage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('lists pending applications', async () => {
    const { calls } = mockApi(routes)
    renderApp('/admin/applications')
    expect(await screen.findByRole('link', { name: 'Olena Test' })).toHaveAttribute('href', '/admin/users/5')
    expect(screen.getByText('+380500000002')).toBeInTheDocument()
    expect(screen.getByText(/House A/)).toBeInTheDocument()
    expect(callsTo(calls, 'GET /admin/users')[0].query.get('status')).toBe('pending_approval')
    // A list, not a table: the buttons stay visible on a phone.
    expect(screen.queryByRole('table')).toBeNull()
  })

  it('pages through many applications instead of showing only the first ones', async () => {
    const { calls } = mockApi({ ...routes, 'GET /admin/users': { body: { items: [pending], total: 120 } } })
    const { user } = renderApp('/admin/applications')
    const pages = await screen.findByTestId('applications-pages')
    await user.click(within(pages).getByRole('button', { name: '3' }))
    await waitFor(() => expect(callsTo(calls, 'GET /admin/users').at(-1)?.query.get('page')).toBe('3'))
    expect(callsTo(calls, 'GET /admin/users')[0].query.get('pageSize')).toBe('50')
  })

  it('opens the registration link from the header', async () => {
    mockApi(routes)
    const { user } = renderApp('/admin/applications')
    await user.click(await screen.findByRole('button', { name: uk.admin.invite.open }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByText('http://localhost/register')).toBeInTheDocument()
    expect(within(dialog).getByTitle(uk.qr.title)).toBeInTheDocument()
  })

  it('shows the claimed relation to the premise and changes it before approving', async () => {
    const { calls } = mockApi({ ...routes, 'PUT /admin/applications/residencies/11/status': { body: userCard({ status: 'pending_approval' }) } })
    const { user } = renderApp('/admin/applications')
    const chip = await screen.findByTestId('application-status')
    expect(chip).toHaveTextContent(statuses[0].names.uk ?? '')
    await user.click(chip)
    await user.click(await screen.findByRole('menuitem', { name: statuses[1].names.uk ?? '' }))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/applications/residencies/11/status')[0]?.body).toEqual({ statusId: statuses[1].id }))
  })

  it('approves an application', async () => {
    const { calls } = mockApi(routes)
    const { user } = renderApp('/admin/applications')
    await user.click(await screen.findByRole('button', { name: uk.admin.applications.approve }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/users/5/approve')).toHaveLength(1))
    await waitFor(() => expect(callsTo(calls, 'GET /admin/summary').length).toBeGreaterThanOrEqual(2))
  })

  it('rejects after confirmation', async () => {
    const { calls } = mockApi(routes)
    const { user } = renderApp('/admin/applications')
    await user.click(await screen.findByRole('button', { name: uk.admin.applications.reject }))
    await user.click(await screen.findByRole('button', { name: uk.common.cancel }))
    expect(callsTo(calls, 'POST /admin/users/5/reject')).toHaveLength(0)
    await user.click(screen.getByRole('button', { name: uk.admin.applications.reject }))
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/users/5/reject')).toHaveLength(1))
    expect(callsTo(calls, 'POST /admin/users/5/reject')[0].body).toBeNull()
  })

  it('rejects with a reason for the person', async () => {
    const { calls } = mockApi(routes)
    const { user } = renderApp('/admin/applications')
    await user.click(await screen.findByRole('button', { name: uk.admin.applications.reject }))
    await user.type(await screen.findByLabelText(uk.admin.applications.rejectReason), '  Send a document  ')
    await user.click(screen.getByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/users/5/reject')[0]?.body).toEqual({ reason: 'Send a document' }))
  })

  it('shows an earlier rejection and the note the person wrote', async () => {
    const again = adminUser({ status: 'pending_approval', rejectedAt: '2026-12-01T10:00:00Z', applicationNote: 'The flat changed owner' })
    mockApi({ ...routes, 'GET /admin/users': { body: { items: [again], total: 1 } } })
    renderApp('/admin/applications')
    expect(await screen.findByTestId('rejected-before')).toHaveTextContent('Раніше відхилено')
    expect(screen.getByTestId('application-note')).toHaveTextContent('The flat changed owner')
  })

  it('explains in the dialog when the registration link cannot be loaded', async () => {
    mockApi({ ...routes, 'GET /site': { status: 500, body: { error: { code: 'internal' } } } })
    const { user } = renderApp('/admin/applications')
    await user.click(await screen.findByRole('button', { name: uk.admin.invite.open }))
    const dialog = await screen.findByRole('dialog')
    expect(await within(dialog).findByText(uk.errors.internal)).toBeInTheDocument()
  })

  it('approves the selected applications at once', async () => {
    const other = adminUser({ id: 6, firstName: 'Petro', status: 'pending_approval', listHint: 'auto', movedOutAt: '2026-11-01T10:00:00Z' })
    const { calls } = mockApi({
      ...routes,
      'GET /admin/users': { body: { items: [pending, other], total: 2 } },
      'POST /admin/applications/approve': { body: { approved: 2, failed: [] } },
    })
    const { user } = renderApp('/admin/applications')
    expect(await screen.findByText(uk.admin.applications.listHint.auto)).toBeInTheDocument()
    expect(screen.getByTestId('returning')).toHaveTextContent('Повертається')
    await user.click(screen.getByLabelText(uk.admin.applications.selectAll))
    await user.click(screen.getByRole('button', { name: /Схвалити вибрані \(2\)/ }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/applications/approve')[0]?.body).toEqual({ ids: [5, 6] }))
    expect(await screen.findByText('Схвалено заявок: 2.')).toBeInTheDocument()
  })

  it('changes the cap on waiting applications, the hours to send the form and the days rejected data is kept', async () => {
    const { calls } = mockApi({
      ...routes,
      'GET /admin/applications/settings': { body: { pendingCap: 200, minPendingCap: 10, maxPendingCap: 100000, joinFormHours: 1, maxJoinFormHours: 72,
        rejectedEraseDays: 30, maxRejectedEraseDays: 365 } },
      'PUT /admin/applications/settings': { body: { pendingCap: 1500, minPendingCap: 10, maxPendingCap: 100000, joinFormHours: 2, maxJoinFormHours: 72,
        rejectedEraseDays: 0, maxRejectedEraseDays: 365 } },
    })
    const { user } = renderApp('/admin/applications')
    await user.click(await screen.findByRole('button', { name: uk.admin.applications.settings.open }))
    const input = await screen.findByLabelText(uk.admin.applications.settings.pendingCap)
    expect(input).toHaveValue('200')
    await user.clear(input)
    await user.type(input, '1500')
    const hours = screen.getByLabelText(uk.admin.applications.settings.joinFormHours)
    expect(hours).toHaveValue('1')
    await user.clear(hours)
    await user.type(hours, '2')
    const days = screen.getByLabelText(uk.admin.applications.settings.rejectedEraseDays)
    expect(days).toHaveValue('30')
    await user.clear(days)
    await user.type(days, '0')
    await user.click(screen.getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/applications/settings')[0]?.body).toEqual({ pendingCap: 1500, joinFormHours: 2, rejectedEraseDays: 0 }))
  })

  it('shows the empty state', async () => {
    mockApi(adminRoutes)
    renderApp('/admin/applications')
    expect(await screen.findByText(uk.admin.applications.empty)).toBeInTheDocument()
  })

  it('shows group join requests with their stage and lets one in', async () => {
    const join = {
      id: 7, chatId: 1, chatTitle: 'House group', name: 'Olena Popova', username: 'olena', requestedAt: '2026-12-12T08:59:00Z',
      formShownAt: '2026-12-12T08:59:00Z', formOpenedAt: '2026-12-12T09:00:00Z', stage: 'form_opened', user: null,
    }
    const { calls } = mockApi({
      ...routes,
      'GET /admin/chats/join-requests': { body: { items: [join] } },
      'POST /admin/chats/join-requests/7/approve': { status: 204 },
    })
    const { user } = renderApp('/admin/applications')
    await user.click(await screen.findByRole('tab', { name: new RegExp(uk.admin.joinRequests.tab) }))
    expect(await screen.findByText('Olena Popova')).toBeInTheDocument()
    expect(screen.getByText(uk.admin.joinRequests.stage.form_opened)).toBeInTheDocument()
    expect(screen.getByText(uk.admin.joinRequests.stageHint.form_opened)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: uk.admin.joinRequests.approve }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/chats/join-requests/7/approve')).toHaveLength(1))
  })
})
