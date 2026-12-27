import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { InstalledModule, InstalledModuleView } from '../../api/installedModules'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { admin, adminRoutes } from '../../test/fixtures'
import { renderApp } from '../../test/render'

function installed(over: Partial<InstalledModule> = {}): InstalledModule {
  return {
    code: 'power', version: '1.1.0', name: { uk: 'Світло', en: 'Power' }, description: { uk: 'Журнал відключень' }, enabled: true,
    shadow: true, shadowLabels: [], failures: 0, pausedAt: null, pauseReason: '', installedBy: null, installedAt: '2026-12-04T10:00:00Z',
    updatedAt: '2026-12-04T10:00:00Z', ...over,
  }
}

function view(over: Partial<InstalledModule> = {}): InstalledModuleView {
  return {
    module: installed(over),
    manifest: {
      code: 'power', version: '1.1.0', name: { uk: 'Світло' }, data: { own: ['power.*'] },
      settings: { fields: [
        { key: 'token', type: 'secret', label: { uk: 'Токен' } },
        { key: 'min', type: 'number', label: { uk: 'Мінімум' } },
        { key: 'to', type: 'destination', label: { uk: 'Куди писати' } },
      ] },
    },
    settings: { min: 5, to: 'chat:3' },
    secretsSet: ['token'],
    versions: [
      { version: '1.1.0', changes: { uk: 'Журнал коротких відключень' }, hash: 'b', installedBy: null, installedAt: '2026-12-04T10:00:00Z', current: true },
      { version: '1.0.0', hash: 'a', installedBy: null, installedAt: '2026-12-03T10:00:00Z', current: false },
    ],
    data: [{ key: 'power.state', kind: 'value', description: '', visibility: 'public', updatedAt: '2026-12-04T10:00:00Z' }],
    metrics: true,
  }
}

const chats = [{ id: 3, title: 'Будинок 1', state: 'accepted', topics: [{ id: 9, title: 'Світло', gone: false }] }]

