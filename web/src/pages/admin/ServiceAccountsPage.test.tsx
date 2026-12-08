import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { ServiceAccount, ServiceAccountsView } from '../../api/serviceAccounts'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminRoutes } from '../../test/fixtures'
import { currentLocation, renderApp } from '../../test/render'

const meter: ServiceAccount = {
  id: 4, name: 'Лічильник у щитовій', note: '', scopes: ['hook:power.meter'], tokenPrefix: 'hl_svc_AbCdE', createdBy: { id: 1, name: 'Адмін' },
  createdAt: '2026-12-04T10:00:00Z', expiresAt: null, lastUsedAt: null, revokedAt: null, active: true,
}

function view(accounts: ServiceAccount[] = [meter]): ServiceAccountsView {
  return {
    accounts,
    hooks: [{ module: 'power', moduleName: { uk: 'Світло' }, hook: 'meter', scope: 'hook:power.meter', schema: { on: 'bool' } }],
    keys: [{ key: 'board', visibility: 'admins', scope: 'read:board' }],
    topics: [{ topic: 'power.state', module: 'power', moduleName: { uk: 'Світло' }, scope: 'topic:power.state' }],
    hooksPath: '/api/v1/hooks/',
    openapiPath: '/api/v1/hooks/openapi.json',
    extPath: '/api/v1/ext/',
  }
}

describe('ServiceAccountsPage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('lists service accounts with what they may call', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/service-accounts': { body: view() } })
    renderApp('/admin/service-accounts')
    expect(await screen.findByText('Лічильник у щитовій')).toBeInTheDocument()
    expect(screen.getByText('Світло › meter')).toBeInTheDocument()
    expect(screen.getByText('hl_svc_AbCdE…')).toBeInTheDocument()
    expect(screen.getByText(uk.admin.services.active)).toBeInTheDocument()
  })

  it('sends the old address under Modules to the new one', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/service-accounts': { body: view() } })
    renderApp('/admin/modules/service-accounts')
    expect(await screen.findByText('Лічильник у щитовій')).toBeInTheDocument()
    expect(currentLocation()).toBe('/admin/service-accounts')
  })

  it('creates one and shows its token once, with how to call the webhook', async () => {
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/service-accounts': { body: view([]) },
      'POST /admin/service-accounts': { status: 201, body: { account: meter, token: 'hl_svc_AbCdEfGh' } },
    })
    const { user } = renderApp('/admin/service-accounts')
    await user.click(await screen.findByRole('button', { name: uk.admin.services.add }))
    await user.type(await screen.findByLabelText(uk.admin.services.name, { exact: false }), 'Лічильник у щитовій')
    await user.click(screen.getByLabelText('Світло › meter'))
    await user.click(screen.getByLabelText('Світло › power.state'))
    await user.click(screen.getByRole('button', { name: uk.admin.services.create }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/service-accounts')[0]?.body).toEqual(
      { name: 'Лічильник у щитовій', note: '', scopes: ['hook:power.meter', 'topic:power.state'], expiresAt: null }))
    expect(await screen.findByTestId('service-token')).toHaveTextContent('hl_svc_AbCdEfGh')
    expect(screen.getByText(/\/api\/v1\/hooks\/power\/meter/)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: uk.admin.services.copyGuide }))
    const guide = await navigator.clipboard.readText()
    expect(guide).toContain('Authorization: Bearer hl_svc_AbCdEfGh')
    expect(guide).toContain('/api/v1/hooks/openapi.json')
    expect(guide).toContain(`POST ${window.location.origin}/api/v1/hooks/power/meter`)
    expect(guide).toContain('- `on`: bool')
  })

  it('copies instructions for an existing account with the module\'s example and a token placeholder', async () => {
    const v = view()
    v.hooks[0] = { ...v.hooks[0], description: { uk: 'Стан вводу' }, example: { on: false } }
    mockApi({ ...adminRoutes, 'GET /admin/service-accounts': { body: v } })
    const { user } = renderApp('/admin/service-accounts')
    const row = (await screen.findByText('Лічильник у щитовій')).closest('tr')!
    await user.click(within(row).getByRole('button', { name: uk.admin.services.copyGuide }))
    const guide = await navigator.clipboard.readText()
    expect(guide).toContain(uk.admin.services.guide.tokenPlaceholder)
    expect(guide).toContain('Стан вводу')
    expect(guide).toContain('"on": false')
  })

  it('reissues the token only after a confirmation and shows the new one once', async () => {
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/service-accounts': { body: view() },
      'POST /admin/service-accounts/4/token': { body: { account: meter, token: 'hl_svc_NewNewNew' } },
    })
    const { user } = renderApp('/admin/service-accounts')
    const row = (await screen.findByText('Лічильник у щитовій')).closest('tr')!
    await user.click(within(row).getByRole('button', { name: uk.admin.services.rotate }))
    expect(callsTo(calls, 'POST /admin/service-accounts/4/token')).toHaveLength(0)
    const dialog = await screen.findByRole('dialog')
    expect(dialog).toHaveTextContent('Лічильник у щитовій')
    await user.click(within(dialog).getByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/service-accounts/4/token')).toHaveLength(1))
    expect(await screen.findByTestId('service-token')).toHaveTextContent('hl_svc_NewNewNew')
  })

  it('shows what an account writes apart from what it reads', async () => {
    const both = { ...meter, scopes: ['hook:power.meter', 'read:board'] }
    mockApi({ ...adminRoutes, 'GET /admin/service-accounts': { body: view([both]) } })
    renderApp('/admin/service-accounts')
    const row = (await screen.findByText('Лічильник у щитовій')).closest('tr')!
    expect(row).toHaveTextContent(`${uk.admin.services.writes}: Світло › meter`)
    expect(row).toHaveTextContent(`${uk.admin.services.reads}: board`)
  })

  it('keeps the write section when no module takes data, saying how to get one', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/service-accounts': { body: { ...view([]), hooks: [], topics: [] } } })
    const { user } = renderApp('/admin/service-accounts')
    await user.click(await screen.findByRole('button', { name: uk.admin.services.add }))
    const write = await screen.findByTestId('services-write')
    expect(write).toHaveTextContent(uk.admin.services.write)
    expect(write).toHaveTextContent(uk.admin.services.noHooks)
    expect(within(write).getByRole('link', { name: uk.admin.modules.title })).toHaveAttribute('href', '/admin/modules')
  })

  it('opens the form with a webhook ticked when coming from a module', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/service-accounts': { body: view([]) } })
    renderApp('/admin/service-accounts?new=hook%3Apower.meter')
    expect(await screen.findByLabelText('Світло › meter')).toBeChecked()
    expect(screen.getByLabelText('Світло › power.state')).not.toBeChecked()
  })

  it('revokes a token after a confirmation', async () => {
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/service-accounts': { body: view() },
      'DELETE /admin/service-accounts/4': { status: 204 },
    })
    const { user } = renderApp('/admin/service-accounts')
    const row = (await screen.findByText('Лічильник у щитовій')).closest('tr')!
    await user.click(within(row).getByRole('button', { name: uk.admin.services.revoke }))
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'DELETE /admin/service-accounts/4')).toHaveLength(1))
  })
})
