import {
  Alert,
  Anchor,
  Badge,
  Button,
  Card,
  Checkbox,
  Code,
  CopyButton,
  Group,
  Loader,
  Modal,
  NumberInput,
  Paper,
  Select,
  SimpleGrid,
  Stack,
  Switch,
  Table,
  Tabs,
  Text,
  Textarea,
  TextInput,
  ThemeIcon,
  Title,
  useMatches,
} from '@mantine/core'
import {
  IconAlertTriangle,
  IconBrandTelegram,
  IconCircleCheck,
  IconClock,
  IconCloud,
  IconCloudCheck,
  IconCloudOff,
  IconDatabaseExport,
  IconDownload,
  IconFolder,
  IconHistory,
  IconKey,
  IconLock,
  IconLockOpen,
  IconPlayerPause,
  IconPlugConnected,
  type Icon,
} from '@tabler/icons-react'
import { useEffect, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import type { TFunction } from 'i18next'
import { useSearchParams } from 'react-router'
import { useBackup, useNewDocumentsKey, useRunBackup, useSaveBackupSettings, useSetDocumentEncryption, useTestBackupS3, type BackupRun, type BackupS3, type BackupSettings, type BackupStatus,
  type DocumentEncryption, type FilePlace } from '../../api/backup'
import { ConfirmButton } from '../../components/ConfirmButton'
import { LabelSelect } from '../../components/LabelPicker'
import { PageHeader } from '../../components/PageHeader'
import { createKeyPair, keyFile, keyMatches, looksLikePublicKey } from '../../lib/backupKey'
import { errorText, useApiErrors } from '../../lib/errors'
import { formatDateTime, formatSize } from '../../lib/format'

const statusColor: Record<BackupRun['status'], string> = { ok: 'teal', partial: 'orange', failed: 'red', running: 'blue' }

/** A run's error for people: the known "not encrypted" refusal is translated, anything else is the storage's own text. */
function runError(t: TFunction, run: BackupRun): string {
  if (run.status === 'partial' && !run.encrypted) return t('admin.backups.notSentPlain')
  return run.error
}

/** The newest run that tried the destination, and its result there. */
function lastAt(runs: BackupRun[], name: string) {
  for (const run of runs) {
    const dest = run.destinations.find((d) => d.name === name)
    if (dest) return { run, dest }
  }
  return null
}

/** "03:00 UTC" with the admin's local time in brackets when it differs. */
function hourLabel(h: number, lang: string): string {
  const utc = `${String(h).padStart(2, '0')}:00 UTC`
  const d = new Date(Date.UTC(2026, 0, 1, h))
  const local = new Intl.DateTimeFormat(lang, { hour: '2-digit', minute: '2-digit' }).format(d)
  return d.getTimezoneOffset() === 0 ? utc : `${utc} (${local})`
}

/** A card section heading in the style of the Modules page: icon tile, title, one line of description. */
function Section({ icon: IconC, color = 'teal', title, description, children }: { icon: Icon; color?: string; title: string; description?: string; children: ReactNode }) {
  return (
    <Card withBorder padding="lg">
      <Stack gap="md">
        <Group gap="sm" wrap="nowrap" align="flex-start">
          <ThemeIcon variant="light" size={40} radius="md" color={color} aria-hidden>
            <IconC size={22} stroke={1.6} />
          </ThemeIcon>
          <Stack gap={2} style={{ minWidth: 0 }}>
            <Title order={3} size="h4">
              {title}
            </Title>
            {description && (
              <Text size="sm" c="dimmed">
                {description}
              </Text>
            )}
          </Stack>
        </Group>
        {children}
      </Stack>
    </Card>
  )
}

function RunNowButton({ st }: { st: BackupStatus }) {
  const { t } = useTranslation()
  const run = useRunBackup()
  const running = st.runs[0]?.status === 'running'
  return (
    <Stack gap={4} align="flex-end">
      <Button leftSection={<IconDatabaseExport size={18} />} loading={run.isPending || running} onClick={() => run.mutate()}>
        {t('admin.backups.runNow')}
      </Button>
      {run.isError && (
        <Text size="xs" c={run.error.code === 'conflict' ? 'orange' : 'red'}>
          {run.error.code === 'conflict' ? t('admin.backups.queued') : errorText(t, run.error)}
        </Text>
      )}
    </Stack>
  )
}

/** How far the ownership documents' own backups are; why some wait. */
function DocumentsLine({ docs }: { docs: NonNullable<BackupStatus['documents']> }) {
  const { t } = useTranslation()
  const reason = docs.lastError.startsWith('waiting: set an encryption key') ? t('admin.backups.documents.noKey')
    : docs.lastError.startsWith('waiting: set up S3') ? t('admin.backups.documents.noPlace') : docs.lastError
  return (
    <Stack gap={2} data-testid="documents-backup">
      <Text size="xs" c="dimmed" tt="uppercase" fw={600}>{t('admin.backups.documents.title')}</Text>
      <Text fw={600}>{t('admin.backups.documents.line', { backedUp: docs.backedUp, total: docs.total })}</Text>
      {docs.waiting > 0 && (
        <Text size="sm" c="orange" style={{ wordBreak: 'break-word' }}>{t('admin.backups.documents.waiting', { count: docs.waiting, reason })}</Text>
      )}
      <Text size="xs" c="dimmed">{t('admin.backups.documents.hint')}</Text>
    </Stack>
  )
}

/** The page's summary: is the data protected right now, and since when. */
function Health({ st }: { st: BackupStatus }) {
  const { t, i18n } = useTranslation()
  const off = !st.settings.enabled || st.disabledByEnv
  const state = off ? 'off' : st.stale ? 'stale' : st.partial ? 'partial' : 'ok'
  const look: Record<typeof state, { color: string; icon: Icon }> = {
    ok: { color: 'teal', icon: IconCircleCheck },
    stale: { color: 'red', icon: IconAlertTriangle },
    partial: { color: 'orange', icon: IconAlertTriangle },
    off: { color: 'orange', icon: IconPlayerPause },
  }
  const IconC = look[state].icon
  const latest = st.runs[0]
  const encrypted = st.settings.publicKey !== ''
  const detail =
    state === 'off'
      ? st.disabledByEnv
        ? t('admin.backups.disabledByEnv')
        : t('admin.backups.off')
      : state === 'stale'
        ? st.lastSuccessAt
          ? t('admin.backups.stale')
          : t('admin.backups.never')
        : null
  return (
    <Card withBorder padding="lg">
      <Stack gap="md">
        <Group gap="md" wrap="nowrap" align="flex-start">
          <ThemeIcon variant="light" size={48} radius="md" color={look[state].color} aria-hidden>
            <IconC size={26} stroke={1.6} />
          </ThemeIcon>
          <Stack gap={4} style={{ minWidth: 0, flex: 1 }}>
            <Group gap="xs">
              <Title order={2} size="h3">
                {t(`admin.backups.health.${state}`)}
              </Title>
              <Badge variant="light" color={encrypted ? 'teal' : 'yellow'} leftSection={encrypted ? <IconLock size={12} /> : <IconLockOpen size={12} />}>
                {encrypted ? t('admin.backups.health.encrypted') : t('admin.backups.health.plain')}
              </Badge>
            </Group>
            {detail && (
              <Text size="sm" c="dimmed">
                {detail}
              </Text>
            )}
          </Stack>
        </Group>
        <SimpleGrid cols={{ base: 1, xs: 2 }} spacing="md">
          <Stack gap={2}>
            <Text size="xs" c="dimmed" tt="uppercase" fw={600}>
              {t('admin.backups.lastSuccess')}
            </Text>
            <Text fw={600}>{st.lastSuccessAt ? formatDateTime(st.lastSuccessAt, i18n.language) : '—'}</Text>
          </Stack>
          <Stack gap={2}>
            <Text size="xs" c="dimmed" tt="uppercase" fw={600}>
              {t('admin.backups.next')}
            </Text>
            <Text fw={600}>{st.nextAt ? formatDateTime(st.nextAt, i18n.language) : '—'}</Text>
          </Stack>
        </SimpleGrid>
        {st.documents && st.documents.total > 0 && <DocumentsLine docs={st.documents} />}
        {(latest?.status === 'failed' || latest?.status === 'partial') && (
          <Alert color={latest.status === 'failed' ? 'red' : 'orange'} variant="light"
            title={t(latest.status === 'failed' ? 'admin.backups.lastFailed' : 'admin.backups.lastPartial', { at: formatDateTime(latest.startedAt, i18n.language) })}>
            <Text size="sm" style={{ wordBreak: 'break-word' }}>
              {runError(t, latest)}
            </Text>
          </Alert>
        )}
      </Stack>
    </Card>
  )
}

/** Makes a key pair in the browser, shows the private key once, and saves only the public key. */
function CreateKeyModal({ opened, onClose, onSave, saving }: { opened: boolean; onClose(): void; onSave(publicKey: string): void; saving: boolean }) {
  const { t } = useTranslation()
  return (
    <Modal opened={opened} onClose={onClose} title={t('admin.backups.key.createTitle')} size="lg" centered>
      {/* Mounted per opening: every opening makes a new pair and starts unticked. */}
      {opened && <CreateKey onSave={onSave} saving={saving} />}
    </Modal>
  )
}

function CreateKey({ onSave, saving }: { onSave(publicKey: string): void; saving: boolean }) {
  const { t } = useTranslation()
  const [pair, setPair] = useState<{ publicKey: string; privateKey: string } | null>(null)
  const [saved, setSaved] = useState(false)
  const [own, setOwn] = useState<string | null>(null)
  useEffect(() => {
    let live = true
    void createKeyPair().then((p) => live && setPair(p))
    return () => {
      live = false
    }
  }, [])
  const download = () => {
    if (!pair) return
    const url = URL.createObjectURL(new Blob([keyFile(pair.publicKey, pair.privateKey)], { type: 'text/plain' }))
    const a = document.createElement('a')
    a.href = url
    a.download = 'homelander-backup-key.txt'
    a.click()
    URL.revokeObjectURL(url)
  }
  return own !== null ? (
    <Stack>
      <TextInput label={t('admin.backups.key.ownLabel')} description={t('admin.backups.key.ownHint')} value={own}
        onChange={(e) => setOwn(e.currentTarget.value)} placeholder="age1…" ff="monospace" />
      <Group justify="space-between">
        <Anchor component="button" size="sm" onClick={() => setOwn(null)}>
          {t('admin.backups.key.generated')}
        </Anchor>
        <Button disabled={!looksLikePublicKey(own)} loading={saving} onClick={() => onSave(own.trim())}>
          {t('admin.backups.key.use')}
        </Button>
      </Group>
    </Stack>
  ) : !pair ? (
    <Loader />
  ) : (
    <Stack>
      <Text size="sm">{t('admin.backups.key.createHint')}</Text>
      <Alert color="orange">{t('admin.backups.key.once')}</Alert>
      <Code block aria-label={t('admin.backups.key.private')} style={{ wordBreak: 'break-all', whiteSpace: 'pre-wrap' }}>
        {pair.privateKey}
      </Code>
      <Group>
        <CopyButton value={pair.privateKey}>
          {({ copied, copy }) => (
            <Button variant="default" onClick={copy}>
              {copied ? t('common.copied') : t('common.copy')}
            </Button>
          )}
        </CopyButton>
        <Button variant="default" leftSection={<IconDownload size={18} />} onClick={download}>
          {t('admin.backups.key.download')}
        </Button>
      </Group>
      <Checkbox label={t('admin.backups.key.savedIt')} checked={saved} onChange={(e) => setSaved(e.currentTarget.checked)} />
      <Group justify="space-between">
        <Anchor component="button" size="sm" onClick={() => setOwn('')}>
          {t('admin.backups.key.haveOwn')}
        </Anchor>
        <Button disabled={!saved} loading={saving} onClick={() => onSave(pair.publicKey)}>
          {t('admin.backups.key.use')}
        </Button>
      </Group>
    </Stack>
  )
}

function CheckKey({ publicKey }: { publicKey: string }) {
  const { t } = useTranslation()
  const [text, setText] = useState('')
  const [result, setResult] = useState<boolean | null>(null)
  return (
    <Stack gap="xs">
      <Textarea label={t('admin.backups.key.checkLabel')} description={t('admin.backups.key.checkHint')} autosize minRows={2}
        value={text} onChange={(e) => { setText(e.currentTarget.value); setResult(null) }} ff="monospace" />
      <Group>
        <Button variant="default" disabled={!text.trim()} onClick={() => void keyMatches(text, publicKey).then(setResult)}>
          {t('admin.backups.key.check')}
        </Button>
        {result !== null && (
          <Text size="sm" c={result ? 'teal' : 'red'}>
            {result ? t('admin.backups.key.matches') : t('admin.backups.key.noMatch')}
          </Text>
        )}
      </Group>
    </Stack>
  )
}


function KeySection({ settings }: { settings: BackupSettings }) {
  const { t } = useTranslation()
  const save = useSaveBackupSettings()
  const [creating, setCreating] = useState(false)
  const [checking, setChecking] = useState(false)
  const { message } = useApiErrors(save.error)
  const setKey = (publicKey: string) => save.mutate({ ...settings, publicKey }, { onSuccess: () => setCreating(false) })
  const hasKey = settings.publicKey !== ''
  return (
    <Section icon={hasKey ? IconLock : IconLockOpen} color={hasKey ? 'teal' : 'yellow'} title={t('admin.backups.key.title')}
      description={hasKey ? t('admin.backups.key.on') : t('admin.backups.key.none')}>
      {hasKey ? (
        <>
          <Stack gap={4}>
            <Text size="sm" fw={500}>
              {t('admin.backups.key.public')}
            </Text>
            <Code block style={{ wordBreak: 'break-all', whiteSpace: 'pre-wrap' }}>
              {settings.publicKey}
            </Code>
          </Stack>
          <Alert color="blue" variant="light" icon={<IconKey size={18} />}>
            {t('admin.backups.key.keepIt')}
          </Alert>
          {checking && <CheckKey publicKey={settings.publicKey} />}
          <Group gap="sm">
            {!checking && (
              <Button variant="default" leftSection={<IconKey size={18} />} onClick={() => setChecking(true)}>
                {t('admin.backups.key.checkOpen')}
              </Button>
            )}
            <ConfirmButton variant="default" color="orange" message={t('admin.backups.key.replaceWarning')} onConfirm={() => setCreating(true)}>
              {t('admin.backups.key.replace')}
            </ConfirmButton>
          </Group>
        </>
      ) : (
        <Group>
          <Button leftSection={<IconKey size={18} />} onClick={() => setCreating(true)}>
            {t('admin.backups.key.create')}
          </Button>
        </Group>
      )}
      {message && <Alert color="red">{message}</Alert>}
      <CreateKeyModal opened={creating} onClose={() => setCreating(false)} onSave={setKey} saving={save.isPending} />
    </Section>
  )
}

/** Shows a new documents key once, for the admin to keep and set as DOCUMENTS_KEY. */
function DocumentsKeyModal({ value, onClose }: { value: string | null; onClose(): void }) {
  const { t } = useTranslation()
  const [saved, setSaved] = useState(false)
  return (
    <Modal opened={value !== null} onClose={onClose} title={t('admin.backups.docEnc.modalTitle')} size="lg" centered>
      <Stack>
        <Text size="sm">{t('admin.backups.docEnc.modalHint')}</Text>
        <Text size="sm" fw={500}>{t('admin.backups.docEnc.variable')}: <Code>DOCUMENTS_KEY</Code></Text>
        <Code block aria-label="DOCUMENTS_KEY" style={{ wordBreak: 'break-all', whiteSpace: 'pre-wrap' }}>
          {value}
        </Code>
        <Group>
          <CopyButton value={value ?? ''}>
            {({ copied, copy }) => (
              <Button variant="default" onClick={copy}>
                {copied ? t('common.copied') : t('common.copy')}
              </Button>
            )}
          </CopyButton>
        </Group>
        <Checkbox label={t('admin.backups.docEnc.savedIt')} checked={saved} onChange={(e) => setSaved(e.currentTarget.checked)} />
        <Group justify="flex-end">
          <Button disabled={!saved} onClick={onClose}>
            {t('admin.backups.docEnc.done')}
          </Button>
        </Group>
      </Stack>
    </Modal>
  )
}

/** Encryption of the stored documents on the server's own disk (DOCUMENTS_KEY), next to the backups' key. */
function DocumentEncryptionSection({ enc }: { enc: DocumentEncryption }) {
  const { t } = useTranslation()
  const set = useSetDocumentEncryption()
  const newKey = useNewDocumentsKey()
  const [shown, setShown] = useState<string | null>(null)
  const { message } = useApiErrors(set.error ?? newKey.error)
  const total = enc.plain + enc.sealed + enc.oldKey + enc.unknownKey
  const hasKey = enc.keyId !== ''
  return (
    <Section icon={enc.enabled ? IconLock : IconLockOpen} color={enc.enabled && hasKey ? 'teal' : 'gray'} title={t('admin.backups.docEnc.title')}
      description={enc.enabled && hasKey ? t('admin.backups.docEnc.on') : t('admin.backups.docEnc.off')}>
      {enc.problem === 'unknown_key' && (
        <Alert color="red" icon={<IconAlertTriangle size={18} />}>{t('admin.backups.docEnc.unknownKey', { count: enc.unknownKey })}</Alert>
      )}
      {enc.problem === 'no_key' && <Alert color="orange" icon={<IconAlertTriangle size={18} />}>{t('admin.backups.docEnc.noKey')}</Alert>}
      <Switch label={t('admin.backups.docEnc.switch')} checked={enc.enabled} disabled={set.isPending || (!hasKey && !enc.enabled)}
        onChange={(e) => set.mutate(e.currentTarget.checked)} />
      <Text size="sm" c="dimmed">{t('admin.backups.docEnc.what')}</Text>
      {hasKey ? (
        <Stack gap={4}>
          <Text size="sm">{t('admin.backups.docEnc.keyId', { id: enc.keyId })}</Text>
          <Text size="xs" c="dimmed">{t('admin.backups.docEnc.keyFromHost')}</Text>
        </Stack>
      ) : (
        <Stack gap="xs">
          <Text size="sm">{t('admin.backups.docEnc.noKeyYet')}</Text>
          <Group>
            <Button variant="default" leftSection={<IconKey size={18} />} loading={newKey.isPending}
              onClick={() => newKey.mutate(undefined, { onSuccess: (d) => setShown(d.key) })}>
              {t('admin.backups.docEnc.generate')}
            </Button>
          </Group>
        </Stack>
      )}
      {total > 0 && (
        <Stack gap={2} data-testid="documents-encryption">
          <Text size="sm" fw={500}>{t('admin.backups.docEnc.counts', { sealed: enc.sealed + enc.oldKey, total })}</Text>
          {enc.pending > 0 && (
            <Text size="sm" c="blue">
              {t(enc.enabled ? 'admin.backups.docEnc.converting' : 'admin.backups.docEnc.decrypting', { count: enc.pending })}
            </Text>
          )}
          {enc.oldKey > 0 && enc.enabled && <Text size="xs" c="dimmed">{t('admin.backups.docEnc.oldKey', { count: enc.oldKey })}</Text>}
          {enc.lastError && <Text size="sm" c="orange" style={{ wordBreak: 'break-word' }}>{t('admin.backups.docEnc.lastError', { error: enc.lastError })}</Text>}
        </Stack>
      )}
      {message && <Alert color="red">{message}</Alert>}
      <DocumentsKeyModal value={shown} onClose={() => setShown(null)} />
    </Section>
  )
}

function ScheduleSection({ settings }: { settings: BackupSettings }) {
  const { t, i18n } = useTranslation()
  const save = useSaveBackupSettings()
  const [draft, setDraft] = useState(settings)
  const { message, fields } = useApiErrors(save.error)
  const set = <K extends keyof BackupSettings>(k: K, v: BackupSettings[K]) => setDraft((d) => ({ ...d, [k]: v }))
  const num = (v: string | number) => (typeof v === 'number' ? v : Number.parseInt(v, 10) || 0)
  const dirty = JSON.stringify(draft) !== JSON.stringify(settings)
  const keep = (k: 'keepDaily' | 'keepWeekly' | 'keepMonthly', min: number) => (
    <NumberInput hideControls min={min} max={100} label={t(`admin.backups.schedule.${k}`)} value={draft[k]}
      onChange={(v) => set(k, num(v))} error={fields[k]} />
  )
  return (
    <Section icon={IconClock} title={t('admin.backups.schedule.title')} description={t('admin.backups.schedule.description')}>
      <Switch label={t('admin.backups.schedule.enabled')} checked={draft.enabled} onChange={(e) => set('enabled', e.currentTarget.checked)} />
      <SimpleGrid cols={{ base: 1, sm: 2 }} maw={560}>
        <Select label={t('admin.backups.schedule.every')} allowDeselect={false} value={String(draft.everyHours)} disabled={!draft.enabled}
          data={[6, 12, 24].map((h) => ({ value: String(h), label: t(`admin.backups.schedule.every${h}`) }))}
          onChange={(v) => v && set('everyHours', Number(v))} error={fields.everyHours} />
        <Select label={t('admin.backups.schedule.at')} allowDeselect={false} value={String(draft.atHour)} disabled={!draft.enabled}
          data={Array.from({ length: 24 }, (_, h) => ({ value: String(h), label: hourLabel(h, i18n.language) }))}
          onChange={(v) => v && set('atHour', Number(v))} error={fields.atHour} />
      </SimpleGrid>
      <Stack gap={6}>
        <Text size="sm" fw={500}>
          {t('admin.backups.schedule.keep')}
        </Text>
        <SimpleGrid cols={3} spacing="sm" maw={400}>
          {keep('keepDaily', 1)}
          {keep('keepWeekly', 0)}
          {keep('keepMonthly', 0)}
        </SimpleGrid>
        <Text size="xs" c="dimmed" maw={560}>
          {t('admin.backups.schedule.keepHint')}
        </Text>
      </Stack>
      {message && <Alert color="red">{message}</Alert>}
      <Group justify="flex-end" gap="sm">
        {save.isSuccess && !dirty && (
          <Text size="sm" c="teal">
            {t('common.saved')}
          </Text>
        )}
        {/* The key is changed only on its own tab. */}
        <Button disabled={!dirty} loading={save.isPending} onClick={() => save.mutate({ ...draft, publicKey: settings.publicKey })}>
          {t('common.save')}
        </Button>
      </Group>
    </Section>
  )
}

function FolderSection({ dir, encrypted }: { dir: string; encrypted: boolean }) {
  const { t } = useTranslation()
  return (
    <Section icon={IconFolder} color="gray" title={t('admin.backups.local.title')} description={t('admin.backups.local.hint')}>
      <Code block style={{ wordBreak: 'break-all', whiteSpace: 'pre-wrap' }}>
        {dir}
      </Code>
      {!encrypted && (
        <Text size="sm" c="orange">
          {t('admin.backups.local.plain')}
        </Text>
      )}
    </Section>
  )
}

/** One read-only value of the S3 connection. */
function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <Stack gap={2} style={{ minWidth: 0 }}>
      <Text size="xs" c="dimmed" tt="uppercase" fw={600}>
        {label}
      </Text>
      {children}
    </Stack>
  )
}

