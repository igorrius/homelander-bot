import { screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { AdminModule, SimpleVersionFull } from '../../api/types'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminRoutes, feedModule } from '../../test/fixtures'
import { currentLocation, renderApp } from '../../test/render'

const pagesModule: AdminModule = {
  code: 'pages', nameKey: 'modules.pages.name', descriptionKey: 'modules.pages.description', enabled: true, defaultEnabled: true,
  updatedAt: null, updatedBy: null,
}

const render = (html: string) => ({ html, outline: [{ id: '1', kind: 'item' as const, level: 1, text: 'a' }], warnings: [] })

const draft = (over: Partial<SimpleVersionFull> = {}): SimpleVersionFull => ({
  id: 13, pageId: 1, status: 'draft', edition: null, note: '', title: { uk: 'Правила чату' }, body: { uk: '1. a' },
  render: { uk: render('<ol class="pm-ol"><li id="r-1"><span class="pm-num">1</span> a</li></ol>') },
  createdBy: { id: 1, name: 'Olena Admin' }, createdVia: 'Claude', updatedBy: null, publishedBy: null,
  createdAt: '2026-11-27T10:00:00Z', updatedAt: '2026-11-27T10:00:00Z', publishedAt: null, ...over,
})

const routes = (v: SimpleVersionFull, editions: number[] = []) => ({
  ...adminRoutes,
  'GET /admin/modules': { body: [feedModule(), pagesModule] },
  'GET /admin/simple-pages/versions/13': { body: v },
  'GET /admin/simple-pages/1': {
    body: {
      page: { id: 1, slug: 'rules', visibility: 'public', createdAt: '', updatedAt: '' },
      versions: [v, ...editions.map((e) => ({ ...draft({ id: 100 + e, status: 'archived', edition: e }) }))],
    },
  },
  'POST /admin/simple-pages/render': (req: { body: unknown }) => ({ body: render(`<p>${(req.body as { markdown: string }).markdown}</p>`) }),
})

