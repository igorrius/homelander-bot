import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminRoutes, chat, labels, yard } from '../../test/fixtures'
import { renderApp } from '../../test/render'

const routes = {
  ...adminRoutes,
  'GET /admin/chats': { body: [chat(), yard] },
  'GET /admin/labels': { body: labels },
}

describe('LabelsPage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('lists labels with where they hang and what uses them', async () => {
    mockApi(routes)
    renderApp('/admin/chats/labels')
    const row = (await screen.findByText('journal')).closest('tr') as HTMLElement
    expect(within(row).getByText('Our yard › Announcements')).toBeInTheDocument()
    expect(within(row).getByText(uk.admin.labels.usedByApplications)).toBeInTheDocument()
  })

  it('lists the people a label hangs on', async () => {
    mockApi({ ...routes, 'GET /admin/labels': { body: [{ id: 4, name: 'testers', description: '', targets: [{ type: 'user', id: 7 }],
      users: [{ id: 7, name: 'Ann Lee', reachable: true }], usedByApplications: false }] } })
    renderApp('/admin/chats/labels')
    const row = (await screen.findByText('testers')).closest('tr') as HTMLElement
    expect(within(row).getByText('Ann Lee')).toBeInTheDocument()
  })

  it('shows the module functions a label grants, and warns before deleting it', async () => {
    mockApi({ ...routes, 'GET /admin/labels': { body: [{ id: 6, name: 'gate', description: '', targets: [{ type: 'user', id: 7 }],
      users: [{ id: 7, name: 'Ann Lee', reachable: true }], usedByApplications: false,
      grants: [{ module: 'gates', moduleName: { uk: 'Шлагбаум', en: 'Gates' }, field: 'users', fieldLabel: { uk: 'Хто відкриває' }, labels: [6] }] }] } })
    const { user } = renderApp('/admin/chats/labels')
    const row = (await screen.findByText('gate')).closest('tr') as HTMLElement
    expect(within(row).getByText('Шлагбаум: Хто відкриває')).toBeInTheDocument()
    await user.click(within(row).getByRole('button', { name: uk.common.delete }))
    expect(await screen.findByText(/Ці люди втратять доступ до: Шлагбаум: Хто відкриває/)).toBeInTheDocument()
  })

  it('marks a label kept by residency status: no delete, name not editable', async () => {
    mockApi({ ...routes, 'GET /admin/statuses': { body: [{ id: 1, code: 'owner', names: { uk: 'Власник' }, sortOrder: 1, archived: false, autoLabel: true }] },
      'GET /admin/labels': { body: [{ id: 5, name: 'Власник', description: '', targets: [{ type: 'user', id: 7 }],
        users: [{ id: 7, name: 'Ann Lee', reachable: true }], usedByApplications: false, statusId: 1 }] } })
    const { user } = renderApp('/admin/chats/labels')
    const row = (await screen.findByText('Людей: 1')).closest('tr') as HTMLElement
    expect(within(row).queryByText('Ann Lee')).not.toBeInTheDocument()
    expect(within(row).getByText(uk.admin.labels.byStatus)).toBeInTheDocument()
    expect(within(row).queryByRole('button', { name: uk.common.delete })).not.toBeInTheDocument()
    await user.click(within(row).getByRole('button', { name: uk.common.edit }))
    expect(await screen.findByLabelText(uk.admin.labels.name)).toBeDisabled()
  })

  it('counts the people of a label on many people instead of naming them', async () => {
    const users = Array.from({ length: 12 }, (_, i) => ({ id: i + 1, name: `Person ${i + 1}`, reachable: i < 5 }))
    mockApi({ ...routes, 'GET /admin/labels': { body: [{ id: 4, name: 'many', description: '', usedByApplications: false,
      targets: [{ type: 'chat', id: chat().id }, ...users.map((u) => ({ type: 'user', id: u.id }))], users }] } })
    renderApp('/admin/chats/labels')
    const row = (await screen.findByText('Людей: 12')).closest('tr') as HTMLElement
    expect(within(row).queryByText('Person 1')).not.toBeInTheDocument()
    expect(within(row).getByText(chat().title)).toBeInTheDocument()
  })

  it('creates, renames and refuses a taken name', async () => {
    const { calls } = mockApi({
      ...routes,
      'POST /admin/labels': { status: 422, body: { error: { code: 'validation', fields: { name: 'taken' } } } },
      'PATCH /admin/labels/1': { body: { ...labels[0], name: 'neighbours' } },
    })
    const { user } = renderApp('/admin/chats/labels')
    await user.click(await screen.findByRole('button', { name: uk.admin.labels.add }))
    await user.type(await screen.findByLabelText(uk.admin.labels.name), 'Journal')
    await user.click(screen.getByRole('button', { name: uk.common.save }))
    expect(await screen.findByText(uk.validation.taken)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: uk.common.close }))

    const row = (await screen.findByText('residents')).closest('tr') as HTMLElement
    await user.click(within(row).getByRole('button', { name: uk.common.edit }))
    const name = await screen.findByLabelText(uk.admin.labels.name)
    await user.clear(name)
    await user.type(name, 'neighbours')
    await user.click(screen.getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'PATCH /admin/labels/1')[0]?.body).toEqual({ name: 'neighbours', description: '' }))
  })

  it('delete dialog names the chats and the setting that lose the label', async () => {
    const { calls } = mockApi({ ...routes, 'DELETE /admin/labels/2': { status: 204 } })
    const { user } = renderApp('/admin/chats/labels')
    const row = (await screen.findByText('journal')).closest('tr') as HTMLElement
    await user.click(within(row).getByRole('button', { name: uk.common.delete }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByText(/Our yard › Announcements/)).toBeInTheDocument()
    expect(within(dialog).getByText(new RegExp(uk.admin.labels.usedByApplications))).toBeInTheDocument()
    await user.click(within(dialog).getByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'DELETE /admin/labels/2')).toHaveLength(1))
  })
})
