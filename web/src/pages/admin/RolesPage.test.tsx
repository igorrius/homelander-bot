import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { admin as meAdmin, adminRoutes, gatePermissions, labels, permissionCatalog, residentsRole, roles } from '../../test/fixtures'
import { currentLocation, renderApp } from '../../test/render'

const editor = { ...roles[1], permissions: ['feed.publish', 'polls.manage'], holders: 3, labelId: 4 }
const routes = {
  ...adminRoutes,
  'GET /admin/roles': { body: [{ ...roles[0], holders: 2 }, residentsRole, editor] },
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

// The catalog group a section heading names.
function sectionKey(title: string): string {
  return ['people', 'communication', 'work', 'system'][groupNames.indexOf(title)]
}

// Unfolds a section by its heading. Its content shows a frame after the heading says it is open.
async function openSection(user: { click(e: Element): Promise<void> }, title: string) {
  await user.click(await screen.findByRole('button', { name: new RegExp(`^${title}`) }))
  await screen.findByRole('group', { name: title })
}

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
    expect(rows).toHaveLength(3)
    expect(within(rows[0]).getByText(uk.admin.user.administrator)).toBeInTheDocument()
    expect(within(rows[0]).getByText('2')).toBeInTheDocument()
    expect(within(rows[0]).queryByRole('link', { name: uk.common.edit })).toBeNull()
    expect(within(rows[0]).queryByRole('button', { name: uk.common.delete })).toBeNull()
    // Residents, right after: named in the viewer's language, held by every resident, editable, never deleted.
    expect(within(rows[1]).getByText(uk.admin.roles.residents.name)).toBeInTheDocument()
    expect(within(rows[1]).getByText(uk.admin.roles.residents.description)).toBeInTheDocument()
    expect(within(rows[1]).getByText('42')).toBeInTheDocument()
    expect(within(rows[1]).getByRole('link', { name: uk.common.edit })).toHaveAttribute('href', '/admin/roles/9')
    expect(within(rows[1]).queryByRole('button', { name: uk.common.delete })).toBeNull()
    expect(within(rows[2]).getByText('Editor')).toBeInTheDocument()
    expect(within(rows[2]).getByText('3')).toBeInTheDocument()
    expect(within(rows[2]).getByRole('link', { name: uk.common.edit })).toHaveAttribute('href', '/admin/roles/2')
    expect(within(rows[2]).getByRole('button', { name: uk.common.delete })).toBeInTheDocument()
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

  it('folds the catalog into sections with counters, each sensitive permission marked in its own section', async () => {
    mockApi(routes)
    const { user } = renderApp('/admin/roles/new')
    // Folded at first: a button per section with how many of its permissions the role has, and no checkboxes shown.
    for (const g of groupNames) {
      const total = permissionCatalog.filter((p) => p.group === sectionKey(g)).length
      expect(await screen.findByRole('button', { name: new RegExp(`${g}.*0/${total}`) })).toBeInTheDocument()
    }
    expect(screen.queryByRole('checkbox', { name: permName('feed.publish') })).toBeNull()
    for (const g of groupNames) await openSection(user, g)
    // Every sensitive permission sits in its own catalog group, marked, with the warning on hover.
    for (const k of risky) {
      const def = permissionCatalog.find((p) => p.key === k)!
      const group = screen.getByRole('group', { name: groupNames[['people', 'communication', 'work', 'system'].indexOf(def.group)] })
      const box = within(group).getByRole('checkbox', { name: permName(k) })
      expect(within(box.closest('.mantine-Checkbox-root') as HTMLElement).getByText(uk.admin.roles.riskyBadge)).toBeInTheDocument()
    }
    expect(risky).toHaveLength(7)
    // Each permission carries its description.
    expect(screen.getByText(uk.admin.perm.feed.publish.description)).toBeInTheDocument()
  })

  it('ticks and greys out what a ticked permission implies, and sends only what was granted', async () => {
    const { calls } = mockApi({ ...routes, 'POST /admin/roles': { status: 201, body: { ...editor, id: 5, name: 'Polls', permissions: ['polls.manage'], holders: 0, labelId: null } } })
    const { user } = renderApp('/admin/roles/new')
    await openSection(user, uk.admin.roles.groups.communication)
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

  it("ticks a whole section's ordinary permissions at once, never its sensitive ones, and clears them again", { timeout: 30_000 }, async () => {
    const { calls } = mockApi({ ...routes, 'POST /admin/roles': { status: 201, body: { ...editor, id: 5, permissions: [], holders: 0, labelId: null } } })
    const { user } = renderApp('/admin/roles/new')
    const people = uk.admin.roles.groups.people
    const all = await screen.findByRole('checkbox', { name: uk.admin.roles.selectSection.replace('{{name}}', people) })
    await user.click(all)
    expect(all).toBeChecked()
    await openSection(user, people)
    const group = screen.getByRole('group', { name: people })
    for (const p of permissionCatalog.filter((d) => d.group === 'people')) {
      const box = within(group).getByRole('checkbox', { name: permName(p.key) })
      if (p.risk) expect(box).not.toBeChecked()
      else expect(box).toBeChecked()
    }
    // A sensitive one ticked by hand stays when the section is cleared.
    await user.click(within(group).getByRole('checkbox', { name: permName('people.contacts') }))
    await user.click(all)
    expect(all).not.toBeChecked()
    await user.type(screen.getByLabelText(uk.admin.roles.name), 'Contacts')
    await user.click(screen.getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/roles').map((c) => c.body)).toEqual([{ name: 'Contacts', description: '', permissions: ['people.contacts'] }]))
  })

  it('finds a permission by its name or description and opens the sections that have it', async () => {
    mockApi(routes)
    const { user } = renderApp('/admin/roles/new')
    const search = await screen.findByRole('textbox', { name: uk.admin.roles.search })
    await user.type(search, uk.admin.perm.feed.publish.name.slice(0, 8).toLowerCase())
    expect(screen.getByRole('checkbox', { name: permName('feed.publish') })).toBeVisible()
    expect(screen.queryByRole('button', { name: new RegExp(uk.admin.roles.groups.system) })).toBeNull()
    await user.clear(search)
    await user.type(search, 'zzzz')
    expect(screen.getByText(uk.admin.roles.noMatch)).toBeInTheDocument()
  })

  it('sums up what the role can do, counts its sensitive permissions and says when there are unsaved changes', async () => {
    mockApi(routes)
    const { user } = renderApp('/admin/roles/2')
    const summary = (await screen.findByText(uk.admin.roles.summary)).closest('.mantine-Paper-root') as HTMLElement
    await waitFor(() => expect(within(summary).getByText(permName('feed.publish'))).toBeInTheDocument())
    // polls.manage implies seeing the results: both are listed.
    expect(within(summary).getByText(permName('polls.results.view'))).toBeInTheDocument()
    expect(within(summary).queryByText(uk.admin.roles.unsaved)).toBeNull()
    await openSection(user, uk.admin.roles.groups.people)
    await user.click(screen.getByRole('checkbox', { name: permName('people.contacts') }))
    expect(within(summary).getByText(uk.admin.roles.riskyCount.replace('{{count}}', '1'))).toBeInTheDocument()
    expect(within(summary).getByText(uk.admin.roles.unsaved)).toBeInTheDocument()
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
    const { user } = renderApp('/admin/roles/new')
    await screen.findByRole('button', { name: new RegExp(uk.admin.roles.groups.people) })
    for (const g of groupNames) await openSection(user, g)
    const enabled = groupNames.flatMap((g) => within(screen.getByRole('group', { name: g })).getAllByRole('checkbox'))
      .filter((c) => !(c as HTMLInputElement).disabled).map((c) => c.getAttribute('aria-label'))
    // Only what the editor holds themselves: feed.publish and the sensitive roles.manage.
    expect(enabled.sort()).toEqual([permName('feed.publish'), permName('roles.manage')].sort())
  })

  it("shows each module's permissions in a section under its name, its risky ones marked there", async () => {
    mockApi({ ...routes, 'GET /admin/permissions': { body: [...permissionCatalog, ...gatePermissions] } })
    const { user } = renderApp('/admin/roles/new')
    await screen.findByRole('button', { name: /Gate/ })
    // The module's section comes after the four core groups.
    const titles = screen.getAllByRole('checkbox', { name: new RegExp(uk.admin.roles.selectSection.replace('{{name}}', '.*')) })
      .map((c) => c.getAttribute('aria-label'))
    expect(titles).toEqual([...groupNames, 'Gate'].map((n) => uk.admin.roles.selectSection.replace('{{name}}', n)))
    await openSection(user, 'Gate')
    const gate = screen.getByRole('group', { name: 'Gate' })
    // Named in the viewer's language from the manifest, with its description.
    expect(within(gate).getAllByRole('checkbox').map((c) => c.getAttribute('aria-label'))).toEqual(['Відкривати шлагбаум', 'See the cameras'])
    expect(within(gate).getByText('Open the barrier from the bot.')).toBeInTheDocument()
    expect(within(gate).getByText(uk.admin.roles.riskyBadge)).toBeInTheDocument()
  })

  it('disables a module permission the editor lacks and sends the ticked module keys', async () => {
    const me = { ...meEditor, permissions: [...meEditor.permissions, 'module:gate.open'] }
    const { calls } = mockApi({
      ...routes, 'GET /me': { body: me }, 'GET /admin/permissions': { body: [...permissionCatalog, ...gatePermissions] },
      'POST /admin/roles': { status: 201, body: { ...editor, id: 6, name: 'Gate', permissions: ['module:gate.open'], holders: 0, labelId: null } },
    })
    const { user } = renderApp('/admin/roles/new')
    await screen.findByRole('button', { name: /Gate/ })
    await openSection(user, 'Gate')
    await openSection(user, uk.admin.roles.groups.communication)
    const open = screen.getByRole('checkbox', { name: 'Відкривати шлагбаум' })
    expect(open).toBeEnabled()
    expect(screen.getByRole('checkbox', { name: 'See the cameras' })).toBeDisabled()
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
    await openSection(user, uk.admin.roles.groups.communication)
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

  it('edits only the module permissions of Residents, with the hint, its ordinary ones only', { timeout: 30_000 }, async () => {
    const { calls } = mockApi({
      ...routes, 'GET /admin/permissions': { body: [...permissionCatalog, ...gatePermissions] },
      'PATCH /admin/roles/9': { body: { ...residentsRole, permissions: ['module:gate.open'] } },
    })
    const { user } = renderApp('/admin/roles/9')
    expect(await screen.findByRole('heading', { name: uk.admin.roles.residents.name })).toBeInTheDocument()
    expect(screen.getByText(uk.admin.roles.residents.hint)).toBeInTheDocument()
    // Name and description are fixed; no core section; the sensitive module permission is not offered.
    expect(screen.queryByLabelText(uk.admin.roles.name)).toBeNull()
    expect(screen.queryByLabelText(uk.admin.roles.descriptionField)).toBeNull()
    for (const g of groupNames) expect(screen.queryByRole('button', { name: new RegExp(`^${g}`) })).toBeNull()
    expect(screen.getByText(uk.admin.roles.residents.noRisky)).toBeInTheDocument()
    await openSection(user, 'Gate')
    const gate = await screen.findByRole('group', { name: 'Gate' })
    expect(within(gate).getAllByRole('checkbox').map((c) => c.getAttribute('aria-label'))).toEqual(['Відкривати шлагбаум'])
    await user.click(within(gate).getByRole('checkbox', { name: 'Відкривати шлагбаум' }))
    await user.click(screen.getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'PATCH /admin/roles/9').map((c) => c.body))
      .toEqual([{ name: 'Residents', description: '', permissions: ['module:gate.open'] }]))
    expect(screen.queryByRole('link', { name: uk.admin.roles.label })).toBeNull()
  })

  it('says when no module declares permissions for Residents', async () => {
    mockApi(routes)
    renderApp('/admin/roles/9')
    expect(await screen.findByText(uk.admin.roles.residents.empty)).toBeInTheDocument()
    expect(screen.queryByRole('checkbox')).toBeNull()
  })

  it('says every resident holds Residents instead of listing them', async () => {
    const { calls } = mockApi(routes)
    const { user } = renderApp('/admin/roles/9')
    await user.click(await screen.findByRole('tab', { name: uk.admin.roles.tabs.holders }))
    expect(await screen.findByText(uk.admin.roles.residents.holders.replace('{{count}}', '42'))).toBeInTheDocument()
    expect(callsTo(calls, 'GET /admin/roles/9/holders')).toHaveLength(0)
  })

  it('opens from the side menu under People', async () => {
    mockApi(routes)
    renderApp('/admin')
    expect(await screen.findByRole('link', { name: uk.admin.nav.roles })).toHaveAttribute('href', '/admin/roles')
  })
})
