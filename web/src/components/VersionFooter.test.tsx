import { screen, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../i18n'
import { mockApi } from '../test/api'
import { site } from '../test/fixtures'
import { renderWithProviders } from '../test/render'
import { bugReportUrl } from '../lib/bugReport'
import { VersionFooter } from './VersionFooter'

describe('VersionFooter', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('en')
    mockApi({ 'GET /site': { body: site } })
  })

  it('shows residents the version as text and links only the repository', async () => {
    renderWithProviders(<VersionFooter />)
    const footer = await screen.findByTestId('version-footer')
    expect(footer).toHaveTextContent('homelander-bot · a1b2c3d')
    const links = within(footer).getAllByRole('link')
    expect(links).toHaveLength(1)
    expect(links[0]).toHaveAttribute('href', 'https://github.com/igorrius/homelander-bot')
    expect(links[0]).toHaveAttribute('target', '_blank')
  })

  it('gives admins the build link and a bug report with only the version', async () => {
    renderWithProviders(<VersionFooter admin />)
    const footer = await screen.findByTestId('version-footer')
    expect(within(footer).getByRole('link', { name: /a1b2c3d/ })).toHaveAttribute('href', site.build.url)
    const report = within(footer).getByRole('link', { name: 'Report a bug' })
    expect(report).toHaveAttribute('href', bugReportUrl(site.build))
    const body = new URL(report.getAttribute('href')!).searchParams.get('body')!
    expect(body).toMatch(/^Version: a1b2c3d \(a1b2c3d4e5f6/)
    expect(body).not.toMatch(/Test Community|localhost/)
  })

  it('tells admins about a newer release, and residents never', async () => {
    mockApi({
      'GET /site': { body: site },
      'GET /admin/summary': { body: { pendingApplications: 0, awaitingActivation: 0, activeUsers: 1, disabledUsers: 0, rejectedUsers: 0,
        update: { version: 'v0.4.0', url: 'https://github.com/igorrius/homelander-bot/releases/tag/v0.4.0' } } },
    })
    const { unmount } = renderWithProviders(<VersionFooter admin />)
    const link = await screen.findByTestId('update-available')
    expect(link).toHaveTextContent('v0.4.0 available')
    expect(link).toHaveAttribute('href', 'https://github.com/igorrius/homelander-bot/releases/tag/v0.4.0')
    expect(link).toHaveAttribute('target', '_blank')
    unmount()
    renderWithProviders(<VersionFooter />)
    await screen.findByTestId('version-footer')
    expect(screen.queryByTestId('update-available')).toBeNull()
  })

  it('shows nothing extra when there is no newer release', async () => {
    mockApi({ 'GET /site': { body: site }, 'GET /admin/summary': { body: { pendingApplications: 0, update: null } } })
    renderWithProviders(<VersionFooter admin />)
    await screen.findByTestId('version-footer')
    expect(screen.queryByTestId('update-available')).toBeNull()
  })

  it('links nothing but the repository for a dev build', async () => {
    mockApi({ 'GET /site': { body: { ...site, build: { version: 'dev', commit: '', url: '', repoUrl: site.build.repoUrl } } } })
    renderWithProviders(<VersionFooter admin />)
    const footer = await screen.findByTestId('version-footer')
    expect(footer).toHaveTextContent('homelander-bot · devReport a bug')
    expect(within(footer).getAllByRole('link')).toHaveLength(2)
    expect(bugReportUrl({ version: 'v0.2.0', commit: '', url: '', repoUrl: 'https://x.test/r' })).toContain(encodeURIComponent('Version: v0.2.0\n'))
  })
})
