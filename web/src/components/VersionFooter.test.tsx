import { screen, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../i18n'
import { bugReportUrl } from '../lib/bugReport'
import { mockApi } from '../test/api'
import { site } from '../test/fixtures'
import { renderWithProviders } from '../test/render'
import { AdminVersion, PoweredBy, ReportBugLink, ResidentVersion, VersionFooter } from './VersionFooter'

const summary = { pendingApplications: 0, awaitingActivation: 0, activeUsers: 1, disabledUsers: 0, rejectedUsers: 0 }
const update = { version: 'v0.4.0', url: 'https://github.com/igorrius/homelander-bot/releases/tag/v0.4.0' }

describe('VersionFooter', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('en')
  })

  it('says Powered by Homelander with the version as text and only the repository linked', async () => {
    mockApi({ 'GET /site': { body: site } })
    renderWithProviders(<VersionFooter />)
    const footer = await screen.findByTestId('version-footer')
    expect(footer).toHaveTextContent('Powered by Homelander · a1b2c3d')
    const links = within(footer).getAllByRole('link')
    expect(links).toHaveLength(1)
    expect(links[0]).toHaveAttribute('href', 'https://github.com/igorrius/homelander-bot')
    expect(links[0]).toHaveAttribute('target', '_blank')
    expect(screen.queryByTestId('update-available')).toBeNull()
  })

  it('says Powered by Homelander in Ukrainian too, linked to the original repository', async () => {
    await i18n.changeLanguage('uk')
    mockApi({ 'GET /site': { body: site } })
    renderWithProviders(<PoweredBy />)
    const line = await screen.findByTestId('powered-by')
    expect(line).toHaveTextContent(/^Працює на Homelander$/)
    expect(within(line).getByRole('link', { name: 'Homelander' })).toHaveAttribute('href', site.build.repoUrl)
  })

  it('shows residents the version as plain text, with no update', async () => {
    mockApi({ 'GET /site': { body: site }, 'GET /admin/summary': { body: { ...summary, update } } })
    renderWithProviders(<ResidentVersion />)
    const line = await screen.findByTestId('resident-version')
    expect(line).toHaveTextContent(/^a1b2c3d$/)
    expect(within(line).queryAllByRole('link')).toHaveLength(0)
    expect(screen.queryByTestId('update-available')).toBeNull()
  })

  it('gives admins the build link and a newer release', async () => {
    mockApi({ 'GET /site': { body: site }, 'GET /admin/summary': { body: { ...summary, update } } })
    renderWithProviders(<AdminVersion />)
    const line = await screen.findByTestId('admin-version')
    expect(within(line).getByRole('link', { name: 'a1b2c3d' })).toHaveAttribute('href', site.build.url)
    const link = await screen.findByTestId('update-available')
    expect(link).toHaveTextContent('v0.4.0 available')
    expect(link).toHaveAttribute('href', update.url)
    expect(link).toHaveAttribute('target', '_blank')
  })

  it('shows only the version when there is no newer release, as text for a dev build', async () => {
    mockApi({ 'GET /site': { body: { ...site, build: { version: 'dev', commit: '', url: '', repoUrl: site.build.repoUrl } } },
      'GET /admin/summary': { body: { ...summary, update: null } } })
    renderWithProviders(<AdminVersion />)
    const line = await screen.findByTestId('admin-version')
    expect(line).toHaveTextContent(/^dev$/)
    expect(within(line).queryAllByRole('link')).toHaveLength(0)
  })

  it('reports a bug with only the version', async () => {
    mockApi({ 'GET /site': { body: site } })
    renderWithProviders(<ReportBugLink />)
    const report = await screen.findByRole('link', { name: 'Report a bug' })
    expect(report).toHaveAttribute('href', bugReportUrl(site.build))
    const body = new URL(report.getAttribute('href')!).searchParams.get('body')!
    expect(body).toMatch(/^Version: a1b2c3d \(a1b2c3d4e5f6/)
    expect(body).not.toMatch(/Test Community|localhost/)
    expect(bugReportUrl({ version: 'v0.2.0', commit: '', url: '', repoUrl: 'https://x.test/r' })).toContain(encodeURIComponent('Version: v0.2.0\n'))
  })
})
