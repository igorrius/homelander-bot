import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { AdminDocuments, DocumentShelf } from '../../api/documents'
import { i18n } from '../../i18n'
import { replacePage } from '../../lib/documents'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminRoutes, feedModule } from '../../test/fixtures'
import { currentLocation, renderApp } from '../../test/render'

vi.mock('../../lib/documents', async (original) => ({ ...(await original<typeof import('../../lib/documents')>()), replacePage: vi.fn() }))

const a = uk.admin.documents
const on = feedModule({ code: 'documents', nameKey: 'modules.documents.name', descriptionKey: 'modules.documents.description', defaultEnabled: false })
const list: AdminDocuments = {
  sections: [{ id: 1, name: 'Статутні документи' }, { id: 2, name: 'Договори' }],
  documents: [
    { id: 5, sectionId: 1, link: 'https://x.test/documents/aaa', title: 'Статут ОСББ', description: '', date: '2024-03-12', kind: 'pdf', size: 2_200_000, visibility: 'public',
      editions: [
        { id: 12, kind: 'pdf', fileName: 'new.pdf', size: 10, open: '/f/12', addedAt: '2026-12-20T10:00:00Z', current: false, published: false },
        { id: 11, kind: 'pdf', fileName: 'statut.pdf', size: 2_200_000, open: '/f/11', addedAt: '2026-12-10T10:00:00Z', current: true, published: true },
        { id: 10, kind: 'pdf', fileName: 'old.pdf', size: 10, open: '/f/10', addedAt: '2026-11-10T10:00:00Z', current: false, published: true },
      ] },
    { id: 6, sectionId: null, link: 'https://x.test/documents/bbb', title: 'Бланк заяви', description: '', date: '', kind: 'word', size: 20_000, visibility: 'residents',
      editions: [{ id: 13, kind: 'word', fileName: 'blank.docx', size: 20_000, open: '/f/13', addedAt: '2026-12-10T10:00:00Z', current: true, published: true }] },
  ],
}
const routes = { ...adminRoutes, 'GET /admin/modules': { body: [feedModule(), on] }, 'GET /admin/documents': { body: list } }