const s3Vars = ['BACKUP_S3_ENDPOINT', 'BACKUP_S3_BUCKET', 'BACKUP_S3_ACCESS_KEY_ID', 'BACKUP_S3_SECRET_ACCESS_KEY']

function FilesPlace({ files, encrypted }: { files: FilePlace; encrypted: boolean }) {
  const { t } = useTranslation()
  return (
    <Paper withBorder radius="md" p="md" data-testid="files-place">
      <Stack gap="xs">
        <Text size="sm" fw={500}>{t('admin.backups.s3.files.title')}</Text>
        <Text size="sm" c="dimmed">{t(files.inS3 ? 'admin.backups.s3.files.inS3' : 'admin.backups.s3.files.onServer')}</Text>
        <Text size="sm">{t('admin.backups.s3.files.counts', { s3: files.s3, server: files.server })}</Text>
        {files.pending > 0 && (
          <Text size="sm" c="blue">
            {t(files.inS3 ? 'admin.backups.s3.files.movingToS3' : 'admin.backups.s3.files.movingToServer', { count: files.pending })}
          </Text>
        )}
        {files.lastError && (
          <Text size="sm" c="orange" style={{ wordBreak: 'break-word' }}>{t('admin.backups.s3.files.lastError', { error: files.lastError })}</Text>
        )}
        {files.inS3 && (
          <Alert color="orange" variant="light" icon={<IconAlertTriangle size={18} />}>
            <Text size="sm">{t('admin.backups.s3.files.onePlace')}</Text>
          </Alert>
        )}
        {files.inS3 && !encrypted && <Text size="xs" c="dimmed">{t('admin.backups.s3.files.plain')}</Text>}
      </Stack>
    </Paper>
  )
}