describe('InstalledModulePage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('lists installed modules on the modules page with their state', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/installed-modules': { body: { items: [installed()] } } })
    renderApp('/admin/modules')
    const card = await screen.findByTestId('installed-power')
    expect(within(card).getByText('Світло')).toBeInTheDocument()
    expect(within(card).getByText(uk.admin.installed.shadow)).toBeInTheDocument()
    expect(within(card).getByRole('link', { name: uk.admin.modules.open })).toHaveAttribute('href', '/admin/modules/installed/power')
  })

  it('shows the event trace of this module in a tab', async () => {
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/installed-modules': { body: { items: [installed()] } },
      'GET /admin/installed-modules/power': { body: view() },
      'GET /admin/service-accounts': { body: { accounts: [], hooks: [], topics: [] } },
      'GET /admin/module-traces': { body: { items: [], more: false } },
    })
    const { user } = renderApp('/admin/modules/installed/power')
    await user.click(await screen.findByRole('tab', { name: uk.admin.trace.title }))
    expect(await screen.findByText(uk.admin.trace.empty)).toBeInTheDocument()
    expect(callsTo(calls, 'GET /admin/module-traces')[0].query.get('module')).toBe('power')
    // One module's page has nothing to choose a module from.
    expect(screen.queryByRole('combobox', { name: uk.admin.trace.module })).not.toBeInTheDocument()
    await user.click(screen.getByRole('switch', { name: uk.admin.trace.onlyFailed }))
    expect(await screen.findByText(uk.admin.trace.noFailed)).toBeInTheDocument()
    expect(callsTo(calls, 'GET /admin/module-traces').at(-1)?.query.get('failed')).toBe('1')
  })

  it('shows the webhooks of the module and the service accounts that may call them', async () => {
    mockApi({
      ...adminRoutes,
      'GET /admin/installed-modules/power': { body: view() },
      'GET /admin/service-accounts': { body: {
        accounts: [
          { id: 4, name: 'Лічильник', note: '', scopes: ['hook:power.meter'], tokenPrefix: 'hl_svc_A', createdBy: null, createdAt: '2026-12-04T10:00:00Z',
            expiresAt: null, lastUsedAt: null, revokedAt: null, active: true },
          { id: 5, name: 'Старий', note: '', scopes: ['hook:power.meter'], tokenPrefix: 'hl_svc_B', createdBy: null, createdAt: '2026-12-04T10:00:00Z',
            expiresAt: null, lastUsedAt: null, revokedAt: '2026-12-04T11:00:00Z', active: false },
        ],
        hooks: [{ module: 'power', moduleName: { uk: 'Світло' }, hook: 'meter', scope: 'hook:power.meter', schema: { on: 'bool' } }],
        keys: [], topics: [], hooksPath: '/api/v1/hooks/', extPath: '/api/v1/ext/',
      } },
    })
    const { user } = renderApp('/admin/modules/installed/power')
    await user.click(await screen.findByRole('tab', { name: uk.admin.installed.tabs.webhooks }))
    const card = await screen.findByTestId('webhook-meter')
    expect(card).toHaveTextContent('/api/v1/hooks/power/meter')
    expect(card).toHaveTextContent('on (bool)')
    expect(within(card).getByText('Лічильник')).toBeInTheDocument()
    expect(within(card).queryByText('Старий')).not.toBeInTheDocument()
    expect(within(card).getByRole('link', { name: uk.admin.installed.addAccount }))
      .toHaveAttribute('href', '/admin/service-accounts?new=hook%3Apower.meter')
  })

  it('has no webhooks tab for a module without webhooks', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/installed-modules/power': { body: view() },
      'GET /admin/service-accounts': { body: { accounts: [], hooks: [], keys: [], topics: [], hooksPath: '/api/v1/hooks/', extPath: '/api/v1/ext/' } } })
    renderApp('/admin/modules/installed/power')
    expect(await screen.findByRole('tab', { name: new RegExp(`^${uk.admin.installed.tabs.data}`) })).toBeInTheDocument()
    expect(screen.queryByRole('tab', { name: uk.admin.installed.tabs.webhooks })).not.toBeInTheDocument()
  })

  it('saves settings from the schema, an empty secret kept', async () => {
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/chats': { body: chats },
      'GET /admin/installed-modules/power': { body: view() },
      'PUT /admin/installed-modules/power/settings': { body: view() },
    })
    const { user } = renderApp('/admin/modules/installed/power')
    expect(await screen.findByLabelText(uk.admin.installed.shadowLabel, { exact: false })).toBeChecked()
    expect(screen.getByPlaceholderText(uk.admin.installed.secretSet)).toHaveValue('')
    const min = screen.getByLabelText('Мінімум')
    await user.clear(min)
    await user.type(min, '7')
    await user.click(screen.getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/installed-modules/power/settings')[0]?.body).toEqual({ settings: { min: 7, to: 'chat:3' } }))
  })

  it('switches shadow mode off', async () => {
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/installed-modules/power': { body: view() },
      'PUT /admin/installed-modules/power': { body: view({ shadow: false }) },
    })
    const { user } = renderApp('/admin/modules/installed/power')
    await user.click(await screen.findByLabelText(uk.admin.installed.shadowLabel, { exact: false }))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/installed-modules/power')[0]?.body).toEqual({ shadow: false }))
  })

  it('chooses who gets the messages in shadow mode by labels', async () => {
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/labels': { body: [{ id: 3, name: 'розробка', description: '', targets: [], users: [], usedByNotices: [] }] },
      'GET /admin/chats': { body: [] },
      'GET /admin/installed-modules/power': { body: view() },
      'PUT /admin/installed-modules/power': { body: view({ shadowLabels: [3] }) },
    })
    const { user } = renderApp('/admin/modules/installed/power')
    const picker = await screen.findByLabelText(uk.admin.installed.shadowTo, { selector: 'input' })
    expect(picker).toHaveAttribute('placeholder', uk.admin.installed.shadowToAll)
    await user.click(picker)
    await user.click(await screen.findByRole('option', { name: 'розробка' }))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/installed-modules/power')[0]?.body).toEqual({ shadowLabels: [3] }))
  })

  it('hides the shadow recipients once shadow mode is off', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/installed-modules/power': { body: view({ shadow: false }) } })
    renderApp('/admin/modules/installed/power')
    await screen.findByLabelText(uk.admin.installed.shadowLabel, { exact: false })
    expect(screen.queryByText(uk.admin.installed.shadowTo)).not.toBeInTheDocument()
  })

  it('runs a schedule now and says the messages come privately in shadow mode', async () => {
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/installed-modules/power': { body: { ...view(), schedules: [{ event: 'schedule:*/15 * * * *', cron: '*/15 * * * *' }] } },
      'POST /admin/installed-modules/power/run': { status: 202, body: { queued: true } },
    })
    const { user } = renderApp('/admin/modules/installed/power')
    await user.click(await screen.findByRole('button', { name: uk.admin.installed.runNow }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/installed-modules/power/run')[0]?.body).toEqual({ event: 'schedule:*/15 * * * *' }))
    expect(await screen.findByText(uk.admin.installed.runQueuedShadow)).toBeInTheDocument()
  })

  it('shows no run button for a module without a schedule', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/installed-modules/power': { body: view() } })
    renderApp('/admin/modules/installed/power')
    await screen.findByLabelText(uk.admin.installed.shadowLabel, { exact: false })
    expect(screen.queryByRole('button', { name: uk.admin.installed.runNow })).not.toBeInTheDocument()
  })

  it('shows what each version brought', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/installed-modules/power': { body: view() } })
    const { user } = renderApp('/admin/modules/installed/power')
    await user.click(await screen.findByRole('tab', { name: uk.admin.installed.tabs.versions }))
    expect(within(await screen.findByTestId('version-1.1.0')).getByText('Журнал коротких відключень')).toBeInTheDocument()
  })

  it('rolls back to an earlier version after a confirmation', async () => {
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/installed-modules/power': { body: view() },
      'POST /admin/installed-modules/power/rollback': { body: view({ version: '1.0.0' }) },
    })
    const { user } = renderApp('/admin/modules/installed/power?tab=versions')
    const row = await screen.findByTestId('version-1.0.0')
    expect(within(screen.getByTestId('version-1.1.0')).queryByRole('button', { name: uk.admin.installed.rollback })).not.toBeInTheDocument()
    await user.click(within(row).getByRole('button', { name: uk.admin.installed.rollback }))
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/installed-modules/power/rollback')[0]?.body).toEqual({ version: '1.0.0' }))
  })

  it('shows the log and the module data, its own storage included', async () => {
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/installed-modules/power': { body: { ...view(), kvKeys: 2 } },
      'GET /admin/installed-modules/power/logs': { body: { items: [{ id: 1, at: '2026-12-04T10:00:00Z', level: 'error', runId: 'abcdef123', message: 'boom', attrs: {} }], more: false } },
      'GET /admin/installed-modules/power/kv': { body: {
        items: [
          { key: 'pmap', size: 56000, expiresAt: null, updatedAt: '2026-12-04T10:00:00Z' },
          { key: 'seen', size: 1, expiresAt: '2026-12-05T10:00:00Z', updatedAt: null },
        ],
        more: false, stats: { keys: 2, bytes: 56001, largest: 56000, largestKey: 'pmap' }, limits: { maxKeys: 10000, maxValue: 65536, maxTtlSeconds: 31536000 },
      } },
      'GET /admin/installed-modules/power/kv/value': (req) => ({ body: { entry: { key: req.query.get('key'), size: 56000, expiresAt: null, updatedAt: null }, value: { '12': ['1', '2'] } } }),
    })
    const { user } = renderApp('/admin/modules/installed/power?tab=log')
    expect(await screen.findByText('boom')).toBeInTheDocument()
    // The tab counts what the module keeps: one data item and two keys.
    await user.click(screen.getByRole('tab', { name: new RegExp(`^${uk.admin.installed.tabs.data}\\s*3$`) }))
    expect(await screen.findByRole('link', { name: 'power.state' })).toHaveAttribute('href', '/admin/data/power.state')
    const kv = await screen.findByTestId('module-kv')
    expect(await within(kv).findByText('55 KiB')).toBeInTheDocument()
    expect(within(kv).getByText(uk.admin.installed.kv.forever)).toBeInTheDocument()
    await user.click(within(kv).getByRole('button', { name: 'pmap' }))
    expect(await screen.findByText(/"12": \[/)).toBeInTheDocument()
    expect(callsTo(calls, 'GET /admin/installed-modules/power/kv/value')[0]?.query.get('key')).toBe('pmap')
  })

  it('removes the module after a confirmation that says its data waits, and goes back to the modules', async () => {
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/installed-modules/power': { body: view() },
      'DELETE /admin/installed-modules/power': { body: { removal: { code: 'power', deleteAt: '2027-01-04T10:00:00Z' } } },
      'GET /admin/installed-modules': { body: { items: [], removed: [] } },
    })
    const { user } = renderApp('/admin/modules/installed/power')
    await user.click(await screen.findByRole('button', { name: uk.admin.installed.remove }))
    expect(await screen.findByText(/30/)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'DELETE /admin/installed-modules/power')).toHaveLength(1))
    expect(await screen.findByRole('heading', { name: uk.admin.modules.title })).toBeInTheDocument()
  })

  it('keeps or deletes the data of a removed module on the modules page', async () => {
    const removed = { code: 'power', version: '1.1.0', name: { uk: 'Світло' }, removedBy: null, removedAt: '2026-12-05T10:00:00Z',
      deleteAt: '2027-01-04T10:00:00Z', data: ['power.state'] }
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/installed-modules': { body: { items: [], removed: [removed] } },
      'POST /admin/installed-modules/power/keep-data': { body: { keys: ['power.state'] } },
      'DELETE /admin/installed-modules/power/data': { body: { keys: ['power.state'] } },
    })
    const { user } = renderApp('/admin/modules')
    const card = await screen.findByTestId('removed-power')
    expect(within(card).getByText('power.state')).toBeInTheDocument()
    await user.click(within(card).getByRole('button', { name: uk.admin.installed.keepData }))
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/installed-modules/power/keep-data')).toHaveLength(1))
    await user.click(within(card).getByRole('button', { name: uk.admin.installed.deleteData }))
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'DELETE /admin/installed-modules/power/data')).toHaveLength(1))
  })
  it('switches resident actions off and shows who used them', async () => {
    const v = view({ actionsOff: ['status'] })
    v.manifest.permissions = [{ key: 'use', name: { uk: 'Користуватися шлагбаумом' } }]
    v.manifest.actions = [
      { name: 'open', label: { uk: 'Відчинити' }, permission: 'use' },
      { name: 'status', label: { uk: 'Стан' }, permission: 'use' },
    ]
    v.activity = [{ at: '2026-12-04T10:00:00Z', user: { id: 7, name: 'Аліса' }, action: 'open', surface: 'bot', result: 'ok' }]
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/installed-modules/power': { body: v },
      'PUT /admin/installed-modules/power': { body: v },
    })
    const { user } = renderApp('/admin/modules/installed/power')
    await user.click(await screen.findByRole('tab', { name: uk.admin.installed.tabs.actions }))
    expect(screen.getByRole('switch', { name: 'Стан' })).not.toBeChecked()
    expect(screen.getAllByText(uk.admin.installed.actionWhoPermission.replace('{{permission}}', 'Користуватися шлагбаумом'))).toHaveLength(2)
    const activity = screen.getByTestId('action-activity')
    expect(within(activity).getByRole('link', { name: 'Аліса' })).toHaveAttribute('href', '/admin/users/7')
    expect(activity).toHaveTextContent(uk.admin.installed.actionResult.ok)
    await user.click(screen.getByRole('switch', { name: 'Відчинити' }))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/installed-modules/power')[0]?.body).toEqual({ actionsOff: ['status', 'open'] }))
    await user.click(within(screen.getByTestId('actions-all').closest('.mantine-Switch-root') as HTMLElement).getByRole('switch'))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/installed-modules/power')[1]?.body).toEqual({ actionsOff: ['status', '*'] }))
  })

  it('lists what the module does with messages, each with its own switch', async () => {
    const v = view()
    v.manifest.permissions = [{ key: 'vote', name: { uk: 'Голосувати' } }]
    v.manifest.message_actions = [{ name: 'vote', title: { uk: 'На голосування' }, permission: 'vote', command: 'vote', chats: 'work' }]
    v.activity = [{ at: '2026-12-04T10:00:00Z', user: { id: 7, name: 'Аліса' }, action: 'message:vote', surface: 'command', result: 'ok' }]
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/installed-modules/power': { body: v },
      'PUT /admin/installed-modules/power': { body: v },
    })
    const { user } = renderApp('/admin/modules/installed/power')
    await user.click(await screen.findByRole('tab', { name: uk.admin.installed.tabs.actions }))
    expect(screen.getByText(uk.admin.installed.messageCommand.replace('{{command}}', '/vote'))).toBeInTheDocument()
    expect(screen.getByTestId('action-activity')).toHaveTextContent('На голосування')
    expect(screen.getByTestId('action-activity')).toHaveTextContent(uk.admin.installed.surface.command)
    await user.click(screen.getByRole('switch', { name: 'На голосування' }))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/installed-modules/power')[0]?.body).toEqual({ actionsOff: ['message:vote'] }))
  })

  it('chooses several chats for a destinations setting', async () => {
    const v = view()
    v.manifest.settings.fields = [{ key: 'work', type: 'destinations', label: { uk: 'Робочі чати' } }]
    v.settings = { work: ['chat:3'] }
    v.secretsSet = []
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/chats': { body: chats },
      'GET /admin/installed-modules/power': { body: v },
      'PUT /admin/installed-modules/power/settings': { body: v },
    })
    const { user } = renderApp('/admin/modules/installed/power')
    await user.click(await screen.findByLabelText('Робочі чати', { selector: 'input' }))
    await user.click(await screen.findByRole('option', { name: 'Будинок 1 / Світло' }))
    await user.click(screen.getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/installed-modules/power/settings')[0]?.body).toEqual({ settings: { work: ['chat:3', 'chat:3:9'] } }))
  })

  it("names an action's permission and links to the roles for a viewer who may change them", async () => {
    const v = view()
    v.manifest.permissions = [{ key: 'open', name: { en: 'Open the barrier' } }]
    v.manifest.actions = [{ name: 'open', label: { uk: 'Відчинити' }, permission: 'open' }]
    const who = uk.admin.installed.actionWhoPermission.replace('{{permission}}', 'Open the barrier')
    mockApi({ ...adminRoutes, 'GET /admin/installed-modules/power': { body: v } })
    const { user } = renderApp('/admin/modules/installed/power')
    await user.click(await screen.findByRole('tab', { name: uk.admin.installed.tabs.actions }))
    expect(screen.getByRole('link', { name: who })).toHaveAttribute('href', '/admin/roles')
  })

  it("names an action's permission without a link for a viewer who may not change roles", async () => {
    const v = view()
    v.manifest.permissions = [{ key: 'open', name: { en: 'Open the barrier' } }]
    v.manifest.actions = [{ name: 'open', label: { uk: 'Відчинити' }, permission: 'open' }]
    const me = { ...admin, roles: [{ id: 3, key: 'r_mods', name: 'Mods' }], permissions: ['staff', 'modules.manage'] }
    mockApi({ ...adminRoutes, 'GET /me': { body: me }, 'GET /admin/installed-modules/power': { body: v } })
    const { user } = renderApp('/admin/modules/installed/power')
    await user.click(await screen.findByRole('tab', { name: uk.admin.installed.tabs.actions }))
    expect(screen.getByText(uk.admin.installed.actionWhoPermission.replace('{{permission}}', 'Open the barrier'))).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: /Open the barrier/ })).toBeNull()
  })
})
