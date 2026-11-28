import { screen, waitFor, within } from '@testing-library/react'
import { identityToRecipient } from 'age-encryption'
import { beforeEach, describe, expect, it } from 'vitest'
import type { BackupRun, BackupStatus } from '../../api/backup'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminRoutes } from '../../test/fixtures'
import { renderApp } from '../../test/render'
import { choose } from '../../test/select'

const key = 'age1ql3z7hjy54pw3hyww5ayyfg7zqgvc7w3j2elw8zmrj2kg5sfn9aqmcac8p'

function run(over: Partial<BackupRun> = {}): BackupRun {
  return {
    id: 1, startedAt: '2026-11-28T03:00:00Z', finishedAt: '2026-11-28T03:00:01Z', trigger: 'schedule', status: 'ok',
    file: 'homelander-20261128T030000Z.db.age', size: 2048, encrypted: true, destinations: [{ name: 'local', ok: true, error: '' }],
    error: '', ...over,
  }
}

function status(over: Partial<BackupStatus> = {}, settings: Partial<BackupStatus['settings']> = {}): BackupStatus {
  return {
    settings: { enabled: true, everyHours: 24, atHour: 3, keepDaily: 7, keepWeekly: 4, keepMonthly: 6, publicKey: '', ...settings },
    dir: '/data/backups', disabledByEnv: false, runs: [], lastSuccessAt: null, nextAt: '2026-11-29T03:00:00Z', stale: true, ...over,
  }
}

const ok = status({ runs: [run()], lastSuccessAt: '2026-11-28T03:00:00Z', stale: false }, { publicKey: key })

describe('BackupsPage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('is in the settings menu', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/backup': { body: ok } })
    renderApp('/admin/backups')
    expect(await screen.findByRole('link', { name: new RegExp(uk.admin.nav.backups) })).toHaveAttribute('href', '/admin/backups')
  })

  it('shows a healthy encrypted setup in its tabs', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/backup': { body: ok } })
    const { user } = renderApp('/admin/backups')
    expect(await screen.findByText(uk.admin.backups.health.ok)).toBeInTheDocument()
    expect(screen.getByText(uk.admin.backups.health.encrypted)).toBeInTheDocument()
    expect(screen.getByText('/data/backups')).toBeInTheDocument()
    expect(screen.queryByText(uk.admin.backups.local.plain)).not.toBeInTheDocument()
    await user.click(screen.getByRole('tab', { name: uk.admin.backups.tabs.encryption }))
    expect(await screen.findByText(key)).toBeInTheDocument()
    await user.click(screen.getByRole('tab', { name: uk.admin.backups.tabs.runs }))
    expect((await screen.findAllByText('homelander-20261128T030000Z.db.age')).length).toBeGreaterThan(0)
    expect(screen.getAllByText(uk.admin.backups.runs.statuses.ok).length).toBeGreaterThan(0)
  })

  it('warns when nothing succeeded and shows the last error', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/backup': { body: status({ runs: [run({ status: 'failed', file: '', size: 0, error: 'disk full' })] }) } })
    renderApp('/admin/backups')
    expect(await screen.findByText(uk.admin.backups.never)).toBeInTheDocument()
    expect(screen.getAllByText('disk full').length).toBeGreaterThan(0)
    expect(screen.getByText(uk.admin.backups.health.stale)).toBeInTheDocument()
    expect(screen.getByText(uk.admin.backups.health.plain)).toBeInTheDocument()
  })

  it('creates a key in the browser and sends only the public key', async () => {
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/backup': { body: status() },
      'PUT /admin/backup/settings': (req) => ({ body: status({}, req.body as BackupStatus['settings']) }),
    })
    const { user } = renderApp('/admin/backups?tab=encryption')
    await user.click(await screen.findByRole('button', { name: uk.admin.backups.key.create }))
    const dialog = await screen.findByRole('dialog')
    const privateKey = (await within(dialog).findByText(/^AGE-SECRET-KEY-1/)).textContent ?? ''
    const use = within(dialog).getByRole('button', { name: uk.admin.backups.key.use })
    expect(use).toBeDisabled()
    await user.click(within(dialog).getByRole('checkbox', { name: uk.admin.backups.key.savedIt }))
    await user.click(use)
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/backup/settings')).toHaveLength(1))
    const sent = callsTo(calls, 'PUT /admin/backup/settings')[0].body as BackupStatus['settings']
    expect(sent.publicKey).toBe(await identityToRecipient(privateKey))
    expect(JSON.stringify(calls)).not.toContain('AGE-SECRET-KEY')
    expect(await screen.findByText(sent.publicKey)).toBeInTheDocument()
  })

  it('checks a pasted private key locally', async () => {
    const { calls } = mockApi({ ...adminRoutes, 'GET /admin/backup': { body: ok } })
    const { user } = renderApp('/admin/backups?tab=encryption')
    await user.click(await screen.findByRole('button', { name: uk.admin.backups.key.checkOpen }))
    await user.type(screen.getByRole('textbox', { name: new RegExp(uk.admin.backups.key.checkLabel) }), 'AGE-SECRET-KEY-1WRONG')
    await user.click(screen.getByRole('button', { name: uk.admin.backups.key.check }))
    expect(await screen.findByText(uk.admin.backups.key.noMatch)).toBeInTheDocument()
    expect(calls.every((c) => c.method === 'GET')).toBe(true)
  })

  it('saves the schedule and keeps the key', async () => {
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/backup': { body: ok },
      'PUT /admin/backup/settings': (req) => ({ body: status({}, req.body as BackupStatus['settings']) }),
    })
    const { user } = renderApp('/admin/backups')
    expect(await screen.findByRole('button', { name: uk.common.save })).toBeDisabled()
    await choose(user, uk.admin.backups.schedule.every, uk.admin.backups.schedule.every12)
    await user.click(screen.getByRole('button', { name: uk.common.save }))
    await waitFor(() =>
      expect(callsTo(calls, 'PUT /admin/backup/settings')[0]?.body).toEqual({ ...ok.settings, everyHours: 12 }),
    )
  })

  it('runs a backup now', async () => {
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/backup': { body: ok },
      'POST /admin/backup/run': { status: 202 },
    })
    const { user } = renderApp('/admin/backups')
    await user.click(await screen.findByRole('button', { name: uk.admin.backups.runNow }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/backup/run')).toHaveLength(1))
  })
})

describe('Overview backup warning', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('warns when backups are off', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/backup': { body: status({}, { enabled: false }) } })
    renderApp('/admin')
    expect(await screen.findByText(uk.admin.overview.backup.offTitle)).toBeInTheDocument()
  })

  it('says nothing when backups are healthy', async () => {
    const { calls } = mockApi({ ...adminRoutes, 'GET /admin/backup': { body: ok } })
    renderApp('/admin')
    await screen.findByText(uk.admin.overview.stats.pending)
    await waitFor(() => expect(callsTo(calls, 'GET /admin/backup').length).toBeGreaterThan(0))
    expect(screen.queryByText(uk.admin.overview.backup.staleTitle)).not.toBeInTheDocument()
    expect(screen.queryByText(uk.admin.overview.backup.offTitle)).not.toBeInTheDocument()
  })
})