function S3Section({ s3, settings, runs, files, filesEncrypted, onKeyTab }: { s3: BackupS3 | null; settings: BackupSettings; runs: BackupRun[];
  files?: FilePlace | null; filesEncrypted: boolean; onKeyTab(): void }) {
  const { t, i18n } = useTranslation()
  const save = useSaveBackupSettings()
  const test = useTestBackupS3()
  const { message } = useApiErrors(save.error ?? test.error)
  if (!s3) {
    return (
      <Section icon={IconCloudOff} color="gray" title={t('admin.backups.s3.title')} description={t('admin.backups.s3.off')}>
        <Code block>{s3Vars.join('\n')}</Code>
      </Section>
    )
  }
  const on = settings.s3Enabled
  const hasKey = settings.publicKey !== ''
  const last = lastAt(runs, 's3')
  const mono = (v: string) => (
    <Text size="sm" ff="monospace" style={{ wordBreak: 'break-all' }}>
      {v}
    </Text>
  )
  return (
    <Section icon={on ? IconCloud : IconCloudOff} color={on ? 'teal' : 'gray'} title={t('admin.backups.s3.title')} description={t('admin.backups.s3.on')}>
      <Switch label={t('admin.backups.s3.enabled')} checked={on} disabled={save.isPending}
        onChange={(e) => save.mutate({ ...settings, s3Enabled: e.currentTarget.checked })} />
      {on && !hasKey && (
        <Alert color="orange" variant="light" icon={<IconLockOpen size={18} />}>
          <Stack gap="xs" align="flex-start">
            <Text size="sm">{t('admin.backups.s3.needsKey')}</Text>
            <Button size="xs" color="orange" onClick={onKeyTab}>
              {t('admin.backups.s3.toKey')}
            </Button>
          </Stack>
        </Alert>
      )}
      <Paper withBorder radius="md" p="md">
        <Stack gap="md">
          <SimpleGrid cols={{ base: 1, sm: 2 }} spacing="md">
            <Field label={t('admin.backups.s3.endpoint')}>{mono(s3.endpoint)}</Field>
            <Field label={t('admin.backups.s3.bucket')}>{mono(s3.bucket)}</Field>
            <Field label={t('admin.backups.s3.prefix')}>{mono(s3.prefix || '/')}</Field>
            <Field label={t('admin.backups.s3.region')}>{mono(s3.region || t('admin.backups.s3.auto'))}</Field>
            <Field label={t('admin.backups.s3.keys')}>
              <Group gap={6}>
                <Badge variant="light" color="teal" leftSection={<IconKey size={12} />}>
                  {t('admin.backups.s3.keysSet')}
                </Badge>
              </Group>
            </Field>
            {last?.dest && (
              <Field label={t('admin.backups.s3.lastCopy')}>
                <Text size="sm" c={last.dest.ok ? undefined : 'red'}>
                  {t(last.dest.ok ? 'admin.backups.s3.lastCopyOk' : 'admin.backups.s3.lastCopyFailed', { at: formatDateTime(last.run.startedAt, i18n.language) })}
                </Text>
              </Field>
            )}
          </SimpleGrid>
          <Text size="xs" c="dimmed">
            {t('admin.backups.s3.fromEnv')}
          </Text>
        </Stack>
      </Paper>
      {files && <FilesPlace files={files} encrypted={filesEncrypted} />}
      {test.data && (
        <Alert color={test.data.ok ? 'teal' : 'red'} variant="light" icon={test.data.ok ? <IconCircleCheck size={18} /> : <IconAlertTriangle size={18} />}>
          <Text size="sm" style={{ wordBreak: 'break-word' }}>
            {test.data.ok ? t('admin.backups.s3.testOk') : test.data.error}
          </Text>
        </Alert>
      )}
      {message && <Alert color="red">{message}</Alert>}
      <Group>
        <Button variant="default" leftSection={<IconPlugConnected size={18} />} loading={test.isPending} onClick={() => test.mutate()}>
          {t('admin.backups.s3.test')}
        </Button>
      </Group>
    </Section>
  )
}

