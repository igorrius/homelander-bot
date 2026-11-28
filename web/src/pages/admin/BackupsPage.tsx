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
  Select,
  SimpleGrid,
  Stack,
  Switch,
  Table,
  Text,
  Textarea,
  TextInput,
  Title,
} from '@mantine/core'
import { IconDatabaseExport, IconDownload, IconFolder, IconKey, IconLock, IconLockOpen } from '@tabler/icons-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useBackup, useRunBackup, useSaveBackupSettings, type BackupRun, type BackupSettings, type BackupStatus } from '../../api/backup'
import { ConfirmButton } from '../../components/ConfirmButton'
import { PageHeader } from '../../components/PageHeader'
import { createKeyPair, keyFile, keyMatches, looksLikePublicKey } from '../../lib/backupKey'
import { errorText, useApiErrors } from '../../lib/errors'
import { formatDateTime, formatSize } from '../../lib/format'

const statusColor: Record<BackupRun['status'], string> = { ok: 'teal', partial: 'orange', failed: 'red', running: 'blue' }

/** "03:00 UTC" with the admin's local time when it differs. */
function hourLabel(h: number, lang: string): string {
  const utc = `${String(h).padStart(2, '0')}:00 UTC`
  const d = new Date(Date.UTC(2026, 0, 1, h))
  const local = new Intl.DateTimeFormat(lang, { hour: '2-digit', minute: '2-digit' }).format(d)
  return d.getTimezoneOffset() === 0 ? utc : `${utc} (${local})`
}

