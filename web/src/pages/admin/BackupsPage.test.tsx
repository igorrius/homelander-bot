import { screen, waitFor, within } from '@testing-library/react'
import { identityToRecipient } from 'age-encryption'
import { beforeEach, describe, expect, it } from 'vitest'
import type { BackupRun, BackupStatus } from '../../api/backup'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminRoutes as baseRoutes, labels } from '../../test/fixtures'

const adminRoutes = { ...baseRoutes, 'GET /admin/labels': { body: labels } }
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
    settings: { enabled: true, everyHours: 24, atHour: 3, keepDaily: 7, keepWeekly: 4, keepMonthly: 6, publicKey: '', s3Enabled: true, telegramLabelId: 0, telegramEvery: 'day', ...settings },
    dir: '/data/backups', s3: null, telegram: null, disabledByEnv: false, runs: [], lastSuccessAt: null, nextAt: '2026-11-29T03:00:00Z', stale: true, partial: false, ...over,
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
    await user.click(screen.getByRole('tab', { name: uk.admin.backups.tabs.storage }))
    expect(await screen.findByText('/data/backups')).toBeInTheDocument()
    expect(screen.queryByText(uk.admin.backups.local.plain)).not.toBeInTheDocument()
    expect(screen.getByText(/BACKUP_S3_ENDPOINT/)).toBeInTheDocument()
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

  it('shows the S3 storage without keys and tests it', async () => {
    const s3 = { endpoint: 'https://s3.example.com', region: '', bucket: 'test-bucket', prefix: 'community/', keysSet: true }
    const copied = run({ destinations: [{ name: 'local', ok: true, error: '' }, { name: 's3', ok: true, error: '' }] })
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/backup': { body: { ...ok, s3, runs: [copied] } },
      'POST /admin/backup/s3/test': { body: { ok: false, error: 'S3 upload: Access Denied. (AccessDenied)' } },
      'PUT /admin/backup/settings': (req) => ({ body: { ...ok, s3, settings: req.body } }),
    })
    const { user } = renderApp('/admin/backups?tab=storage')
    expect(await screen.findByText('test-bucket')).toBeInTheDocument()
    expect(screen.getByText(uk.admin.backups.s3.keysSet)).toBeInTheDocument()
    expect(screen.queryByText(uk.admin.backups.s3.needsKey)).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: uk.admin.backups.s3.test }))
    expect(await screen.findByText(/AccessDenied/)).toBeInTheDocument()
    await user.click(screen.getByRole('switch', { name: uk.admin.backups.s3.enabled }))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/backup/settings')[0]?.body).toEqual({ ...ok.settings, s3Enabled: false }))
  })

  it('shows where the stored files are and warns that they share S3 with their copies', async () => {
    const s3 = { endpoint: 'https://s3.example.com', region: '', bucket: 'test-bucket', prefix: '', keysSet: true }
    const files = { inS3: true, server: 3, s3: 9, pending: 3, moving: true, lastError: '' }
    mockApi({ ...adminRoutes, 'GET /admin/backup': { body: { ...ok, s3, files } } })
    renderApp('/admin/backups?tab=storage')
    expect(await screen.findByText(uk.admin.backups.s3.files.title)).toBeInTheDocument()
    const box = screen.getByTestId('files-place')
    expect(within(box).getByText(uk.admin.backups.s3.files.inS3)).toBeInTheDocument()
    expect(within(box).getByText('9 в S3, 3 на сервері')).toBeInTheDocument()
    expect(within(box).getByText(uk.admin.backups.s3.files.movingToS3.replace('{{count}}', '3'))).toBeInTheDocument()
    expect(within(box).getByText(uk.admin.backups.s3.files.onePlace)).toBeInTheDocument()
    expect(within(box).getByText(uk.admin.backups.s3.files.plain)).toBeInTheDocument()
  })

  it('says S3 needs an encryption key', async () => {
    const s3 = { endpoint: 'https://s3.example.com', region: 'auto', bucket: 'test-bucket', prefix: '', keysSet: true }
    const partial = run({ status: 'partial', encrypted: false, error: 's3: not sent: backups are not encrypted',
      destinations: [{ name: 'local', ok: true, error: '' }, { name: 's3', ok: false, error: 'not sent' }] })
    mockApi({ ...adminRoutes, 'GET /admin/backup': { body: status({ s3, runs: [partial], stale: false, partial: true, lastSuccessAt: partial.startedAt }) } })
    const { user } = renderApp('/admin/backups?tab=storage')
    expect(await screen.findByText(uk.admin.backups.s3.needsKey)).toBeInTheDocument()
    expect(screen.getByText(uk.admin.backups.lastPartial.replace(/ \(.*/, ''), { exact: false })).toBeInTheDocument()
    expect(screen.getByText(uk.admin.backups.health.partial)).toBeInTheDocument()
    expect(screen.getByText(uk.admin.backups.notSentPlain)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: uk.admin.backups.s3.toKey }))
    expect(await screen.findByRole('button', { name: uk.admin.backups.key.create })).toBeInTheDocument()
  })

  it('picks a label and frequency for Telegram', async () => {
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/backup': { body: ok },
      'PUT /admin/backup/settings': (req) => ({
        body: { ...ok, settings: req.body, telegram: { labelId: 2, labelName: 'journal', places: 1, kept: false } },
      }),
    })
    const { user } = renderApp('/admin/backups?tab=storage')
    await choose(user, uk.admin.backups.telegram.label, 'journal')
    await choose(user, uk.admin.backups.telegram.every, uk.admin.backups.telegram.everyweek)
    await user.click(screen.getAllByRole('button', { name: uk.common.save }).at(-1)!)
    await waitFor(() =>
      expect(callsTo(calls, 'PUT /admin/backup/settings')[0]?.body).toEqual({ ...ok.settings, telegramLabelId: 2, telegramEvery: 'week' }),
    )
    expect(await screen.findByText(uk.admin.backups.telegram.places.replace('{{count}}', '1'))).toBeInTheDocument()
  })

  it('warns when the Telegram label reaches nobody or there is no key', async () => {
    const body = status({ telegram: { labelId: 1, labelName: 'residents', places: 0, kept: false } }, { telegramLabelId: 1 })
    mockApi({ ...adminRoutes, 'GET /admin/backup': { body } })
    renderApp('/admin/backups?tab=storage')
    expect(await screen.findByText(uk.admin.backups.telegram.noPlaces)).toBeInTheDocument()
    expect(screen.getByText(uk.admin.backups.telegram.needsKey)).toBeInTheDocument()
  })

  it('warns that a role or status label saved before gets no backups', async () => {
    const body = status({ telegram: { labelId: 1, labelName: 'Правління', places: 0, kept: true } }, { telegramLabelId: 1 })
    mockApi({ ...adminRoutes, 'GET /admin/backup': { body } })
    renderApp('/admin/backups?tab=storage')
    expect(await screen.findByTestId('backup-label-kept')).toHaveTextContent(uk.admin.backups.telegram.kept)
    expect(screen.queryByText(uk.admin.backups.telegram.noPlaces)).toBeNull()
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
    await screen.findByText(uk.admin.overview.attention.title)
    await waitFor(() => expect(callsTo(calls, 'GET /admin/backup').length).toBeGreaterThan(0))
    expect(screen.queryByText(uk.admin.overview.backup.staleTitle)).not.toBeInTheDocument()
    expect(screen.queryByText(uk.admin.overview.backup.offTitle)).not.toBeInTheDocument()
  })
  it('makes a documents key once and turns documents encryption on', async () => {
    const enc = { enabled: false, keyId: '', plain: 3, sealed: 0, oldKey: 0, unknownKey: 0, pending: 0, converting: false, lastError: '', problem: '' as const }
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/backup': { body: { ...ok, documentEncryption: enc } },
      'POST /admin/backup/documents-key': { body: { key: 'ab'.repeat(32) } },
    })
    const { user } = renderApp('/admin/backups?tab=encryption')
    expect(await screen.findByText(uk.admin.backups.docEnc.title)).toBeInTheDocument()
    expect(screen.getByRole('switch', { name: uk.admin.backups.docEnc.switch })).toBeDisabled()
    await user.click(screen.getByRole('button', { name: uk.admin.backups.docEnc.generate }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByText('ab'.repeat(32))).toBeInTheDocument()
    expect(within(dialog).getByRole('button', { name: uk.admin.backups.docEnc.done })).toBeDisabled()
    await user.click(within(dialog).getByRole('checkbox'))
    await user.click(within(dialog).getByRole('button', { name: uk.admin.backups.docEnc.done }))
    expect(callsTo(calls, 'POST /admin/backup/documents-key')).toHaveLength(1)
  })

  it('turns documents encryption on when the server has a key, and warns about unreadable files', async () => {
    const enc = { enabled: false, keyId: '0123456789abcdef', plain: 2, sealed: 0, oldKey: 0, unknownKey: 1, pending: 0, converting: false, lastError: '', problem: 'unknown_key' as const }
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/backup': { body: { ...ok, documentEncryption: enc } },
      'PUT /admin/backup/documents-encryption': { body: { ...ok, documentEncryption: { ...enc, enabled: true, pending: 2 } } },
    })
    const { user } = renderApp('/admin/backups?tab=encryption')
    expect(await screen.findByText(uk.admin.backups.docEnc.unknownKey.replace('{{count}}', '1'))).toBeInTheDocument()
    expect(screen.getByText(uk.admin.backups.docEnc.keyId.replace('{{id}}', '0123456789abcdef'))).toBeInTheDocument()
    await user.click(screen.getByRole('switch', { name: uk.admin.backups.docEnc.switch }))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/backup/documents-encryption')[0]?.body).toEqual({ enabled: true }))
    expect(await screen.findByText(uk.admin.backups.docEnc.converting.replace('{{count}}', '2'))).toBeInTheDocument()
  })
})