describe('SimplePageEditor', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('renders a preview once after typing stops', async () => {
    const { calls } = mockApi(routes(draft()))
    const { user } = renderApp('/admin/modules/pages/1/versions/13')
    const text = await screen.findByRole('textbox', { name: uk.admin.simplePages.editor.source })
    expect(screen.getByText(/через Claude/)).toBeInTheDocument()
    await user.type(text, 'xyz')
    await waitFor(() => expect(callsTo(calls, 'POST /admin/simple-pages/render')).toHaveLength(1), { timeout: 2000 })
    expect(callsTo(calls, 'POST /admin/simple-pages/render')[0].body).toEqual({ markdown: '1. axyz' })
    expect(await screen.findByText('1. axyz')).toBeInTheDocument()
  })

  it('saves with the loaded updatedAt and explains a conflict', async () => {
    const { calls } = mockApi({
      ...routes(draft()),
      'PATCH /admin/simple-pages/versions/13': { status: 409, body: { error: { code: 'conflict' } } },
    })
    const { user } = renderApp('/admin/modules/pages/1/versions/13')
    await user.type(await screen.findByRole('textbox', { name: uk.admin.simplePages.editor.source }), '!')
    await user.click(screen.getByRole('button', { name: uk.admin.simplePages.editor.save }))
    expect(await screen.findByText(uk.admin.simplePages.editor.conflict)).toBeInTheDocument()
    expect(callsTo(calls, 'PATCH /admin/simple-pages/versions/13')[0].body).toMatchObject({
      body: { uk: '1. a!' }, updatedAt: '2026-11-27T10:00:00Z',
    })
    expect(screen.getByRole('button', { name: uk.admin.simplePages.editor.reload })).toBeInTheDocument()
  })

  it('names the next edition when publishing and opens the page', async () => {
    const { calls } = mockApi({
      ...routes(draft(), [1, 2]),
      'POST /admin/simple-pages/versions/13/publish': { body: draft({ status: 'published', edition: 3 }) },
    })
    const { user } = renderApp('/admin/modules/pages/1/versions/13')
    await user.click(await screen.findByRole('button', { name: uk.admin.simplePages.editor.publish }))
    expect(await screen.findByText('Опублікувати редакцію 3? Читачі одразу побачать її.')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(currentLocation()).toBe('/admin/modules/pages/1'))
    expect(callsTo(calls, 'POST /admin/simple-pages/versions/13/publish')).toHaveLength(1)
  })

  it('saves unsaved changes before publishing, then opens the page', async () => {
    const { calls } = mockApi({
      ...routes(draft()),
      'PATCH /admin/simple-pages/versions/13': (req) => ({ body: draft({ ...(req.body as object), updatedAt: '2026-11-27T11:00:00Z' }) }),
      // A real server answers after the editor has re-rendered with the saved draft.
      'POST /admin/simple-pages/versions/13/publish': { body: draft({ status: 'published', edition: 1 }), delay: 100 },
    })
    const { user } = renderApp('/admin/modules/pages/1/versions/13')
    await user.type(await screen.findByRole('textbox', { name: uk.admin.simplePages.editor.source }), '!')
    await user.click(screen.getByRole('button', { name: uk.admin.simplePages.editor.publish }))
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(currentLocation()).toBe('/admin/modules/pages/1'))
    expect(callsTo(calls, 'PATCH /admin/simple-pages/versions/13')).toHaveLength(1)
    expect(callsTo(calls, 'POST /admin/simple-pages/versions/13/publish')).toHaveLength(1)
  })

  it('stays on the language tab after saving', async () => {
    mockApi({
      ...routes(draft()),
      'PATCH /admin/simple-pages/versions/13': (req) => ({ body: draft({ ...(req.body as object), updatedAt: '2026-11-27T11:00:00Z' }), delay: 50 }),
    })
    const { user } = renderApp('/admin/modules/pages/1/versions/13')
    await user.click(await screen.findByRole('tab', { name: /English/ }))
    await user.type(screen.getByRole('textbox', { name: uk.admin.simplePages.editor.source }), '1. b')
    await user.click(screen.getByRole('button', { name: uk.admin.simplePages.editor.save }))
    expect(screen.getByRole('textbox', { name: uk.admin.simplePages.editor.source })).toHaveAttribute('readonly')
    await waitFor(() => expect(screen.getByRole('button', { name: uk.admin.simplePages.editor.save })).toBeDisabled())
    expect(screen.getByRole('tab', { name: /English/ })).toHaveAttribute('aria-selected', 'true')
    expect(screen.getByRole('textbox', { name: uk.admin.simplePages.editor.source })).toHaveValue('1. b')
  })

  it('names edition 1 for a first publication', async () => {
    mockApi(routes(draft()))
    const { user } = renderApp('/admin/modules/pages/1/versions/13')
    await user.click(await screen.findByRole('button', { name: uk.admin.simplePages.editor.publish }))
    expect(await screen.findByText(/Опублікувати редакцію 1\?/)).toBeInTheDocument()
  })

  it('shows a published edition read-only', async () => {
    mockApi(routes(draft({ status: 'published', edition: 2 })))
    renderApp('/admin/modules/pages/1/versions/13')
    expect(await screen.findByText(uk.admin.simplePages.editor.readOnly)).toBeInTheDocument()
    expect(screen.getByRole('textbox', { name: uk.admin.simplePages.editor.source })).toHaveAttribute('readonly')
    expect(screen.queryByRole('button', { name: uk.admin.simplePages.editor.save })).not.toBeInTheDocument()
  })

  it('warns about a duplicate item', async () => {
    mockApi(routes(draft({ render: { uk: { ...render('<p>x</p>'), warnings: [{ code: 'duplicate_anchor', anchor: '1' }] } } })))
    renderApp('/admin/modules/pages/1/versions/13')
    expect(await screen.findByText('Пункт 1 трапляється двічі: посилання поведуть на перший.')).toBeInTheDocument()
  })
})
