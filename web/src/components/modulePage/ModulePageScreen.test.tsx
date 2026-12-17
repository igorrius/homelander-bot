import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { MyPage, PageContent } from '../../api/modulePages'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { admin, adminRoutes, residentRoutes } from '../../test/fixtures'
import { renderApp } from '../../test/render'
import { withModulePages, workGroups } from '../../pages/admin/adminNav'
import { pageSections } from '../../cabinet/sections'
import { menuPages } from './pageKit'

const journal: MyPage = { module: 'board', moduleName: { en: 'Board' }, name: 'journal', title: { en: 'Board decisions' }, icon: 'gavel',
  surfaces: ['admin', 'cabinet', 'bot'], adminGroup: 'affairs', card: false }

const content: PageContent = {
  title: 'Board decisions',
  blocks: [
    { type: 'stats', items: [{ label: 'Open', value: '2' }] },
    { type: 'tabs', items: [{ label: 'Open tab', arg: '' }, { label: 'Closed tab', arg: 'closed' }] },
    { type: 'table', columns: [{ key: 'q', label: 'Question' }], rows: [{ cells: { q: 'Roof repair' }, buttons: [{ label: 'Close', call: 'close', arg: '7', confirm: 'Close it?' }] }] },
    { type: 'buttons', buttons: [{ label: 'New question', form: 'question', style: 'primary' }] },
  ],
}

const form = {
  form: { module: 'board', name: 'question', title: { en: 'New question' }, fields: [
    { key: 'title', type: 'text', label: { en: 'Title' }, required: true },
    { key: 'reporter', type: 'person', permission: 'vote', label: { en: 'Reporter' } },
  ], people: { vote: [{ id: 5, name: 'Olena K.' }] } },
  values: {},
}

