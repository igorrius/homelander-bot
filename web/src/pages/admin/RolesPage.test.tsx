import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { admin as meAdmin, adminRoutes, gatePermissions, labels, permissionCatalog, roles } from '../../test/fixtures'
import { currentLocation, renderApp } from '../../test/render'

const editor = { ...roles[1], permissions: ['feed.publish', 'polls.manage'], holders: 3, labelId: 4 }
const routes = {
  ...adminRoutes,
  'GET /admin/roles': { body: [{ ...roles[0], holders: 2 }, editor] },
  'GET /admin/labels': { body: [...labels, { id: 4, name: 'Editor', description: '', targets: [], users: [], usedByNotices: [] }] },
  'GET /admin/roles/2/holders': { body: [{ id: 7, name: 'Ann Lee', status: 'active' }] },
}

// A permission's name in the panel.
type Perm = (typeof permissionCatalog)[number]['key']
const names = uk.admin.perm as unknown as Record<string, Record<string, { name: string } | Record<string, { name: string }>>>
function permName(key: Perm): string {
  const [a, b, c] = key.split('.')
  const v = names[a][b] as Record<string, unknown>
  return (c ? (v[c] as { name: string }).name : v.name) as string
}
const risky = permissionCatalog.filter((p) => p.risk).map((p) => p.key)
const groupNames = [uk.admin.roles.groups.people, uk.admin.roles.groups.communication, uk.admin.roles.groups.work, uk.admin.roles.groups.system]

// A staff member who may edit roles and publish news, and nothing else.
const meEditor = { ...meAdmin, roles: [{ id: 3, key: 'r_boss', name: 'Boss' }], permissions: ['roles.manage', 'feed.publish', 'staff'] }