describe('Documents in the panel', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('groups documents by section, finds them and shows what waits', async () => {
    mockApi(routes)
    const { user } = renderApp('/admin/documents')
    const row = await screen.findByTestId('document-5')
    expect(within(row).getByRole('link', { name: 'Статут ОСББ' })).toHaveAttribute('href', '/f/11')
    expect(within(row).getAllByText(a.waiting).length).toBeGreaterThan(0)
    expect(screen.getByRole('heading', { name: uk.documents.other })).toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'Договори' })).not.toBeInTheDocument()
    await user.type(screen.getByPlaceholderText(uk.documents.search), 'бланк')
    expect(screen.queryByTestId('document-5')).not.toBeInTheDocument()
    expect(screen.getByTestId('document-6')).toBeInTheDocument()
  }, 15000)

  it('adds a document from a file and warns before opening it to everyone', async () => {
    const { calls } = mockApi({ ...routes,
      'POST /admin/documents/files': { status: 201, body: { fileId: 77, fileName: 'budget_2027.pdf', size: 3, kind: 'pdf' } },
      'POST /admin/documents': { status: 201, body: list.documents[0] } })
    const { user } = renderApp('/admin/documents')
    await user.click(await screen.findByRole('button', { name: a.add }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByRole('button', { name: uk.common.add })).toBeDisabled()
    await user.upload(within(dialog).getByLabelText(a.form.choose), new File(['%PDF'], 'budget_2027.pdf', { type: 'application/pdf' }))
    await waitFor(() => expect(within(dialog).getByLabelText(new RegExp(a.form.name))).toHaveValue('budget 2027'))
    expect(within(dialog).queryByText(a.form.publicWarning)).not.toBeInTheDocument()
    await user.click(within(dialog).getByRole('radio', { name: uk.admin.data.visibility.public }))
    expect(within(dialog).getByText(a.form.publicWarning)).toBeInTheDocument()
    await user.click(within(dialog).getByRole('button', { name: uk.common.add }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/documents')[0]?.body).toEqual({
      title: 'budget 2027', section: '', description: '', date: '', visibility: 'public', fileId: 77 }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
  }, 15000)

  it('says why a file is refused', async () => {
    mockApi({ ...routes, 'POST /admin/documents/files': { status: 422, body: { error: { code: 'validation', fields: { file: 'macros' } } } } })
    const { user } = renderApp('/admin/documents')
    await user.click(await screen.findByRole('button', { name: a.add }))
    const dialog = await screen.findByRole('dialog')
    await user.upload(within(dialog).getByLabelText(a.form.choose), new File(['PK'], 'x.docx'))
    expect(await within(dialog).findByText(a.fileError.macros)).toBeInTheDocument()
  }, 15000)

  it('deletes only an earlier file from the history', async () => {
    const { calls } = mockApi({ ...routes, 'DELETE /admin/documents/5/editions/10': { status: 204 } })
    const { user } = renderApp('/admin/documents')
    await user.click(await screen.findByRole('button', { name: a.actions.replace('{{title}}', 'Статут ОСББ') }))
    await user.click(await screen.findByRole('menuitem', { name: new RegExp(a.history.open) }))
    const old = await screen.findByTestId('edition-10')
    expect(within(screen.getByTestId('edition-11')).queryByRole('button')).not.toBeInTheDocument()
    expect(within(screen.getByTestId('edition-12')).queryByRole('button')).not.toBeInTheDocument()
    await user.click(within(old).getByRole('button', { name: uk.common.delete }))
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'DELETE /admin/documents/5/editions/10')).toHaveLength(1))
  }, 15000)

  it('saves the sections in a new order with a new one', async () => {
    const { calls } = mockApi({ ...routes, 'PUT /admin/documents/sections': { body: { sections: [] } } })
    const { user } = renderApp('/admin/documents')
    await user.click(await screen.findByRole('button', { name: new RegExp(a.sections) }))
    const dialog = await screen.findByRole('dialog')
    await user.click(within(dialog).getByRole('button', { name: a.sectionsForm.up.replace('{{name}}', 'Договори') }))
    await user.click(within(dialog).getByRole('button', { name: a.sectionsForm.new }))
    await user.type(within(dialog).getAllByRole('textbox')[2], 'Звіти')
    await user.click(within(dialog).getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/documents/sections')[0]?.body).toEqual({
      sections: [{ id: 2, name: 'Договори' }, { id: 1, name: 'Статутні документи' }, { id: 0, name: 'Звіти' }] }))
  }, 15000)
})

describe('Documents for readers', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
    vi.mocked(replacePage).mockClear()
  })

  const shelf: DocumentShelf = { signIn: true, groups: [{ section: 'Статутні документи', documents: [
    { link: '/documents/aaa', title: 'Статут ОСББ', description: '', date: '2024-03-12', kind: 'pdf', size: 100, visibility: 'public' }] }] }
  const guest = { 'GET /me': { status: 401, body: { error: { code: 'unauthorized' } } } }

  it('lists what a guest may open and offers to sign in for more', async () => {
    mockApi({ ...adminRoutes, ...guest, 'GET /documents': { body: shelf } })
    renderApp('/documents')
    expect(await screen.findByRole('link', { name: /Статут ОСББ/ })).toHaveAttribute('href', '/documents/aaa')
    expect(screen.getByText(uk.documents.signIn)).toBeInTheDocument()
  }, 15000)

  it('opens a residents’ document by its link in place of the page', async () => {
    mockApi({ ...adminRoutes, 'GET /documents/bbb': { body: { ...shelf.groups[0].documents[0], kind: 'word', visibility: 'residents', open: '/api/v1/files/13?sig=1' } } })
    renderApp('/documents/bbb')
    expect(await screen.findByRole('link', { name: uk.documents.download })).toHaveAttribute('href', '/api/v1/files/13?sig=1')
    expect(replacePage).toHaveBeenCalledWith('/api/v1/files/13?sig=1')
  }, 15000)

  it('asks a guest to sign in and comes back to the document', async () => {
    mockApi({ ...adminRoutes, ...guest, 'GET /documents/bbb': { status: 401, body: { error: { code: 'needs_login' } } } })
    const { user } = renderApp('/documents/bbb')
    expect(await screen.findByText(uk.documents.needsLogin)).toBeInTheDocument()
    await user.click(screen.getAllByRole('link', { name: uk.documents.login }).slice(-1)[0])
    await waitFor(() => expect(currentLocation()).toBe('/login?next=%2Fdocuments%2Fbbb'))
    expect(replacePage).not.toHaveBeenCalled()
  }, 15000)
})
