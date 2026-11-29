import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { AdminModule, SimpleVersion } from '../../api/types'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminRoutes, chat, feedModule, labels, yard } from '../../test/fixtures'
import { renderApp } from '../../test/render'

const pagesModule: AdminModule = {
  code: 'pages', nameKey: 'modules.pages.name', descriptionKey: 'modules.pages.description', enabled: true, defaultEnabled: true,
  updatedAt: null, updatedBy: null,
}

const live: SimpleVersion = {
  id: 12, pageId: 1, status: 'published', edition: 2, note: '', title: { uk: 'Правила чату' }, createdBy: null, createdVia: '',
  updatedBy: null, publishedBy: null, createdAt: '2026-11-27T10:00:00Z', updatedAt: '2026-11-27T10:00:00Z', publishedAt: '2026-11-28T10:00:00Z',
}

const routes = {
  ...adminRoutes,
  'GET /admin/modules': { body: [feedModule(), pagesModule] },
  'GET /admin/chats': { body: [chat(), yard] },
  'GET /admin/labels': { body: labels },
  'GET /admin/simple-pages/1': { body: { page: { id: 1, slug: 'rules', visibility: 'public', createdAt: '', updatedAt: '' }, versions: [live] } },
  'GET /admin/simple-pages/1/send/history': {
    body: [{
      at: '2026-11-28T11:00:00Z', pin: true,
      deliveries: [{ id: 7, chatTitle: 'Our yard', topicTitle: '', labelId: 1, state: 'sent', error: 'pin: not enough rights', sentAt: '2026-11-28T11:00:05Z' }],
    }],
  },
}

describe('SimplePageSendModal', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('sends the page link to labels, pinned by default', async () => {
    const { calls } = mockApi({ ...routes, 'POST /admin/simple-pages/1/send': { body: { destinations: 2 } } })
    const { user } = renderApp('/admin/modules/pages/1')
    await user.click(await screen.findByRole('button', { name: uk.admin.simplePages.send.open }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByRole('textbox', { name: uk.admin.simplePages.send.text })).toHaveValue('Правила чату')
    expect(within(dialog).getByRole('checkbox', { name: uk.admin.simplePages.send.pin })).toBeChecked()
    await user.click(within(dialog).getByRole('combobox', { name: uk.admin.simplePages.send.labels }))
    await user.click(await screen.findByRole('option', { name: 'residents' }))
    await user.click(within(dialog).getByRole('button', { name: uk.admin.simplePages.send.submit }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/simple-pages/1/send')[0]?.body).toEqual({ labelIds: [1], text: 'Правила чату', pin: true }))
    expect(await within(dialog).findByText('Поставлено в чергу: 2')).toBeInTheDocument()
  })

  it('lists earlier sends with a failed pin as a warning', async () => {
    mockApi(routes)
    const { user } = renderApp('/admin/modules/pages/1')
    await user.click(await screen.findByRole('button', { name: uk.admin.simplePages.send.open }))
    const row = await screen.findByTestId('send-delivery-7')
    expect(within(row).getByText('Our yard')).toBeInTheDocument()
    expect(within(row).getByText(uk.admin.feed.deliveries.state.sent)).toBeInTheDocument()
    expect(within(row).getByText(/not enough rights/)).toBeInTheDocument()
  })
})
