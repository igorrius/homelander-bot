import { screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminRoutes, site } from '../../test/fixtures'
import { renderApp } from '../../test/render'

const fileInput = (container: HTMLElement) => container.querySelector('input[type="file"]') as HTMLInputElement
const custom = { ...site, iconUrl: '/site-icon/192.png?v=abc123' }
const t = uk.admin.site.appearance

describe('SiteAppearanceTab', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('uploads a new site icon', async () => {
    const { calls } = mockApi({ ...adminRoutes, 'GET /admin/site': { body: site }, 'GET /site': { body: site },
      'POST /admin/site/icon': { body: custom } })
    const { user, container } = renderApp('/admin/site?tab=appearance')
    expect(await screen.findByRole('tab', { name: uk.admin.site.tabs.appearance })).toHaveAttribute('aria-selected', 'true')
    expect(await screen.findByText(t.default)).toBeInTheDocument()
    expect(screen.getByAltText(t.iconAlt)).toHaveAttribute('src', '/favicon.svg')
    expect(screen.queryByRole('button', { name: t.reset })).toBeNull()

    await user.upload(fileInput(container), new File(['x'], 'logo.png', { type: 'image/png' }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/site/icon')).toHaveLength(1))
    expect(await screen.findByText(t.custom)).toBeInTheDocument()
    expect(screen.getByAltText(t.iconAlt)).toHaveAttribute('src', custom.iconUrl)
  })

  it('explains a refused picture', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/site': { body: site },
      'POST /admin/site/icon': { status: 422, body: { error: { code: 'validation', fields: { file: 'too_small' } } } } })
    const { user, container } = renderApp('/admin/site?tab=appearance')
    await screen.findByText(t.default)
    await user.upload(fileInput(container), new File(['x'], 'tiny.png', { type: 'image/png' }))
    expect(await screen.findByText(t.errors.too_small)).toBeInTheDocument()
  })

  it('goes back to the default icon', async () => {
    const { calls } = mockApi({ ...adminRoutes, 'GET /admin/site': { body: custom },
      'DELETE /admin/site/icon': { body: site } })
    const { user } = renderApp('/admin/site?tab=appearance')
    await user.click(await screen.findByRole('button', { name: t.reset }))
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'DELETE /admin/site/icon')).toHaveLength(1))
    expect(await screen.findByText(t.default)).toBeInTheDocument()
  })
})
