import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { InstalledModuleView } from '../../api/installedModules'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminRoutes, site } from '../../test/fixtures'
import { renderApp } from '../../test/render'
import { choose } from '../../test/select'

const nav = (code: string, icon: string) => ({ code, nav: [{ key: code, path: `/my/${code}`, icon, labelKey: `cabinet.nav.${code}` }] })
const fill = (s: string, v: Record<string, string>) => s.replace(/\{\{(\w+)\}\}/g, (_, k: string) => v[k])

const gate: InstalledModuleView = {
  module: { code: 'gate', version: '1.0.0', name: { uk: 'Шлагбаум' }, description: {}, enabled: true, shadow: false, shadowLabels: [], failures: 0,
    pausedAt: null, pauseReason: '', installedBy: null, installedAt: '2026-12-04T10:00:00Z', updatedAt: '2026-12-04T10:00:00Z' },
  manifest: { code: 'gate', version: '1.0.0', name: { uk: 'Шлагбаум' }, data: {}, settings: {},
    actions: [{ name: 'open', label: { uk: 'Відкрити' }, permission: 'open' }], permissions: [{ key: 'open', name: { uk: 'Відкривати' } }] },
  settings: {}, secretsSet: [], versions: [], data: [], metrics: false,
}

const routes = {
  ...adminRoutes,
  'GET /admin/site': { body: site },
  'GET /modules': { body: [nav('feed', 'news'), nav('polls', 'poll'), nav('questionnaires', 'form'), nav('projects', 'project')] },
  'GET /admin/installed-modules': { body: { items: [gate.module] } },
  'GET /admin/installed-modules/gate': { body: gate },
}

describe('SiteMenuTab', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('chooses the middle button and the order of the rest', async () => {
    const { calls } = mockApi({ ...routes, 'PUT /admin/site/menu': (req: { body: unknown }) => ({ body: { ...site, mobileMenu: req.body } }) })
    const { user } = renderApp('/admin/site?tab=menu')
    const list = await screen.findByTestId('menu-order')
    await within(list).findByText(uk.cabinet.nav.projects)
    // The cabinet is in the middle by default; of the other five, three sit beside it and two go under "More".
    expect(within(list).getAllByText(uk.admin.site.menu.inMore)).toHaveLength(2)
    await choose(user, uk.admin.site.menu.center, uk.cabinet.nav.site)
    await user.click(screen.getByRole('button', { name: fill(uk.admin.site.menu.up, { item: uk.cabinet.nav.polls }) }))
    await user.click(screen.getByRole('button', { name: uk.admin.site.menu.save }))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/site/menu')[0]?.body).toEqual({
      center: 'site', order: ['cabinet', 'polls', 'feed', 'questionnaires', 'projects'],
    }))
    expect(await screen.findByText(uk.admin.site.menu.saved)).toBeInTheDocument()
  })

  it('offers the installed modules\' actions for the middle button', async () => {
    const { calls } = mockApi({ ...routes, 'PUT /admin/site/menu': { body: site } })
    const { user } = renderApp('/admin/site?tab=menu')
    await screen.findByTestId('menu-order')
    await choose(user, uk.admin.site.menu.center, 'Шлагбаум: Відкрити')
    expect(screen.getByText(uk.admin.site.menu.actionHint)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: uk.admin.site.menu.save }))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/site/menu')[0]?.body).toMatchObject({ center: 'action:gate:open' }))
  })
})
