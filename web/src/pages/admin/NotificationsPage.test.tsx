import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminRoutes, chat, labels, yard } from '../../test/fixtures'
import { renderApp } from '../../test/render'

type Route = { to: 'off' | 'admins' | 'labels'; labelIds: number[] }
const defaults: Record<string, Route> = {
  applications: { to: 'off', labelIds: [] },
  consent: { to: 'admins', labelIds: [] },
  modules: { to: 'admins', labelIds: [] },
  erasure: { to: 'admins', labelIds: [] },
}

const routes = (over: Record<string, Route> = {}) => ({
  ...adminRoutes,
  'GET /admin/chats': { body: [chat(), yard] },
  'GET /admin/labels': { body: [...labels, { id: 3, name: 'unused', description: '', targets: [{ type: 'chat', id: 1 }], users: [], usedByNotices: [] }] },
  'GET /admin/settings/notifications': { body: { routes: { ...defaults, ...over } } },
})

/** The radio of one kind's "who gets it" switch. */
const option = (kind: keyof typeof uk.admin.notifications.kinds, to: keyof typeof uk.admin.notifications.to) =>
  within(screen.getByRole('radiogroup', { name: uk.admin.notifications.kinds[kind].title })).getByRole('radio', { name: uk.admin.notifications.to[to] })

describe('NotificationsPage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('shows every kind of notice with its saved route', async () => {
    mockApi(routes())
    renderApp('/admin/notifications')
    for (const k of ['applications', 'consent', 'modules', 'erasure'] as const) {
      expect(await screen.findByText(uk.admin.notifications.kinds[k].title)).toBeInTheDocument()
    }
    expect(option('applications', 'off')).toBeChecked()
    expect(option('consent', 'admins')).toBeChecked()
    expect(screen.getByText(uk.admin.notifications.accessNote)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: uk.common.save })).toBeDisabled()
  })

  it('sends withdrawn consents to labels, saving only what changed', async () => {
    const { calls } = mockApi({
      ...routes(),
      'PUT /admin/settings/notifications': (req) => ({ body: { routes: { ...defaults, ...(req.body as { routes: object }).routes } } }),
    })
    const { user } = renderApp('/admin/notifications')
    await screen.findByText(uk.admin.notifications.kinds.consent.title)
    await user.click(option('consent', 'labels'))
    await user.click(await screen.findByRole('combobox', { name: uk.admin.notifications.labels }))
    await user.click(await screen.findByRole('option', { name: 'journal' }))
    await user.click(screen.getByRole('button', { name: uk.common.save }))
    await waitFor(() =>
      expect(callsTo(calls, 'PUT /admin/settings/notifications')[0]?.body).toEqual({ routes: { consent: { to: 'labels', labelIds: [2] } } }))
    expect(await screen.findByText(uk.common.saved)).toBeInTheDocument()
  })

  it('turns new applications off', async () => {
    const { calls } = mockApi({
      ...routes({ applications: { to: 'labels', labelIds: [2] } }),
      'PUT /admin/settings/notifications': (req) => ({ body: { routes: { ...defaults, ...(req.body as { routes: object }).routes } } }),
    })
    const { user } = renderApp('/admin/notifications')
    await screen.findByText(uk.admin.notifications.kinds.applications.title)
    await user.click(option('applications', 'off'))
    await user.click(screen.getByRole('button', { name: uk.common.save }))
    await waitFor(() =>
      expect(callsTo(calls, 'PUT /admin/settings/notifications')[0]?.body).toEqual({ routes: { applications: { to: 'off', labelIds: [2] } } }))
  })

  it('says a label route needs a label', async () => {
    mockApi({
      ...routes(),
      'PUT /admin/settings/notifications': { status: 422, body: { error: { code: 'validation', fields: { 'routes.modules': 'required' } } } },
    })
    const { user } = renderApp('/admin/notifications')
    await screen.findByText(uk.admin.notifications.kinds.modules.title)
    await user.click(option('modules', 'labels'))
    await user.click(screen.getByRole('button', { name: uk.common.save }))
    expect(await screen.findByText(uk.admin.notifications.labelsRequired)).toBeInTheDocument()
  })

  it('warns when the labels reach no chat', async () => {
    mockApi(routes({ consent: { to: 'labels', labelIds: [3] } }))
    renderApp('/admin/notifications')
    expect(await screen.findByText(uk.admin.notifications.noChat)).toBeInTheDocument()
  })

  it('is in the settings menu', async () => {
    mockApi(routes())
    renderApp('/admin/notifications')
    expect(await screen.findByRole('link', { name: new RegExp(uk.admin.nav.notifications) })).toHaveAttribute('href', '/admin/notifications')
  })

  it('offers no role or status labels and warns about one saved before', async () => {
    const board = { id: 4, name: 'Правління', description: '', targets: [{ type: 'user', id: 1 }], users: [], usedByNotices: ['applications'], roleId: 2 }
    const owners = { id: 5, name: 'Власник', description: '', targets: [], users: [], usedByNotices: [], statusId: 1 }
    mockApi({
      ...routes({ applications: { to: 'labels', labelIds: [4] } }),
      'GET /admin/labels': { body: [...labels, board, owners] },
    })
    const { user } = renderApp('/admin/notifications')
    expect(await screen.findByTestId('notice-kept-applications')).toHaveTextContent(uk.admin.notifications.kept)
    await user.click(option('consent', 'labels'))
    await user.click(screen.getByTestId('notice-labels-consent'))
    expect(await screen.findByRole('option', { name: 'journal' })).toBeInTheDocument()
    expect(screen.queryByRole('option', { name: 'Правління' })).toBeNull()
    expect(screen.queryByRole('option', { name: 'Власник' })).toBeNull()
  })
})