describe('module pages', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('puts an admin page in its menu group and a cabinet page among the sections', () => {
    const affairs = withModulePages(workGroups, [journal], 'en').find((g) => g.label === 'admin.navGroup.affairs')
    expect(affairs?.items.at(-1)).toMatchObject({ to: '/admin/m/board/journal', text: 'Board decisions' })
    expect(pageSections([journal], 'en')).toMatchObject([{ key: 'page:board:journal', to: '/my/m/board/journal', label: 'Board decisions' }])
    expect(pageSections([{ ...journal, surfaces: ['admin'] }], 'en')).toEqual([])
  })

  it('draws the blocks in the cabinet, runs a call after confirming and sends a form', async () => {
    const { calls } = mockApi({
      ...residentRoutes,
      'GET /me/pages': { body: [journal] },
      'GET /me/pages/board/journal': { body: content },
      'POST /me/pages/board/journal/call': { body: { ok: true, text: 'Closed 7' } },
      'POST /me/forms/board/question/open': { body: form },
      'POST /me/forms/board/question': { body: { ok: true, text: 'Added' } },
    })
    const { user } = renderApp('/my/m/board/journal')
    const page = await screen.findByTestId('module-page')
    expect(await within(page).findByText('Roof repair')).toBeInTheDocument()
    expect(within(page).getByRole('heading', { name: 'Board decisions' })).toBeInTheDocument()
    // A first tab with an empty arg is the active one (Mantine refuses an empty tab value).
    expect(within(page).getByRole('tab', { name: 'Open tab' })).toHaveAttribute('aria-selected', 'true')

    await user.click(within(page).getByRole('button', { name: 'Close' }))
    expect(await screen.findByText('Close it?')).toBeInTheDocument()
    await user.click(await screen.findByRole('button', { name: uk.modulePage.yes }))
    expect(await screen.findByText('Closed 7')).toBeInTheDocument()
    expect(callsTo(calls, 'POST /me/pages/board/journal/call')[0].body).toMatchObject({ call: 'close', arg: '7', surface: 'cabinet' })

    await user.click(screen.getByRole('button', { name: 'New question' }))
    await user.type(await screen.findByLabelText(/Title/), 'Lift')
    await user.click(screen.getByRole('button', { name: uk.modulePage.submit }))
    await waitFor(() => expect(callsTo(calls, 'POST /me/forms/board/question')).toHaveLength(1))
    expect(callsTo(calls, 'POST /me/forms/board/question')[0].body).toMatchObject({ values: { title: 'Lift' }, surface: 'cabinet' })
    expect(await screen.findByText('Added')).toBeInTheDocument()
  })

  it('lists the page in the admin menu and says when the module refuses', async () => {
    mockApi({
      ...adminRoutes,
      'GET /me': { body: admin },
      'GET /me/pages': { body: [journal] },
      'GET /me/pages/board/journal': { status: 403, body: { error: { code: 'page_forbidden' } } },
    })
    renderApp('/admin/m/board/journal')
    expect(await screen.findByRole('link', { name: 'Board decisions' })).toHaveAttribute('href', '/admin/m/board/journal')
    expect(await screen.findByText(uk.errors.page_forbidden)).toBeInTheDocument()
  }, 20_000)

  it('shows staff the module and its version: a mark with the count on the menu item, a line under the page', async () => {
    mockApi({
      ...adminRoutes,
      'GET /me': { body: admin },
      'GET /me/pages': { body: [{ ...journal, badge: 3, moduleVersion: '1.2.0' }] },
      'GET /me/pages/board/journal': { body: content },
    })
    renderApp('/admin/m/board/journal')
    const item = await screen.findByRole('link', { name: /^Board decisions/ })
    expect(within(item).getByTestId('module-mark-board')).toBeInTheDocument()
    expect(item.textContent).toContain('3')
    const source = await screen.findByTestId('module-source')
    expect(source.textContent).toBe(i18n.t('admin.moduleMark.source', { name: 'Board', version: '1.2.0' }))
    expect(within(source).getByRole('link')).toHaveAttribute('href', '/admin/modules/installed/board')
    expect(withModulePages(workGroups, [{ ...journal, badge: 3 }], 'en').find((g) => g.label === 'admin.navGroup.affairs')?.items.at(-1))
      .toMatchObject({ count: 3, fromModule: { code: 'board', name: 'Board' } })
  }, 20_000)

  it('never shows residents which module drew a page (the server sends them no version)', async () => {
    mockApi({
      ...residentRoutes,
      'GET /me/pages': { body: [journal] },
      'GET /me/pages/board/journal': { body: content },
    })
    renderApp('/my/m/board/journal')
    expect(await screen.findByText('Roof repair')).toBeInTheDocument()
    expect(screen.queryByTestId('module-source')).toBeNull()
  }, 20_000)

  it('leaves a sub-page out of menus while its parent is there', () => {
    const question: MyPage = { ...journal, name: 'question', title: { en: 'Question' }, parent: 'journal' }
    expect(menuPages([journal, question], 'cabinet').map((p) => p.name)).toEqual(['journal'])
    expect(menuPages([question], 'cabinet').map((p) => p.name)).toEqual(['question'])
  })

  it('draws nested layout: crumbs to the parent, sections, a searchable table with ticks, local tabs, icons', async () => {
    const question: MyPage = { ...journal, name: 'question', title: { en: 'Question' }, parent: 'journal' }
    const nested = {
      title: 'Question 12', subtitle: 'Roof', badge: { text: 'open', tone: 'success' as const },
      icons: { star: [['path', { d: 'M12 2l3 7h7l-5.5 4 2 7-6.5-4.5-6.5 4.5 2-7-5.5-4h7z' }]] },
      blocks: [
        { type: 'section', title: 'Votes', icon: 'star', children: [
          { type: 'table', search: 'true', columns: [{ key: 'who', label: 'Who' }, { key: 'v', label: 'Vote' }],
            select: { actions: [{ label: 'Remind', call: 'remind' }] },
            rows: [{ id: '7', cells: { who: 'Anna', v: { text: 'yes', badge: true, tone: 'success' } } }, { id: '8', cells: { who: 'Petro', v: 'no' } }] },
        ] },
        { type: 'tabs', items: [{ label: 'Text', children: [{ type: 'text', text: 'Minutes here' }] }, { label: 'Files', count: 2, children: [{ type: 'empty', text: 'No files' }] }] },
      ],
    }
    const { calls } = mockApi({
      ...residentRoutes,
      'GET /me/pages': { body: [journal, question] },
      'GET /me/pages/board/question': { body: nested },
      'POST /me/pages/board/question/call': { body: { ok: true, text: 'Reminded' } },
    })
    const { user } = renderApp('/my/m/board/question?arg=12')
    const page = await screen.findByTestId('module-page')
    expect(await within(page).findByRole('heading', { name: 'Question 12' })).toBeInTheDocument()
    expect(within(page).getByRole('button', { name: 'Board decisions' })).toBeInTheDocument()
    expect(page.querySelector('.tabler-icon-star')).not.toBeNull()

    await user.type(within(page).getByRole('textbox', { name: uk.modulePage.search }), 'pet')
    expect(within(page).queryByText('Anna')).toBeNull()
    await user.clear(within(page).getByRole('textbox', { name: uk.modulePage.search }))
    await user.click(within(page).getByRole('checkbox', { name: 'Anna' }))
    await user.click(within(page).getByRole('checkbox', { name: 'Petro' }))
    await user.click(within(page).getByRole('button', { name: 'Remind' }))
    await waitFor(() => expect(callsTo(calls, 'POST /me/pages/board/question/call')).toHaveLength(1))
    expect(callsTo(calls, 'POST /me/pages/board/question/call')[0].body).toMatchObject({ call: 'remind', arg: '7,8' })

    expect(within(page).getByText('Minutes here')).toBeInTheDocument()
    await user.click(within(page).getByRole('tab', { name: /Files/ }))
    expect(await within(page).findByText('No files')).toBeInTheDocument()
  }, 20_000)
})
