import { screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { SiteSettingsView } from '../../api/admin'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminRoutes, site } from '../../test/fixtures'
import { renderApp } from '../../test/render'

const view: SiteSettingsView = {
  published: true,
  fields: [
    { key: 'holiday', type: 'period', label: { uk: 'Святкова тема', en: 'Holiday theme' } },
    { key: 'accent', type: 'color', label: { uk: 'Колір', en: 'Color' } },
  ],
  values: { holiday: { mode: 'off' }, accent: '#1c7ed6' },
}
const routes = { ...adminRoutes, 'GET /admin/site': { body: site }, 'GET /admin/pages': { body: [] } }

describe('SiteSettingsTab', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('draws the site settings and saves a period by dates, every year', async () => {
    const { calls } = mockApi({ ...routes, 'GET /admin/site/settings': { body: view }, 'PUT /admin/site/settings': { body: view } })
    const { user } = renderApp('/admin/site?tab=settings')
    expect(await screen.findByText('Святкова тема')).toBeInTheDocument()
    await user.click(screen.getByText(uk.admin.settings.period.dates))
    await user.click(screen.getByRole('checkbox', { name: uk.admin.settings.period.yearly }))
    const [from, to] = [screen.getByLabelText(uk.admin.installed.from), screen.getByLabelText(uk.admin.installed.to)]
    await user.type(from, '2026-12-20')
    await user.type(to, '2027-01-10')
    await user.click(screen.getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/site/settings')).toHaveLength(1))
    expect(callsTo(calls, 'PUT /admin/site/settings')[0].body).toEqual({
      values: { holiday: { mode: 'dates', yearly: true, from: '12-20', to: '01-10' }, accent: '#1c7ed6' },
    })
  })

  it('says when the published site has no settings', async () => {
    mockApi({ ...routes, 'GET /admin/site/settings': { body: { published: true, fields: [], values: {} } } })
    renderApp('/admin/site?tab=settings')
    expect(await screen.findByText(uk.admin.site.settings.none, { exact: false })).toBeInTheDocument()
  })
})