function StatusCard({ st }: { st: BackupStatus }) {
  const { t, i18n } = useTranslation()
  const run = useRunBackup()
  const latest = st.runs[0]
  const conflict = run.error?.code === 'conflict'
  return (
    <Card withBorder padding="md">
      <Stack>
        {st.disabledByEnv && <Alert color="orange">{t('admin.backups.disabledByEnv')}</Alert>}
        {!st.settings.enabled ? (
          <Alert color="orange">{t('admin.backups.off')}</Alert>
        ) : st.stale ? (
          <Alert color="red">{st.lastSuccessAt ? t('admin.backups.stale') : t('admin.backups.never')}</Alert>
        ) : null}
        {latest?.status === 'failed' && (
          <Alert color="red" title={t('admin.backups.lastFailed', { at: formatDateTime(latest.startedAt, i18n.language) })}>
            {latest.error}
          </Alert>
        )}
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          <Stack gap={2}>
            <Text size="sm" c="dimmed">
              {t('admin.backups.lastSuccess')}
            </Text>
            <Text fw={600}>{st.lastSuccessAt ? formatDateTime(st.lastSuccessAt, i18n.language) : '—'}</Text>
          </Stack>
          <Stack gap={2}>
            <Text size="sm" c="dimmed">
              {t('admin.backups.next')}
            </Text>
            <Text fw={600}>{st.nextAt ? formatDateTime(st.nextAt, i18n.language) : '—'}</Text>
          </Stack>
        </SimpleGrid>
        <Group justify="space-between">
          <Text size="sm" c={conflict ? 'orange' : run.isError ? 'red' : 'dimmed'}>
            {conflict ? t('admin.backups.queued') : run.isError ? errorText(t, run.error) : latest?.status === 'running' ? t('admin.backups.running') : ''}
          </Text>
          <Button leftSection={<IconDatabaseExport size={18} />} loading={run.isPending} onClick={() => run.mutate()}>
            {t('admin.backups.runNow')}
          </Button>
        </Group>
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

function KeyCard({ settings }: { settings: BackupSettings }) {
  const { t } = useTranslation()
  const save = useSaveBackupSettings()
  const [creating, setCreating] = useState(false)
  const [checking, setChecking] = useState(false)
  const { message } = useApiErrors(save.error)
  const setKey = (publicKey: string) => save.mutate({ ...settings, publicKey }, { onSuccess: () => setCreating(false) })
  const hasKey = settings.publicKey !== ''
  return (
    <Card withBorder padding="md">
      <Stack>
        <Group gap="xs">
          {hasKey ? <IconLock size={20} /> : <IconLockOpen size={20} />}
          <Title order={3} size="h4">
            {t('admin.backups.key.title')}
          </Title>
        </Group>
        {hasKey ? (
          <>
            <Text size="sm">{t('admin.backups.key.on')}</Text>
            <Code block style={{ wordBreak: 'break-all', whiteSpace: 'pre-wrap' }}>
              {settings.publicKey}
            </Code>
            <Alert color="blue" p="xs">{t('admin.backups.key.keepIt')}</Alert>
            {checking ? <CheckKey publicKey={settings.publicKey} /> : null}
            <Group>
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
          <>
            <Alert color="yellow">{t('admin.backups.key.none')}</Alert>
            <Group>
              <Button leftSection={<IconKey size={18} />} onClick={() => setCreating(true)}>
                {t('admin.backups.key.create')}
              </Button>
            </Group>
          </>
        )}
        {message && <Alert color="red">{message}</Alert>}
      </Stack>
      <CreateKeyModal opened={creating} onClose={() => setCreating(false)} onSave={setKey} saving={save.isPending} />
    </Card>
  )
}

function ScheduleCard({ settings }: { settings: BackupSettings }) {
  const { t, i18n } = useTranslation()
  const save = useSaveBackupSettings()
  const [draft, setDraft] = useState(settings)
  const { message, fields } = useApiErrors(save.error)
  const set = <K extends keyof BackupSettings>(k: K, v: BackupSettings[K]) => setDraft((d) => ({ ...d, [k]: v }))
  const num = (v: string | number) => (typeof v === 'number' ? v : Number.parseInt(v, 10) || 0)
  return (
    <Card withBorder padding="md">
      <Stack>
        <Title order={3} size="h4">
          {t('admin.backups.schedule.title')}
        </Title>
        <Switch label={t('admin.backups.schedule.enabled')} checked={draft.enabled} onChange={(e) => set('enabled', e.currentTarget.checked)} />
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          <Select label={t('admin.backups.schedule.every')} allowDeselect={false} value={String(draft.everyHours)}
            data={[6, 12, 24].map((h) => ({ value: String(h), label: t(`admin.backups.schedule.every${h}`) }))}
            onChange={(v) => v && set('everyHours', Number(v))} error={fields.everyHours} />
          <Select label={t('admin.backups.schedule.at')} description={t('admin.backups.schedule.atHint')} allowDeselect={false} value={String(draft.atHour)}
            data={Array.from({ length: 24 }, (_, h) => ({ value: String(h), label: hourLabel(h, i18n.language) }))}
            onChange={(v) => v && set('atHour', Number(v))} error={fields.atHour} />
        </SimpleGrid>
        <Text size="sm" c="dimmed">
          {t('admin.backups.schedule.keepHint')}
        </Text>
        <SimpleGrid cols={3}>
          <NumberInput label={t('admin.backups.schedule.keepDaily')} min={1} max={100} value={draft.keepDaily} onChange={(v) => set('keepDaily', num(v))} error={fields.keepDaily} />
          <NumberInput label={t('admin.backups.schedule.keepWeekly')} min={0} max={100} value={draft.keepWeekly} onChange={(v) => set('keepWeekly', num(v))} error={fields.keepWeekly} />
          <NumberInput label={t('admin.backups.schedule.keepMonthly')} min={0} max={100} value={draft.keepMonthly} onChange={(v) => set('keepMonthly', num(v))} error={fields.keepMonthly} />
        </SimpleGrid>
        {message && <Alert color="red">{message}</Alert>}
        {save.isSuccess && <Text size="sm" c="teal">{t('common.saved')}</Text>}
        <Group justify="flex-end">
          {/* The key is changed only in its own card. */}
          <Button loading={save.isPending} onClick={() => save.mutate({ ...draft, publicKey: settings.publicKey })}>
            {t('common.save')}
          </Button>
        </Group>
      </Stack>
    </Card>
  )
}

function LocalCard({ dir, encrypted }: { dir: string; encrypted: boolean }) {
  const { t } = useTranslation()
  return (
    <Card withBorder padding="md">
      <Stack gap="xs">
        <Group gap="xs">
          <IconFolder size={20} />
          <Title order={3} size="h4">
            {t('admin.backups.local.title')}
          </Title>
        </Group>
        <Code block>{dir}</Code>
        <Text size="sm" c="dimmed">
          {t('admin.backups.local.hint')}
        </Text>
        {!encrypted && <Text size="sm" c="orange">{t('admin.backups.local.plain')}</Text>}
      </Stack>
    </Card>
  )
}

function RunsCard({ runs }: { runs: BackupRun[] }) {
  const { t, i18n } = useTranslation()
  return (
    <Card withBorder padding="md">
      <Stack gap="xs">
        <Title order={3} size="h4">
          {t('admin.backups.runs.title')}
        </Title>
        {runs.length === 0 ? (
          <Text size="sm" c="dimmed">
            {t('admin.backups.runs.empty')}
          </Text>
        ) : (
          <Table.ScrollContainer minWidth={560}>
            <Table>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>{t('admin.backups.runs.at')}</Table.Th>
                  <Table.Th>{t('admin.backups.runs.status')}</Table.Th>
                  <Table.Th>{t('admin.backups.runs.trigger')}</Table.Th>
                  <Table.Th>{t('admin.backups.runs.file')}</Table.Th>
                  <Table.Th>{t('admin.backups.runs.size')}</Table.Th>
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {runs.map((r) => (
                  <Table.Tr key={r.id}>
                    <Table.Td>{formatDateTime(r.startedAt, i18n.language)}</Table.Td>
                    <Table.Td>
                      <Badge color={statusColor[r.status]} variant="light">
                        {t(`admin.backups.runs.statuses.${r.status}`)}
                      </Badge>
                      {r.error && (
                        <Text size="xs" c="red">
                          {r.error}
                        </Text>
                      )}
                    </Table.Td>
                    <Table.Td>{t(`admin.backups.runs.triggers.${r.trigger}`)}</Table.Td>
                    <Table.Td>
                      <Group gap={4} wrap="nowrap">
                        {r.file && (r.encrypted ? <IconLock size={14} aria-label={t('admin.backups.runs.encrypted')} /> : <IconLockOpen size={14} aria-label={t('admin.backups.runs.plain')} />)}
                        <Text size="sm" ff="monospace">
                          {r.file}
                        </Text>
                      </Group>
                    </Table.Td>
                    <Table.Td>{r.size ? formatSize(r.size) : ''}</Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        )}
      </Stack>
    </Card>
  )
}

/** Database backups: health, "back up now", the encryption key, the schedule, the folder and the last runs. */
export function BackupsPage() {
  const { t } = useTranslation()
  const status = useBackup()
  const st = status.data
  return (
    <Stack maw={880}>
      <PageHeader icon={IconDatabaseExport} title={t('admin.backups.title')} description={t('admin.backups.description')} />
      {status.isPending ? (
        <Loader />
      ) : status.isError ? (
        <Alert color="red">{errorText(t, status.error)}</Alert>
      ) : st ? (
        <>
          <StatusCard st={st} />
          <KeyCard settings={st.settings} />
          <ScheduleCard key={JSON.stringify(st.settings)} settings={st.settings} />
          <LocalCard dir={st.dir} encrypted={st.settings.publicKey !== ''} />
          <RunsCard runs={st.runs} />
        </>
      ) : null}
    </Stack>
  )
}
