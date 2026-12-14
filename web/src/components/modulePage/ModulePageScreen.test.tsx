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
})
