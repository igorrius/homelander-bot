import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { AdminModule, SimplePageItem, SimpleVersion } from '../../api/types'
import { i18n } from '../../i18n'
import { suggestSlug } from '../../lib/slug'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminRoutes, chat, feedModule, yard } from '../../test/fixtures'
import { currentLocation, renderApp } from '../../test/render'

const pagesModule = (over: Partial<AdminModule> = {}): AdminModule => ({
  code: 'pages', nameKey: 'modules.pages.name', descriptionKey: 'modules.pages.description', enabled: true, defaultEnabled: true,
  updatedAt: null, updatedBy: null, ...over,
})

const item = (over: Partial<SimplePageItem> = {}): SimplePageItem => ({
  id: 1, slug: 'rules', visibility: 'public', title: 'Правила чату', createdAt: '2026-11-27T10:00:00Z', updatedAt: '2026-11-28T10:00:00Z',
  live: { edition: 3, publishedAt: '2026-11-28T10:00:00Z' }, drafts: 1, ...over,
})

const version = (over: Partial<SimpleVersion> = {}): SimpleVersion => ({
  id: 10, pageId: 1, status: 'draft', edition: null, note: '', title: { uk: 'Правила чату' }, createdBy: { id: 1, name: 'Olena Admin' },
  createdVia: '', updatedBy: null, publishedBy: null, createdAt: '2026-11-27T10:00:00Z', updatedAt: '2026-11-27T10:00:00Z', publishedAt: null,
  ...over,
})

const routes = {
  ...adminRoutes,
  'GET /admin/modules': { body: [feedModule(), pagesModule()] },
  'GET /admin/simple-pages': { body: [item(), item({ id: 2, slug: 'contacts', title: 'Контакти', visibility: 'residents', live: null, drafts: 1 })] },
}

const pageRoutes = (versions: SimpleVersion[]) => ({
  ...routes,
  'GET /admin/simple-pages/1': { body: { page: { id: 1, slug: 'rules', visibility: 'public', createdAt: '', updatedAt: '' }, versions } },
})

const published = version({ id: 12, status: 'published', edition: 2, publishedAt: '2026-11-28T10:00:00Z', publishedBy: { id: 1, name: 'Olena Admin' }, note: 'parking' })
const archived = version({ id: 11, status: 'archived', edition: 1, publishedAt: '2026-11-20T10:00:00Z' })
const draft = version({ id: 13, createdVia: 'Claude' })

describe('suggestSlug', () => {
  it('transliterates a Ukrainian title', () => {
    expect(suggestSlug('Правила чату')).toBe('pravyla-chatu')
    expect(suggestSlug('  Корисні контакти — 2027! ')).toBe('korysni-kontakty-2027')
    expect(suggestSlug('Щоденник Їжака')).toBe('shchodennyk-izhaka')
    expect(suggestSlug('x'.repeat(80))).toHaveLength(63)
  })
})