function TelegramSection({ st, onKeyTab }: { st: BackupStatus; onKeyTab(): void }) {
  const { t, i18n } = useTranslation()
  const save = useSaveBackupSettings()
  const { settings } = st
  const [labelId, setLabelId] = useState(settings.telegramLabelId)
  const [every, setEvery] = useState(settings.telegramEvery)
  const { message, fields } = useApiErrors(save.error)
  const dirty = labelId !== settings.telegramLabelId || every !== settings.telegramEvery
  const on = settings.telegramLabelId !== 0
  const last = lastAt(st.runs, 'telegram')
  return (
    <Section icon={IconBrandTelegram} color={on ? 'blue' : 'gray'} title={t('admin.backups.telegram.title')} description={t('admin.backups.telegram.description')}>
      <SimpleGrid cols={{ base: 1, sm: 2 }} maw={560}>
        <LabelSelect label={t('admin.backups.telegram.label')} description={t('admin.backups.telegram.labelHint')}
          placeholder={t('admin.backups.telegram.none')} value={labelId === 0 ? null : labelId}
          onChange={(v) => setLabelId(v ?? 0)} error={fields.telegramLabelId} ordinary />
        <Select label={t('admin.backups.telegram.every')} allowDeselect={false} value={every} disabled={labelId === 0}
          data={(['backup', 'day', 'week'] as const).map((v) => ({ value: v, label: t(`admin.backups.telegram.every${v}`) }))}
          onChange={(v) => v && setEvery(v as BackupSettings['telegramEvery'])} error={fields.telegramEvery} />
      </SimpleGrid>
      {on && st.telegram && !dirty && (
        st.telegram.kept ? (
          <Alert color="orange" variant="light" data-testid="backup-label-kept">
            {t('admin.backups.telegram.kept')}
          </Alert>
        ) : st.telegram.places > 0 ? (
          <Text size="sm">{t('admin.backups.telegram.places', { count: st.telegram.places })}</Text>
        ) : (
          <Alert color="orange" variant="light">
            {t('admin.backups.telegram.noPlaces')}
          </Alert>
        )
      )}
      {labelId !== 0 && settings.publicKey === '' && (
        <Alert color="orange" variant="light" icon={<IconLockOpen size={18} />}>
          <Stack gap="xs" align="flex-start">
            <Text size="sm">{t('admin.backups.telegram.needsKey')}</Text>
            <Button size="xs" color="orange" onClick={onKeyTab}>
              {t('admin.backups.s3.toKey')}
            </Button>
          </Stack>
        </Alert>
      )}
      {on && last && (
        <Text size="sm" c={last.dest.ok ? 'dimmed' : 'red'} style={{ wordBreak: 'break-word' }}>
          {t('admin.backups.telegram.lastFile')}:{' '}
          {t(last.dest.ok ? 'admin.backups.s3.lastCopyOk' : 'admin.backups.s3.lastCopyFailed', { at: formatDateTime(last.run.startedAt, i18n.language) })}
          {!last.dest.ok && last.run.encrypted && ` — ${last.dest.error}`}
        </Text>
      )}
      <Text size="xs" c="dimmed">
        {t('admin.backups.telegram.limit')}
      </Text>
      {message && <Alert color="red">{message}</Alert>}
      <Group justify="flex-end" gap="sm">
        {save.isSuccess && !dirty && (
          <Text size="sm" c="teal">
            {t('common.saved')}
          </Text>
        )}
        <Button disabled={!dirty} loading={save.isPending}
          onClick={() => save.mutate({ ...settings, telegramLabelId: labelId, telegramEvery: every })}>
          {t('common.save')}
        </Button>
      </Group>
    </Section>
  )
}