describe('RolesPage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('lists the Administrator first, with no edit or delete, and how many hold each role', async () => {
    mockApi(routes)
    renderApp('/admin/roles')
    const rows = (await screen.findAllByRole('row')).slice(1)
    expect(rows).toHaveLength(2)
    expect(within(rows[0]).getByText(uk.admin.user.administrator)).toBeInTheDocument()
    expect(within(rows[0]).getByText('2')).toBeInTheDocument()
    expect(within(rows[0]).queryByRole('link', { name: uk.common.edit })).toBeNull()
    expect(within(rows[0]).queryByRole('button', { name: uk.common.delete })).toBeNull()
    expect(within(rows[1]).getByText('Editor')).toBeInTheDocument()
    expect(within(rows[1]).getByText('3')).toBeInTheDocument()
    expect(within(rows[1]).getByRole('link', { name: uk.common.edit })).toHaveAttribute('href', '/admin/roles/2')
    expect(within(rows[1]).getByRole('button', { name: uk.common.delete })).toBeInTheDocument()
  })

  it('asks before deleting a role, naming how many hold it', async () => {
    const { calls } = mockApi({ ...routes, 'DELETE /admin/roles/2': { status: 204 } })
    const { user } = renderApp('/admin/roles')
    const row = (await screen.findByText('Editor')).closest('tr') as HTMLElement
    await user.click(within(row).getByRole('button', { name: uk.common.delete }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByText(uk.admin.roles.deleteConfirm.replace('{{name}}', 'Editor').replace('{{count}}', '3'))).toBeInTheDocument()
    await user.click(within(dialog).getByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'DELETE /admin/roles/2')).toHaveLength(1))
  })

  it('groups the catalog in four headings and keeps the seven sensitive permissions apart, with a warning', async () => {
    mockApi(routes)
    renderApp('/admin/roles/new')
    for (const g of groupNames) {
      const group = await screen.findByRole('group', { name: g })
      expect(within(group).getAllByRole('checkbox').length).toBeGreaterThan(0)
      for (const k of risky) expect(within(group).queryByRole('checkbox', { name: permName(k) })).toBeNull()
    }
    const sensitive = screen.getByRole('group', { name: uk.admin.roles.risky })
    expect(within(sensitive).getAllByRole('checkbox').map((c) => c.getAttribute('aria-label') ?? (c as HTMLInputElement).labels?.[0]?.textContent))
      .toEqual(risky.map(permName))
    expect(risky).toHaveLength(7)
    expect(within(sensitive).getByText(uk.admin.roles.riskyWarning)).toBeInTheDocument()
    // Each permission carries its description.
    expect(screen.getByText(uk.admin.perm.feed.publish.description)).toBeInTheDocument()
  })

  it('ticks and greys out what a ticked permission implies, and sends only what was granted', async () => {
    const { calls } = mockApi({ ...routes, 'POST /admin/roles': { status: 201, body: { ...editor, id: 5, name: 'Polls', permissions: ['polls.manage'], holders: 0, labelId: null } } })
    const { user } = renderApp('/admin/roles/new')
    const results = await screen.findByRole('checkbox', { name: permName('polls.results.view') })
    expect(results).not.toBeChecked()
    expect(results).toBeEnabled()
    await user.click(screen.getByRole('checkbox', { name: permName('polls.manage') }))
    expect(results).toBeChecked()
    expect(results).toBeDisabled()
    await user.type(screen.getByLabelText(uk.admin.roles.name), 'Polls')
    await user.click(screen.getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/roles').map((c) => c.body)).toEqual([{ name: 'Polls', description: '', permissions: ['polls.manage'] }]))
    await waitFor(() => expect(currentLocation()).toBe('/admin/roles/5'))
  })

  it('shows a refused name by its field', async () => {
    mockApi({ ...routes, 'POST /admin/roles': { status: 422, body: { error: { code: 'validation', fields: { name: 'taken' } } } } })
    const { user } = renderApp('/admin/roles/new')
    await user.type(await screen.findByLabelText(uk.admin.roles.name), 'Editor')
    await user.click(screen.getByRole('button', { name: uk.common.save }))
    expect(await screen.findByText(uk.validation.taken)).toBeInTheDocument()
  })

  it('lets an editor give only the permissions they hold', async () => {
    mockApi({ ...routes, 'GET /me': { body: meEditor } })
    renderApp('/admin/roles/new')
    await screen.findByRole('group', { name: uk.admin.roles.groups.people })
    for (const g of groupNames) {
      const enabled = within(screen.getByRole('group', { name: g })).getAllByRole('checkbox').filter((c) => !(c as HTMLInputElement).disabled)
      expect(enabled.map((c) => (c as HTMLInputElement).labels?.[0]?.textContent)).toEqual(g === uk.admin.roles.groups.communication ? [permName('feed.publish')] : [])
    }
    // The sensitive block: only what the editor holds themselves (roles.manage).
    const sensitive = screen.getByRole('group', { name: uk.admin.roles.risky })
    expect(within(sensitive).getAllByRole('checkbox').filter((c) => !(c as HTMLInputElement).disabled).map((c) => (c as HTMLInputElement).labels?.[0]?.textContent))
      .toEqual([permName('roles.manage')])
  })

  it("shows each module's permissions in a block under its name, its risky ones among the sensitive", async () => {
    mockApi({ ...routes, 'GET /admin/permissions': { body: [...permissionCatalog, ...gatePermissions] } })
    renderApp('/admin/roles/new')
    const gate = await screen.findByRole('group', { name: 'Gate' })
    // The module's block comes after the four core groups, the sensitive block last.
    const titles = screen.getAllByRole('group').map((g) => g.getAttribute('aria-labelledby')).map((id) => document.getElementById(id ?? '')?.textContent)
    expect(titles).toEqual([...groupNames, 'Gate', uk.admin.roles.risky])
    // Named in the viewer's language from the manifest, with its description.
    expect(within(gate).getAllByRole('checkbox').map((c) => (c as HTMLInputElement).labels?.[0]?.textContent)).toEqual(['Відкривати шлагбаум'])
    expect(within(gate).getByText('Open the barrier from the bot.')).toBeInTheDocument()
    const sensitive = screen.getByRole('group', { name: uk.admin.roles.risky })
    expect(within(sensitive).getByRole('checkbox', { name: '«Gate»: See the cameras' })).toBeInTheDocument()
    expect(within(sensitive).getAllByRole('checkbox')).toHaveLength(8)
  })

  it('disables a module permission the editor lacks and sends the ticked module keys', async () => {
    const me = { ...meEditor, permissions: [...meEditor.permissions, 'module:gate.open'] }
    const { calls } = mockApi({
      ...routes, 'GET /me': { body: me }, 'GET /admin/permissions': { body: [...permissionCatalog, ...gatePermissions] },
      'POST /admin/roles': { status: 201, body: { ...editor, id: 6, name: 'Gate', permissions: ['module:gate.open'], holders: 0, labelId: null } },
    })
    const { user } = renderApp('/admin/roles/new')
    const open = await screen.findByRole('checkbox', { name: 'Відкривати шлагбаум' })
    expect(open).toBeEnabled()
    expect(screen.getByRole('checkbox', { name: '«Gate»: See the cameras' })).toBeDisabled()
    await user.click(open)
    await user.click(screen.getByRole('checkbox', { name: permName('feed.publish') }))
    await user.type(screen.getByLabelText(uk.admin.roles.name), 'Gate')
    await user.click(screen.getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/roles').map((c) => c.body))
      .toEqual([{ name: 'Gate', description: '', permissions: ['feed.publish', 'module:gate.open'] }]))
  })

  it('edits a role and lists who holds it, each linking to their card', async () => {
    const { calls } = mockApi({ ...routes, 'PATCH /admin/roles/2': { body: { ...editor, name: 'News' } } })
    const { user } = renderApp('/admin/roles/2')
    const name = await screen.findByLabelText(uk.admin.roles.name)
    await waitFor(() => expect(name).toHaveValue('Editor'))
    expect(screen.getByRole('checkbox', { name: permName('feed.publish') })).toBeChecked()
    await user.clear(name)
    await user.type(name, 'News')
    await user.click(screen.getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'PATCH /admin/roles/2').map((c) => c.body)).toEqual([{ name: 'News', description: 'News', permissions: ['feed.publish', 'polls.manage'] }]))

    await user.click(screen.getByRole('tab', { name: uk.admin.roles.tabs.holders }))
    expect(await screen.findByRole('link', { name: 'Ann Lee' })).toHaveAttribute('href', '/admin/users/7')
  })

  it('hides the holders from a viewer without people.view', async () => {
    const { calls } = mockApi({ ...routes, 'GET /me': { body: meEditor } })
    renderApp('/admin/roles/2')
    await screen.findByLabelText(uk.admin.roles.name)
    expect(screen.queryByRole('tab', { name: uk.admin.roles.tabs.holders })).toBeNull()
    expect(callsTo(calls, 'GET /admin/roles/2/holders')).toHaveLength(0)
  })

  it("shows the role's label with a link to the labels", async () => {
    mockApi(routes)
    renderApp('/admin/roles/2')
    const link = await screen.findByRole('link', { name: 'Editor' })
    expect(link).toHaveAttribute('href', '/admin/chats/labels')
  })

  it('opens from the side menu under People', async () => {
    mockApi(routes)
    renderApp('/admin')
    expect(await screen.findByRole('link', { name: uk.admin.nav.roles })).toHaveAttribute('href', '/admin/roles')
  })
})
