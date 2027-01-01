import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminRoutes, gatePermissions, permissionCatalog } from '../../test/fixtures'
import { renderApp } from '../../test/render'

const proposal = {
  id: 5, kind: 'data.visibility', target: 'data:board', status: 'pending', summary: 'зробити дані «board» видимими всім',
  note: 'для головної', agent: 'Claude', user: { id: 1, name: 'Ада Адмін' }, createdAt: '2026-12-04T10:00:00Z',
  decidedAt: null, decidedBy: null, comment: '', previewHash: 'aaaa', result: null,
  preview: { key: 'board', kind: 'value', description: 'Правління', rows: 0, from: 'admins', to: 'public' },
}

describe('Agents’ proposals', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('lists waiting proposals and shows the count in the navigation', async () => {
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/summary': { body: { pendingApplications: 0, awaitingActivation: 0, activeUsers: 1, disabledUsers: 0, rejectedUsers: 0, pendingProposals: 1 } },
      'GET /admin/proposals': { body: { items: [proposal], total: 1 } },
    })
    renderApp('/admin/proposals')
    expect(await screen.findByRole('link', { name: proposal.summary })).toHaveAttribute('href', '/admin/proposals/5')
    expect(screen.getByText('Claude')).toBeInTheDocument()
    expect(callsTo(calls, 'GET /admin/proposals')[0].query.get('status')).toBe('pending')
    expect(await screen.findByTestId('proposals-pending-count')).toHaveTextContent('1')
  })

  it('applies what the admin saw and asks again when it changed', async () => {
    const fresh = { ...proposal, previewHash: 'bbbb', preview: { ...proposal.preview, from: 'residents' } }
    let applied = 0
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/proposals/5': () => ({ body: { proposal: applied ? fresh : proposal } }),
      'POST /admin/proposals/5/apply': (req) => {
        applied++
        return (req.body as { previewHash: string }).previewHash === 'bbbb'
          ? { body: { proposal: { ...fresh, status: 'applied' } } }
          : { status: 409, body: { error: { code: 'proposal_changed' }, proposal: fresh } }
      },
    })
    const { user } = renderApp('/admin/proposals/5')
    expect(await screen.findByText(uk.admin.proposals.who.public)).toBeInTheDocument()
    expect(screen.getByText('для головної')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: uk.admin.proposals.apply }))
    expect(await screen.findByText(uk.admin.proposals.changed)).toBeInTheDocument()
    await waitFor(() => expect(callsTo(calls, 'GET /admin/proposals/5').length).toBeGreaterThan(1))
    await user.click(screen.getByRole('button', { name: uk.admin.proposals.apply }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/proposals/5/apply').map((c) => c.body)).toEqual([{ previewHash: 'aaaa' }, { previewHash: 'bbbb' }]))
  })

  it('rejects with a comment for the agent', async () => {
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/proposals/5': { body: { proposal } },
      'POST /admin/proposals/5/reject': { body: { proposal: { ...proposal, status: 'rejected', comment: 'ще ні' } } },
    })
    const { user } = renderApp('/admin/proposals/5')
    await user.type(await screen.findByLabelText(uk.admin.proposals.comment, { exact: false }), 'ще ні')
    await user.click(screen.getByRole('button', { name: uk.admin.proposals.reject }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/proposals/5/reject').map((c) => c.body)).toEqual([{ comment: 'ще ні' }]))
  })

  it('shows what applying floor rules would remove, and the numbers by entrance', async () => {
    const stock = {
      ...proposal, kind: 'stock.apply', target: 'house:3', summary: 'застосувати правила будинку «Блок 7»',
      preview: { houseId: 3, house: 'Блок 7', rules: 1, create: [], update: [], remove: ['9–10', '19'], kept: [], createCount: 0, updateCount: 0,
        removeCount: 3, keptCount: 0, newEntrances: [], byType: { apartment: 31 }, byEntrance: { '1': ['1–8'], '2': ['9–15'] } },
    }
    mockApi({ ...adminRoutes, 'GET /admin/proposals/5': { body: { proposal: stock } } })
    renderApp('/admin/proposals/5')
    expect(await screen.findByText('9–10, 19')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Блок 7' })).toHaveAttribute('href', '/admin/stock/3')
    expect(screen.getByText(uk.admin.proposals.stock.byEntrance)).toBeInTheDocument()
  })

  it('shows where a label hangs before it is deleted', async () => {
    const label = {
      ...proposal, kind: 'label.delete', target: 'label:4', summary: 'видалити мітку «Сусіди» усюди, де вона є',
      preview: { labelId: 4, name: 'Сусіди', chats: 2, topics: 1, users: 0, usedByNotices: ['applications'] },
    }
    mockApi({ ...adminRoutes, 'GET /admin/proposals/5': { body: { proposal: label } } })
    renderApp('/admin/proposals/5')
    expect(await screen.findByRole('link', { name: 'Сусіди' })).toHaveAttribute('href', '/admin/chats/labels')
    expect(screen.getByText('Зараз на 2 чатах, 1 темах і в 0 людей особисто.')).toBeInTheDocument()
    expect(screen.getByText(i18n.t('admin.proposals.labelNotices', { notices: uk.admin.notifications.kinds.applications.title }))).toBeInTheDocument()
  })

  it('shows what a module an agent built may do, its test and its code', async () => {
    const mod = {
      ...proposal, kind: 'module.install', target: 'module:power', summary: 'встановити модуль «Світло» 1.0.0, який зібрав агент',
      preview: { code: 'power', version: '1.0.0', name: { uk: 'Світло', en: 'Power' }, events: ['install', 'bus:grid.state'], publishes: [],
        webhooks: [], own: ['power.*'], read: ['house.address'], http: ['api.example.org'], settings: ['min (number)'], messages: ['send'],
        source: 'export function on_event(e) {}', lines: 1, hash: 'abc',
        test: { hash: 'abc', at: '2026-12-04T10:00:00Z', passed: true, runs: [{ type: 'install', result: 'ok' }], actions: { 'data.set': 2 } } },
    }
    mockApi({ ...adminRoutes, 'GET /admin/proposals/5': { body: { proposal: mod } } })
    renderApp('/admin/proposals/5')
    expect(await screen.findByText('Світло')).toBeInTheDocument()
    expect(screen.getByText('power.*')).toBeInTheDocument()
    expect(screen.getByText('install, bus:grid.state')).toBeInTheDocument()
    expect(screen.getByText('api.example.org')).toBeInTheDocument()
    expect(screen.getByText(uk.admin.proposals.module.message.send)).toBeInTheDocument()
    expect(screen.getByText(uk.admin.proposals.module.passed)).toBeInTheDocument()
    expect(screen.getByText(/data\.set × 2/)).toBeInTheDocument()
    expect(screen.getByText('export function on_event(e) {}')).toBeInTheDocument()
  })

  it('warns about the calls between modules', async () => {
    const mod = {
      ...proposal, kind: 'module.install', target: 'module:gate', summary: 'встановити модуль «Gate» 1.0.0, який зібрав агент',
      preview: { code: 'gate', version: '1.0.0', name: { en: 'Gate' }, events: ['install'], publishes: [], webhooks: [], own: ['gate.*'],
        read: [], http: [], settings: [], messages: [], source: 'export function on_event(e) {}', lines: 1, hash: 'abc', test: null,
        methods: ['open'], calls: ['camera.photo', 'people.find'],
        callsInfo: { shares: false, people: ['people.find'], missing: ['camera.photo'], broken: [] } },
    }
    mockApi({ ...adminRoutes, 'GET /admin/proposals/9': { body: { proposal: mod } } })
    renderApp('/admin/proposals/9')
    const box = await screen.findByTestId('calls-warning')
    expect(within(box).getAllByRole('listitem')).toHaveLength(2)
    expect(within(box).getByText(i18n.t('admin.proposals.module.callsPeople', { list: 'people.find' }))).toBeInTheDocument()
    expect(within(box).getByText(i18n.t('admin.proposals.module.callsMissing', { list: 'camera.photo' }))).toBeInTheDocument()
    expect(screen.getByText('camera.photo, people.find')).toBeInTheDocument()
  })

  it('lists the permissions a module to install declares for roles', async () => {
    const mod = {
      ...proposal, kind: 'module.install', target: 'module:gate', summary: 'встановити модуль «Gate» 1.0.0, який зібрав агент',
      preview: { code: 'gate', version: '1.0.0', name: { en: 'Gate' }, events: ['install'], publishes: [], webhooks: [], own: ['gate.*'],
        read: [], http: [], settings: [], messages: [], source: 'export function on_event(e) {}', lines: 1, hash: 'abc', test: null,
        rolePermissions: [
          { key: 'open', name: { en: 'Open the barrier' }, risk: false, roles: 0 },
          { key: 'cameras.view', name: { en: 'See the cameras' }, description: { en: 'Live pictures of the entrance.' }, risk: true, roles: 1 },
        ] },
    }
    mockApi({ ...adminRoutes, 'GET /admin/proposals/8': { body: { proposal: mod } } })
    renderApp('/admin/proposals/8')
    const block = (await screen.findByText(uk.admin.proposals.module.rolePermissions)).closest('[data-testid="role-permissions"]') as HTMLElement
    const open = within(block).getByText('Open the barrier').closest('li') as HTMLElement
    const cams = within(block).getByText('See the cameras').closest('li') as HTMLElement
    expect(within(open).queryByText(uk.admin.proposals.module.risk)).toBeNull()
    expect(within(open).queryByText(/: 0$/)).toBeNull()
    expect(within(cams).getByText(uk.admin.proposals.module.risk)).toBeInTheDocument()
    expect(within(cams).getByText('Live pictures of the entrance.')).toBeInTheDocument()
    expect(within(cams).getByText(uk.admin.proposals.module.rolesHolding.replace('{{count}}', '1'))).toBeInTheDocument()
  })

  it('shows an update\'s new permissions and its code change', async () => {
    const upd = {
      ...proposal, kind: 'module.install', target: 'module:power', summary: 'оновити модуль «Світло» з 1.0.0 до 1.1.0',
      preview: { code: 'power', version: '1.1.0', previous: '1.0.0', name: { uk: 'Світло' }, events: ['install'], publishes: [],
        webhooks: [], own: ['power.*'], read: ['house.address'], http: [], settings: [], messages: [], source: 'b', lines: 1, hash: 'h', test: null,
        added: { events: [], own: [], read: ['house.address'], publishes: [], webhooks: [], http: [], settings: [], messages: [] },
        diff: [{ op: '~', skipped: 4 }, { op: '-', text: 'old line' }, { op: '+', text: 'new line' }] },
    }
    mockApi({ ...adminRoutes, 'GET /admin/proposals/6': { body: { proposal: upd } } })
    renderApp('/admin/proposals/6')
    expect(await screen.findByText(uk.admin.proposals.module.newTitle)).toBeInTheDocument()
    const diff = screen.getByTestId('module-diff')
    expect(diff).toHaveTextContent('- old line')
    expect(diff).toHaveTextContent('+ new line')
    expect(diff).toHaveTextContent('рядків без змін: 4')
  })

  it('says when an update asks for nothing new', async () => {
    const upd = {
      ...proposal, kind: 'module.install', target: 'module:power', summary: 'оновити',
      preview: { code: 'power', version: '1.1.0', previous: '1.0.0', name: { uk: 'Світло' }, events: [], publishes: [], webhooks: [],
        own: [], read: [], http: [], settings: [], messages: [], source: 'b', lines: 1, hash: 'h', test: null,
        added: { events: [], own: [], read: [], publishes: [], webhooks: [], http: [], settings: [], messages: [] }, diff: [] },
    }
    mockApi({ ...adminRoutes, 'GET /admin/proposals/7': { body: { proposal: upd } } })
    renderApp('/admin/proposals/7')
    expect(await screen.findByText(uk.admin.proposals.module.noNew)).toBeInTheDocument()
  })

  it('says what removing a module does with its data', async () => {
    const rm = {
      ...proposal, kind: 'module.remove', target: 'module:weather', summary: 'видалити модуль «Погода»',
      preview: { code: 'weather', version: '1.0.0', name: { uk: 'Погода' }, data: ['weather.forecast'], graceDays: 30 },
    }
    mockApi({ ...adminRoutes, 'GET /admin/proposals/8': { body: { proposal: rm } } })
    renderApp('/admin/proposals/8')
    expect(await screen.findByText(uk.admin.proposals.moduleRemove)).toBeInTheDocument()
    expect(screen.getByText(/через 30 днів/)).toBeInTheDocument()
    expect(screen.getByText('weather.forecast')).toBeInTheDocument()
  })
  describe('role proposals', () => {
    const withModules = { 'GET /admin/permissions': { body: [...permissionCatalog, ...gatePermissions] } }
    const roleProposal = (kind: string, preview: unknown, summary = 'зміна ролі') => ({ ...proposal, id: 9, kind, target: 'role:2', summary, preview })

    it('shows a role saving: names, what it adds and removes, a warning and who holds it', async () => {
      const p = roleProposal('role.save', {
        roleId: 2, name: 'Редактор новин', oldName: 'Редактор', description: '', added: ['feed.publish', 'module:gate.open'],
        removed: ['people.view'], risky: ['module:gate.cameras.view'], holders: 2, invitations: 0,
      })
      mockApi({ ...adminRoutes, ...withModules, 'GET /admin/proposals/9': { body: { proposal: p } } })
      renderApp('/admin/proposals/9')
      const block = (await screen.findByTestId('role-save')) as HTMLElement
      expect(within(block).getByText(i18n.t('admin.proposals.role.rename', { from: 'Редактор', to: 'Редактор новин' }))).toBeInTheDocument()
      const adds = within(block).getByTestId('role-added')
      expect(within(adds).getByText(uk.admin.perm.feed.publish.name)).toBeInTheDocument()
      expect(await within(adds).findByText('Відкривати шлагбаум')).toBeInTheDocument()
      expect(within(within(block).getByTestId('role-removed')).getByText(uk.admin.perm.people.view.name)).toBeInTheDocument()
      expect(within(block).getByTestId('role-risky')).toBeInTheDocument()
      expect(within(block).getByText(i18n.t('admin.proposals.role.holders', { count: 2 }))).toBeInTheDocument()
    })

    it('shows a new description and the open invitations that would get the role', async () => {
      const p = roleProposal('role.save', {
        roleId: 2, name: 'Редактор', oldName: 'Редактор', description: 'Пише новини', oldDescription: 'Старий опис',
        added: ['feed.publish'], removed: [], risky: [], holders: 0, invitations: 2,
      })
      mockApi({ ...adminRoutes, 'GET /admin/proposals/9': { body: { proposal: p } } })
      renderApp('/admin/proposals/9')
      const block = (await screen.findByTestId('role-save')) as HTMLElement
      expect(within(block).getByText(i18n.t('admin.proposals.role.descriptionNew', { text: 'Пише новини' }))).toBeInTheDocument()
      expect(within(block).getByText(i18n.t('admin.proposals.role.invitations', { count: 2 }))).toBeInTheDocument()
    })

    it('shows the description it keeps, or that it is removed', async () => {
      const keep = roleProposal('role.save', {
        roleId: 2, name: 'Редактор', oldName: 'Редактор', description: 'Пише новини', oldDescription: 'Пише новини',
        added: ['feed.publish'], removed: [], risky: [], holders: 1, invitations: 0,
      })
      mockApi({ ...adminRoutes, 'GET /admin/proposals/9': { body: { proposal: keep } } })
      const { unmount } = renderApp('/admin/proposals/9')
      const block = (await screen.findByTestId('role-save')) as HTMLElement
      expect(within(block).getByText(i18n.t('admin.proposals.role.description', { text: 'Пише новини' }))).toBeInTheDocument()
      unmount()
      const drop = roleProposal('role.save', {
        roleId: 2, name: 'Редактор', oldName: 'Редактор', description: '', oldDescription: 'Пише новини',
        added: ['feed.publish'], removed: [], risky: [], holders: 1, invitations: 0,
      })
      mockApi({ ...adminRoutes, 'GET /admin/proposals/9': { body: { proposal: drop } } })
      renderApp('/admin/proposals/9')
      expect(await screen.findByText(uk.admin.proposals.role.descriptionRemoved)).toBeInTheDocument()
    })

    it('shows no warning when nothing risky is added', async () => {
      const p = roleProposal('role.save', {
        roleId: 2, name: 'Редактор', oldName: 'Редактор', description: '', added: ['feed.publish'], removed: [], risky: [], holders: 0, invitations: 0,
      })
      mockApi({ ...adminRoutes, 'GET /admin/proposals/9': { body: { proposal: p } } })
      renderApp('/admin/proposals/9')
      await screen.findByTestId('role-save')
      expect(screen.queryByTestId('role-risky')).toBeNull()
      expect(screen.queryByTestId('role-removed')).toBeNull()
      expect(screen.queryByText(i18n.t('admin.proposals.role.invitations', { count: 0 }))).toBeNull()
      expect(screen.queryByText(uk.admin.proposals.role.descriptionRemoved)).toBeNull()
    })

    it('shows what deleting a role takes away', async () => {
      const p = roleProposal('role.delete', { roleId: 2, name: 'Редактор', holders: 2, invitations: 1 })
      mockApi({ ...adminRoutes, 'GET /admin/proposals/9': { body: { proposal: p } } })
      renderApp('/admin/proposals/9')
      expect(await screen.findByText(i18n.t('admin.proposals.role.deleteHolders', { count: 2 }))).toBeInTheDocument()
      expect(screen.getByText(i18n.t('admin.proposals.role.deleteInvitations', { count: 1 }))).toBeInTheDocument()
    })

    const person = { id: 14, name: 'Ірина Мельник', status: 'active', premises: [{ houseId: 3, number: '17', type: 'apartment' }] }
    const assign = (who: unknown) => roleProposal('role.assign', { roleId: 2, roleName: 'Редактор', permissions: ['feed.publish'], phone: '+38•••••4567', person: who })

    it('shows who a role would go to and lets the admin apply', async () => {
      mockApi({ ...adminRoutes, 'GET /admin/proposals/9': { body: { proposal: assign(person) } } })
      renderApp('/admin/proposals/9')
      expect(await screen.findByText('+38•••••4567')).toBeInTheDocument()
      expect(screen.getByText(i18n.t('admin.proposals.role.assignRole', { name: 'Редактор' }))).toBeInTheDocument()
      expect(screen.getByRole('link', { name: 'Ірина Мельник' })).toHaveAttribute('href', '/admin/users/14')
      expect(screen.getByText(uk.premise.label.apartment.replace('{{n}}', '17'))).toBeInTheDocument()
      expect(screen.getByRole('button', { name: uk.admin.proposals.apply })).toBeEnabled()
    })

    it('says nobody has the phone and cannot be applied', async () => {
      mockApi({ ...adminRoutes, 'GET /admin/proposals/9': { body: { proposal: assign(null) } } })
      renderApp('/admin/proposals/9')
      expect(await screen.findByText(uk.admin.proposals.role.nobody)).toBeInTheDocument()
      expect(screen.getByRole('button', { name: uk.admin.proposals.apply })).toBeDisabled()
    })

    it('shows a disabled person and that they cannot get a role', async () => {
      mockApi({ ...adminRoutes, 'GET /admin/proposals/9': { body: { proposal: assign({ ...person, status: 'disabled' }) } } })
      renderApp('/admin/proposals/9')
      expect(await screen.findByRole('link', { name: 'Ірина Мельник' })).toHaveAttribute('href', '/admin/users/14')
      expect(screen.getByText(uk.userStatus.disabled)).toBeInTheDocument()
      expect(screen.getByText(uk.admin.proposals.role.disabled)).toBeInTheDocument()
      expect(screen.queryByText(uk.admin.proposals.role.nobody)).toBeNull()
      expect(screen.getByRole('button', { name: uk.admin.proposals.apply })).toBeDisabled()
    })

    it('explains it when the person disappeared before Apply', async () => {
      mockApi({
        ...adminRoutes,
        'GET /admin/proposals/9': { body: { proposal: assign(person) } },
        'POST /admin/proposals/9/apply': { status: 409, body: { error: { code: 'proposal_pending' } } },
      })
      const { user } = renderApp('/admin/proposals/9')
      await user.click(await screen.findByRole('button', { name: uk.admin.proposals.apply }))
      expect(await screen.findByText(uk.admin.proposals.role.nobody)).toBeInTheDocument()
    })

    const moves = { residencies: 1, residenciesKept: 0, roles: 0, rolesKept: 0, labels: 0, owners: 0, poas: 0, vehicles: 0, vehiclesKept: 0, pets: 0,
      requests: 0, requestFollows: 0, requestAssigned: 0, projectTeam: 0, fieldValues: 0, fieldValuesKept: 0, signIdentity: false,
      ballots: 0, ballotsDropped: 0, responses: 0, responsesDropped: 0 }
    const merge = (report: unknown) => roleProposal('person.merge', { fromPhone: '+38•••••0202', intoPhone: '+38•••••0201', report }, 'об\'єднання')

    it('shows an agent\'s merge of duplicate accounts with both people and what moves', async () => {
      const report = { from: { id: 5, name: 'Петро Дубль', phone: '+38•••••0202', status: 'active' },
        into: { id: 7, name: 'Петро Основний', phone: '+38•••••0201', status: 'active' }, moves, channels: {}, note: false, noteKept: false }
      mockApi({ ...adminRoutes, 'GET /admin/proposals/9': { body: { proposal: merge(report) } } })
      renderApp('/admin/proposals/9')
      expect(await screen.findByRole('link', { name: 'Петро Дубль' })).toHaveAttribute('href', '/admin/users/5')
      expect(screen.getByRole('link', { name: 'Петро Основний' })).toHaveAttribute('href', '/admin/users/7')
      expect(screen.getByText(uk.admin.user.merge.move.residencies.replace('{{count}}', '1'))).toBeInTheDocument()
      expect(screen.getByRole('button', { name: uk.admin.proposals.apply })).toBeEnabled()
    })

    it('says the phones name no two accounts and cannot be applied', async () => {
      mockApi({ ...adminRoutes, 'GET /admin/proposals/9': { body: { proposal: merge(null) } } })
      renderApp('/admin/proposals/9')
      expect(await screen.findByText(uk.admin.proposals.merge.nobody)).toBeInTheDocument()
      expect(screen.getByRole('button', { name: uk.admin.proposals.apply })).toBeDisabled()
    })
  })
})