function RunStatus({ run }: { run: BackupRun }) {
  const { t } = useTranslation()
  return (
    <Badge color={statusColor[run.status]} variant="light">
      {t(`admin.backups.runs.statuses.${run.status}`)}
    </Badge>
  )
}

function RunFile({ run }: { run: BackupRun }) {
  const { t } = useTranslation()
  if (!run.file) return null
  return (
    <Group gap={4} wrap="nowrap" style={{ minWidth: 0 }}>
      {run.encrypted ? <IconLock size={14} aria-label={t('admin.backups.runs.encrypted')} /> : <IconLockOpen size={14} aria-label={t('admin.backups.runs.plain')} />}
      <Text size="xs" ff="monospace" truncate="end" title={run.file}>
        {run.file}
      </Text>
      {run.destinations.some((d) => d.name === 's3' && d.ok) && (
        <IconCloudCheck size={14} style={{ flexShrink: 0 }} aria-label={t('admin.backups.runs.copiedS3')} />
      )}
      {run.destinations.some((d) => d.name === 'telegram' && d.ok) && (
        <IconBrandTelegram size={14} style={{ flexShrink: 0 }} aria-label={t('admin.backups.runs.sentTelegram')} />
      )}
    </Group>
  )
}

function RunsSection({ runs }: { runs: BackupRun[] }) {
  const { t, i18n } = useTranslation()
  return (
    <Section icon={IconHistory} color="gray" title={t('admin.backups.runs.title')} description={t('admin.backups.runs.description')}>
      {runs.length === 0 ? (
        <Text size="sm" c="dimmed">
          {t('admin.backups.runs.empty')}
        </Text>
      ) : (
        <>
          {/* Wide screens: a table. */}
          <Table visibleFrom="sm" verticalSpacing="sm" layout="fixed">
            <Table.Thead>
              <Table.Tr>
                <Table.Th w={150}>{t('admin.backups.runs.at')}</Table.Th>
                <Table.Th w={130}>{t('admin.backups.runs.status')}</Table.Th>
                <Table.Th w={140}>{t('admin.backups.runs.trigger')}</Table.Th>
                <Table.Th>{t('admin.backups.runs.file')}</Table.Th>
                <Table.Th w={90} ta="right">{t('admin.backups.runs.size')}</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {runs.map((r) => (
                <Table.Tr key={r.id}>
                  <Table.Td>{formatDateTime(r.startedAt, i18n.language)}</Table.Td>
                  <Table.Td>
                    <RunStatus run={r} />
                  </Table.Td>
                  <Table.Td>{t(`admin.backups.runs.triggers.${r.trigger}`)}</Table.Td>
                  <Table.Td>
                    {r.error ? (
                      <Text size="xs" c={r.status === 'partial' ? 'orange' : 'red'} lineClamp={2} title={runError(t, r)}>
                        {runError(t, r)}
                      </Text>
                    ) : (
                      <RunFile run={r} />
                    )}
                  </Table.Td>
                  <Table.Td ta="right">{r.size ? formatSize(r.size) : ''}</Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
          {/* Narrow screens: one block per run. */}
          <Stack hiddenFrom="sm" gap="xs">
            {runs.map((r) => (
              <Paper key={r.id} withBorder radius="md" p="sm">
                <Stack gap={6}>
                  <Group justify="space-between" wrap="nowrap">
                    <Text size="sm" fw={500}>
                      {formatDateTime(r.startedAt, i18n.language)}
                    </Text>
                    <RunStatus run={r} />
                  </Group>
                  <Group justify="space-between" wrap="nowrap" gap="xs">
                    <Text size="xs" c="dimmed">
                      {t(`admin.backups.runs.triggers.${r.trigger}`)}
                    </Text>
                    {r.size > 0 && (
                      <Text size="xs" c="dimmed">
                        {formatSize(r.size)}
                      </Text>
                    )}
                  </Group>
                  {r.error ? (
                    <Text size="xs" c={r.status === 'partial' ? 'orange' : 'red'} style={{ wordBreak: 'break-word' }}>
                      {runError(t, r)}
                    </Text>
                  ) : (
                    <RunFile run={r} />
                  )}
                </Stack>
              </Paper>
            ))}
          </Stack>
        </>
      )}
    </Section>
  )
}

type Tab = 'schedule' | 'encryption' | 'storage' | 'runs'

function TabIcon({ icon: IconC }: { icon: Icon }) {
  return <IconC size={16} />
}

/** Database backups: the health summary on top; schedule, encryption and the run history in tabs. */
export function BackupsPage() {
  const { t } = useTranslation()
  const [params, setParams] = useSearchParams()
  const tab: Tab = (['encryption', 'storage', 'runs'] as const).find((x) => x === params.get('tab')) ?? 'schedule'
  const status = useBackup()
  const st = status.data
  const go = (v: string | null) => setParams({ tab: v ?? 'schedule' }, { replace: true })
  // Phones: no icons, tighter tabs, so the four labels fit one row at 375 px.
  const wide = useMatches({ base: false, sm: true })
  const icon = (i: Icon) => (wide ? <TabIcon icon={i} /> : undefined)
  return (
    <Stack maw={960}>
      <PageHeader icon={IconDatabaseExport} title={t('admin.backups.title')} description={t('admin.backups.description')}
        actions={st && <RunNowButton st={st} />} />
      {status.isPending ? (
        <Loader />
      ) : status.isError ? (
        <Alert color="red">{errorText(t, status.error)}</Alert>
      ) : st ? (
        <>
          <Health st={st} />
          <Tabs value={tab} onChange={go} keepMounted={false}
            styles={wide ? undefined : { tab: { paddingInline: 8, fontSize: 'var(--mantine-font-size-xs)' } }}>
            <Tabs.List mb="lg" style={{ flexWrap: 'nowrap' }}>
              <Tabs.Tab value="schedule" leftSection={icon(IconClock)}>
                {t('admin.backups.tabs.schedule')}
              </Tabs.Tab>
              <Tabs.Tab value="encryption" leftSection={icon(st.settings.publicKey ? IconLock : IconLockOpen)}
                rightSection={!st.settings.publicKey && <Badge size="xs" circle color="yellow">!</Badge>}>
                {t('admin.backups.tabs.encryption')}
              </Tabs.Tab>
              <Tabs.Tab value="storage" leftSection={icon(st.s3 && st.settings.s3Enabled ? IconCloud : IconFolder)}>
                {t('admin.backups.tabs.storage')}
              </Tabs.Tab>
              <Tabs.Tab value="runs" leftSection={icon(IconHistory)}>
                {t('admin.backups.tabs.runs')}
              </Tabs.Tab>
            </Tabs.List>
            <Tabs.Panel value="schedule">
              <Stack>
                <ScheduleSection key={JSON.stringify(st.settings)} settings={st.settings} />
              </Stack>
            </Tabs.Panel>
            <Tabs.Panel value="storage">
              <Stack>
                <FolderSection dir={st.dir} encrypted={st.settings.publicKey !== ''} />
                <S3Section s3={st.s3} settings={st.settings} runs={st.runs} files={st.files}
                  filesEncrypted={st.documentEncryption?.enabled ?? false} onKeyTab={() => go('encryption')} />
                <TelegramSection key={`${st.settings.telegramLabelId}-${st.settings.telegramEvery}`} st={st} onKeyTab={() => go('encryption')} />
              </Stack>
            </Tabs.Panel>
            <Tabs.Panel value="encryption">
              <Stack>
                <KeySection settings={st.settings} />
                {st.documentEncryption && <DocumentEncryptionSection enc={st.documentEncryption} />}
              </Stack>
            </Tabs.Panel>
            <Tabs.Panel value="runs">
              <RunsSection runs={st.runs} />
            </Tabs.Panel>
          </Tabs>
        </>
      ) : null}
    </Stack>
  )
}