describe('Simple pages admin', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('lists pages with their edition, drafts and address', async () => {
    mockApi(routes)
    renderApp('/admin/modules/pages')
    const row = await screen.findByTestId('simple-page-1')
    expect(within(row).getByRole('link', { name: 'Правила чату' })).toHaveAttribute('href', '/admin/modules/pages/1')
    expect(within(row).getByText('/p/rules')).toBeInTheDocument()
    expect(within(row).getByText(/Редакція 3/)).toBeInTheDocument()
    expect(within(row).getByText('Чернеток: 1')).toBeInTheDocument()
    expect(within(screen.getByTestId('simple-page-2')).getByText(uk.admin.simplePages.state.draftOnly)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: uk.admin.nav.simplePages })).toHaveAttribute('data-active')
  })

  it('explains an empty list', async () => {
    mockApi({ ...routes, 'GET /admin/simple-pages': { body: [] } })
    renderApp('/admin/modules/pages')
    expect(await screen.findByText(uk.admin.simplePages.empty)).toBeInTheDocument()
  })

  it('shows the turned-off card while the module is off', async () => {
    const { calls } = mockApi({ ...routes, 'GET /admin/modules': { body: [feedModule(), pagesModule({ enabled: false })] } })
    renderApp('/admin/modules/pages')
    expect(await screen.findByText(uk.admin.moduleOff.title)).toBeInTheDocument()
    expect(callsTo(calls, 'GET /admin/simple-pages')).toHaveLength(0)
    expect(screen.queryByRole('link', { name: uk.admin.nav.simplePages })).not.toBeInTheDocument()
  })

  it('creates a page with a suggested address and opens its draft', async () => {
    const { calls } = mockApi({
      ...routes,
      'POST /admin/simple-pages': { status: 201, body: { page: { id: 5, slug: 'pravyla-chatu' }, draftId: 50 } },
    })
    const { user } = renderApp('/admin/modules/pages')
    await user.click(await screen.findByRole('button', { name: uk.admin.simplePages.newPage }))
    await user.type(screen.getByLabelText(new RegExp(uk.admin.simplePages.new.pageTitle)), 'Правила чату')
    expect(screen.getByLabelText(new RegExp(uk.admin.simplePages.new.slug))).toHaveValue('pravyla-chatu')
    await user.click(screen.getByRole('button', { name: uk.admin.simplePages.new.create }))
    await waitFor(() => expect(currentLocation()).toBe('/admin/modules/pages/5/versions/50'))
    expect(callsTo(calls, 'POST /admin/simple-pages')[0].body).toEqual({ slug: 'pravyla-chatu', visibility: 'residents', title: { uk: 'Правила чату' } })
  })

  it('shows a reserved address under the field', async () => {
    mockApi({
      ...routes,
      'POST /admin/simple-pages': { status: 422, body: { error: { code: 'validation', fields: { slug: 'reserved_page_name' } } } },
    })
    const { user } = renderApp('/admin/modules/pages')
    await user.click(await screen.findByRole('button', { name: uk.admin.simplePages.newPage }))
    await user.type(screen.getByLabelText(new RegExp(uk.admin.simplePages.new.pageTitle)), 'Admin')
    await user.click(screen.getByRole('button', { name: uk.admin.simplePages.new.create }))
    expect(await screen.findByText(uk.validation.reserved_page_name)).toBeInTheDocument()
  })

  it('shows the live edition and unpublishes after a confirmation', async () => {
    const { calls } = mockApi({ ...pageRoutes([draft, published, archived]), 'POST /admin/simple-pages/1/unpublish': { status: 204 } })
    const { user } = renderApp('/admin/modules/pages/1')
    expect(await screen.findByText('Редакція 2')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: uk.admin.simplePages.live.open })).toHaveAttribute('href', '/p/rules')
    await user.click(screen.getByRole('button', { name: uk.admin.simplePages.live.unpublish }))
    await user.click(screen.getByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/simple-pages/1/unpublish')).toHaveLength(1))
  })

  it('says when nothing is published', async () => {
    mockApi(pageRoutes([draft]))
    renderApp('/admin/modules/pages/1')
    expect(await screen.findByText(uk.admin.simplePages.live.none)).toBeInTheDocument()
  })

  it('lists drafts with the agent that wrote them', async () => {
    mockApi(pageRoutes([draft, published]))
    const { user } = renderApp('/admin/modules/pages/1')
    await user.click(await screen.findByRole('tab', { name: uk.admin.simplePages.tabs.drafts }))
    const link = await screen.findByRole('link', { name: 'Чернетка №13' })
    expect(link).toHaveAttribute('href', '/admin/modules/pages/1/versions/13')
    expect(screen.getByText(/через Claude/)).toBeInTheDocument()
  })

  it('publishes an archived edition again after a confirmation', async () => {
    const { calls } = mockApi({ ...pageRoutes([published, archived]), 'POST /admin/simple-pages/versions/11/publish': { body: { ...archived, status: 'published' } } })
    const { user } = renderApp('/admin/modules/pages/1?tab=history')
    const row = await screen.findByTestId('edition-1')
    expect(within(screen.getByTestId('edition-2')).queryByRole('button', { name: uk.admin.simplePages.history.republish })).not.toBeInTheDocument()
    await user.click(within(row).getByRole('button', { name: uk.admin.simplePages.history.republish }))
    expect(screen.getByText(/Зробити редакцію 1 чинною знову/)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/simple-pages/versions/11/publish')).toHaveLength(1))
  })

  it('freezes the address after the first publication', async () => {
    mockApi(pageRoutes([published]))
    renderApp('/admin/modules/pages/1?tab=settings')
    expect(await screen.findByLabelText(new RegExp(uk.admin.simplePages.new.slug))).toBeDisabled()
    expect(screen.getByText(uk.admin.simplePages.pageSettings.slugFrozen)).toBeInTheDocument()
  })

  it('saves the default rules page and a topic override', async () => {
    const { calls } = mockApi({
      ...routes,
      'GET /admin/chats': { body: [chat(), yard] },
      'GET /admin/simple-pages/settings': { body: { defaultRulesPageId: null, rulesOverrides: [] } },
      'PUT /admin/simple-pages/settings': (req) => ({ body: req.body }),
    })
    const { user } = renderApp('/admin/modules/pages/settings')
    await user.click(await screen.findByRole('combobox', { name: uk.admin.simplePages.rules.default }))
    await user.click(await screen.findByRole('option', { name: /Правила чату/ }))
    const topic = screen.getByTestId('override-2-21')
    await user.click(within(topic).getByRole('combobox'))
    await user.click(await screen.findByRole('option', { name: /Правила чату/ }))
    await user.click(screen.getByRole('button', { name: uk.common.save }))
    await waitFor(() =>
      expect(callsTo(calls, 'PUT /admin/simple-pages/settings')[0]?.body).toEqual({
        defaultRulesPageId: 1, rulesOverrides: [{ chatId: 2, topicId: 21, pageId: 1 }],
      }),
    )
    // Only accepted chats are offered.
    expect(screen.queryByText('log')).not.toBeInTheDocument()
  })
})
