import { Alert, Anchor, Badge, Button, Card, Code, Group, Loader, Modal, Progress, Spoiler, Stack, Switch, Table, Tabs, Text, TextInput, Title } from '@mantine/core'
import { IconChartLine, IconClick, IconDatabase, IconHistory, IconKey, IconList, IconPlayerPlay, IconPlus, IconPuzzle, IconRoute, IconSearch, IconSettings, IconTrash, IconWebhook } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router'
import {
  pickText, useInstalledModule, useModuleKV, useModuleKVValue, useModuleLogs, useModuleMetrics, useModuleVersion, useRemoveModule, useRollbackModule, useRunModule, useSetInstalledModule,
  type InstalledModule, type InstalledModuleView, type ModuleLogLine,
} from '../../api/installedModules'
import { useServiceAccounts, type ServiceAccountsView } from '../../api/serviceAccounts'
import { BackLink } from '../../components/BackLink'
import { ConfirmButton } from '../../components/ConfirmButton'
import { CountBadge } from '../../components/CountBadge'
import { LabelMultiSelect } from '../../components/LabelPicker'
import { PageHeader } from '../../components/PageHeader'
import { errorText } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'
import { ModuleSettingsForm } from './ModuleSettingsForm'
import { ModuleTraces } from './ModuleTracePage'
import { VisibilityBadge } from './VisibilityControl'
import { PageLink } from '../../components/PageLink'

/** The state of an installed module as badges: on/off, paused, shadow mode. */
export function InstalledBadges({ m }: { m: InstalledModule }) {
  const { t } = useTranslation()
  return (
    <Group gap={6}>
      <Badge variant="light" color={m.enabled ? 'teal' : 'gray'}>{t(m.enabled ? 'admin.installed.on' : 'admin.installed.off')}</Badge>
      {m.pausedAt && <Badge variant="light" color="red">{t('admin.installed.paused')}</Badge>}
      {m.shadow && <Badge variant="light" color="violet">{t('admin.installed.shadow')}</Badge>}
    </Group>
  )
}

function Controls({ view }: { view: InstalledModuleView }) {
  const { t, i18n } = useTranslation()
  const m = view.module
  const set = useSetInstalledModule(m.code)
  return (
    <Card withBorder>
      <Stack gap="sm">
        {set.error && <Alert color="red">{errorText(t, set.error)}</Alert>}
        {m.pausedAt && (
          <Alert color="red" title={t('admin.installed.pausedTitle', { date: formatDateTime(m.pausedAt, i18n.language) })}>
            <Stack gap="xs" align="flex-start">
              <Text size="sm">{m.pauseReason || t('admin.installed.pausedText', { count: m.failures })}</Text>
              <Button size="xs" onClick={() => set.mutate({ resume: true })} loading={set.isPending}>{t('admin.installed.resume')}</Button>
            </Stack>
          </Alert>
        )}
        <Switch label={t('admin.installed.enabled')} description={t('admin.installed.enabledHint')} checked={m.enabled}
          disabled={set.isPending} onChange={(e) => set.mutate({ enabled: e.currentTarget.checked })} />
        <Switch label={t('admin.installed.shadowLabel')} description={t('admin.installed.shadowHint')} checked={m.shadow}
          disabled={set.isPending} onChange={(e) => set.mutate({ shadow: e.currentTarget.checked })} />
        {m.shadow && (
          <LabelMultiSelect label={t('admin.installed.shadowTo')} description={t('admin.installed.shadowToHint')}
            placeholder={t('admin.installed.shadowToAll')} value={m.shadowLabels ?? []} disabled={set.isPending}
            data-testid="shadow-labels" onChange={(ids) => set.mutate({ shadowLabels: ids })} />
        )}
        <RunNow view={view} />
        <Remove view={view} />
      </Stack>
    </Card>
  )
}

/** Who may use an action: the roles holding the module's permission it needs (a link to the roles). */
function ActionWho({ view, action }: { view: InstalledModuleView; action: { permission: string } }) {
  const { t, i18n } = useTranslation()
  const perm = (view.manifest.permissions ?? []).find((p) => p.key === action.permission)
  const text = t('admin.installed.actionWhoPermission', { permission: pickText(perm?.name, i18n.language) || action.permission })
  return <Text size="xs" c="dimmed"><PageLink to="/admin/roles" size="xs">{text}</PageLink></Text>
}

/** Everything a person can do with the module by one press or command, by its name in actionsOff and the last calls. */
function allActions(view: InstalledModuleView) {
  return [
    ...(view.manifest.actions ?? []),
    ...(view.manifest.message_actions ?? []).map((a) => ({ name: `message:${a.name}`, label: a.title, permission: a.permission, command: a.command, message: true })),
  ] as { name: string; label: Record<string, string>; permission: string; command?: string; message?: boolean }[]
}

/** The module's resident actions: who may use each, a switch per action and for all, and the last calls. */
function Actions({ view }: { view: InstalledModuleView }) {
  const { t, i18n } = useTranslation()
  const m = view.module
  const set = useSetInstalledModule(m.code)
  const actions = allActions(view)
  const off = m.actionsOff ?? []
  const allOff = off.includes('*')
  const toggle = (name: string, on: boolean) => set.mutate({ actionsOff: on ? off.filter((n) => n !== name) : [...off, name] })
  return (
    <Stack>
      {set.error && <Alert color="red">{errorText(t, set.error)}</Alert>}
      <Card withBorder>
        <Stack gap="sm">
          <Text size="sm" c="dimmed">{t('admin.installed.actionsHint')}</Text>
          <Switch label={t('admin.installed.actionsAllOn')} description={t('admin.installed.actionsAllOnHint')} checked={!allOff}
            color="teal" disabled={set.isPending} data-testid="actions-all" onChange={(e) => set.mutate({ actionsOff: e.currentTarget.checked ? off.filter((n) => n !== '*') : [...off, '*'] })} />
          <Table>
            <Table.Tbody>
              {actions.map((a) => {
                return (
                  <Table.Tr key={a.name}>
                    <Table.Td>
                      <Text fw={500}>{pickText(a.label, i18n.language) || a.name}</Text>
                      {a.message && <Text size="xs" c="dimmed">{a.command ? t('admin.installed.messageCommand', { command: `/${a.command}` }) : t('admin.installed.messageForward')}</Text>}
                      <ActionWho view={view} action={a} />
                    </Table.Td>
                    <Table.Td w={1}>
                      <Switch aria-label={pickText(a.label, i18n.language) || a.name} checked={!allOff && !off.includes(a.name)} disabled={set.isPending || allOff}
                        onChange={(e) => toggle(a.name, e.currentTarget.checked)} />
                    </Table.Td>
                  </Table.Tr>
                )
              })}
            </Table.Tbody>
          </Table>
        </Stack>
      </Card>
      <Card withBorder>
        <Stack gap="xs">
          <Text fw={600}>{t('admin.installed.activity')}</Text>
          {(view.activity ?? []).length === 0 ? (
            <Text size="sm" c="dimmed">{t('admin.installed.activityEmpty')}</Text>
          ) : (
            <Table striped data-testid="action-activity">
              <Table.Tbody>
                {(view.activity ?? []).map((c, i) => {
                  const a = actions.find((x) => x.name === c.action)
                  return (
                    <Table.Tr key={i}>
                      <Table.Td><Text size="xs">{formatDateTime(c.at, i18n.language)}</Text></Table.Td>
                      <Table.Td>{c.user ? <PageLink to={`/admin/users/${c.user.id}`} size="sm">{c.user.name}</PageLink> : '—'}</Table.Td>
                      <Table.Td><Text size="sm">{a ? pickText(a.label, i18n.language) : c.action}</Text></Table.Td>
                      <Table.Td><Text size="xs" c="dimmed">{t(`admin.installed.surface.${c.surface}`, { defaultValue: c.surface })}</Text></Table.Td>
                      <Table.Td>
                        <Badge variant="light" size="sm" color={c.result === 'ok' ? 'teal' : c.result === 'forbidden' || c.result === 'off' ? 'gray' : 'red'}>
                          {t(`admin.installed.actionResult.${c.result}`, { defaultValue: c.result })}
                        </Badge>
                      </Table.Td>
                    </Table.Tr>
                  )
                })}
              </Table.Tbody>
            </Table>
          )}
        </Stack>
      </Card>
    </Stack>
  )
}

/** Runs a schedule event now, so the admin need not wait for its time. */
function RunNow({ view }: { view: InstalledModuleView }) {
  const { t } = useTranslation()
  const run = useRunModule(view.module.code)
  const schedules = view.schedules ?? []
  if (schedules.length === 0) return null
  const running = view.module.enabled && !view.module.pausedAt
  return (
    <Stack gap={4} align="flex-start" mt="xs">
      {run.error && <Alert color="red">{errorText(t, run.error)}</Alert>}
      {run.isSuccess && <Alert color="teal">{t(!view.module.shadow ? 'admin.installed.runQueued'
        : (view.module.shadowLabels ?? []).length > 0 ? 'admin.installed.runQueuedShadowLabels' : 'admin.installed.runQueuedShadow')}</Alert>}
      <Group gap="xs">
        {schedules.map((s) => (
          <Button key={s.event} size="xs" variant="light" leftSection={<IconPlayerPlay size={14} />} disabled={!running}
            loading={run.isPending && run.variables?.event === s.event} onClick={() => run.mutate({ event: s.event })}>
            {schedules.length > 1 ? t('admin.installed.runNowOf', { cron: s.cron }) : t('admin.installed.runNow')}
          </Button>
        ))}
      </Group>
      <Text size="xs" c="dimmed">{t('admin.installed.runNowHint')}</Text>
    </Stack>
  )
}

/** Removes the module; its data, if any, waits hidden (see RemovedModules). */
function Remove({ view }: { view: InstalledModuleView }) {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const remove = useRemoveModule(view.module.code)
  const name = pickText(view.module.name, i18n.language) || view.module.code
  return (
    <Stack gap={4} align="flex-start" mt="xs">
      {remove.error && <Alert color="red">{errorText(t, remove.error)}</Alert>}
      <ConfirmButton size="xs" variant="light" color="red" leftSection={<IconTrash size={14} />} loading={remove.isPending}
        message={t(view.data.length > 0 ? 'admin.installed.removeConfirmData' : 'admin.installed.removeConfirm', { name, count: view.data.length })}
        onConfirm={() => remove.mutate(undefined, { onSuccess: () => void navigate('/admin/modules') })}>
        {t('admin.installed.remove')}
      </ConfirmButton>
      <Text size="xs" c="dimmed">{t('admin.installed.removeHint')}</Text>
    </Stack>
  )
}

const levelColor: Record<ModuleLogLine['level'], string> = { debug: 'gray', info: 'blue', warn: 'yellow', error: 'red' }

function Logs({ code }: { code: string }) {
  const { t, i18n } = useTranslation()
  // Pages of older lines: the id each page starts before (0: the newest).
  const [pages, setPages] = useState<number[]>([0])
  const before = pages[pages.length - 1]
  const q = useModuleLogs(code, before)
  if (q.isPending) return <Loader />
  if (q.isError) return <Alert color="red">{errorText(t, q.error)}</Alert>
  const lines = q.data.items
  return (
    <Stack>
      {lines.length === 0 ? (
        <Text c="dimmed">{t('admin.installed.noLog')}</Text>
      ) : (
        <Table.ScrollContainer minWidth={640}>
          <Table striped verticalSpacing={4} fz="sm">
            <Table.Tbody>
              {lines.map((l) => (
                <Table.Tr key={l.id}>
                  <Table.Td style={{ whiteSpace: 'nowrap' }}>{formatDateTime(l.at, i18n.language)}</Table.Td>
                  <Table.Td><Badge size="sm" variant="light" color={levelColor[l.level] ?? 'gray'}>{l.level}</Badge></Table.Td>
                  <Table.Td>
                    <Text size="sm" style={{ wordBreak: 'break-word' }}>{l.message}</Text>
                    {Object.keys(l.attrs).length > 0 && <Code fz="xs">{JSON.stringify(l.attrs)}</Code>}
                  </Table.Td>
                  <Table.Td><Text size="xs" c="dimmed" ff="monospace">{l.runId.slice(0, 8)}</Text></Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      )}
      <Group>
        {pages.length > 1 && <Button variant="default" size="xs" onClick={() => setPages((p) => p.slice(0, -1))}>{t('admin.installed.newer')}</Button>}
        {q.data.more && (
          <Button variant="default" size="xs" onClick={() => setPages((p) => [...p, lines[lines.length - 1].id])}>{t('admin.installed.older')}</Button>
        )}
      </Group>
    </Stack>
  )
}

const fmt = (n: number | undefined) => (n === undefined ? '—' : Number(n.toPrecision(4)).toString())

function Metrics({ code }: { code: string }) {
  const { t } = useTranslation()
  const q = useModuleMetrics(code, true)
  if (q.isPending) return <Loader />
  if (q.isError) return <Alert color="red">{errorText(t, q.error)}</Alert>
  const rows = (q.data.metrics ?? []).flatMap((m) =>
    (m.series ?? [{}]).map((s, i) => {
      const labels = Object.entries({ ...m.labels, ...s.labels }).filter(([k]) => k !== 'module').map(([k, v]) => `${k}=${v}`).join(', ')
      return (
        <Table.Tr key={`${m.name}-${i}`}>
          <Table.Td><Text size="sm" ff="monospace">{m.name}</Text>{labels && <Text size="xs" c="dimmed">{labels}</Text>}</Table.Td>
          <Table.Td>{m.value ?? m.kind}</Table.Td>
          <Table.Td>{fmt(s.last ?? s.mean)}</Table.Td>
          <Table.Td>{fmt(s.avg)}</Table.Td>
          <Table.Td>{fmt(s.total)}</Table.Td>
        </Table.Tr>
      )
    }),
  )
  return (
    <Stack>
      <Text size="sm" c="dimmed">{t('admin.installed.metricsHint')}</Text>
      {rows.length === 0 ? (
        <Text c="dimmed">{t('admin.installed.noMetrics')}</Text>
      ) : (
        <Table.ScrollContainer minWidth={560}>
          <Table striped fz="sm">
            <Table.Thead>
              <Table.Tr>
                <Table.Th>{t('admin.installed.metric')}</Table.Th>
                <Table.Th>{t('admin.installed.measure')}</Table.Th>
                <Table.Th>{t('admin.installed.last')}</Table.Th>
                <Table.Th>{t('admin.installed.avg')}</Table.Th>
                <Table.Th>{t('admin.installed.total')}</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>{rows}</Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      )}
    </Stack>
  )
}

function Data({ view }: { view: InstalledModuleView }) {
  const { t, i18n } = useTranslation()
  return (
    <Stack gap="xl">
      <Stack gap="xs">
        <Title order={4}>{t('admin.installed.dataSpace')}</Title>
        {view.data.length === 0 ? (
          <Text c="dimmed" size="sm">{t('admin.installed.noData')}</Text>
        ) : (
          <>
            {!view.module.enabled && <Alert color="yellow">{t('admin.installed.dataHidden')}</Alert>}
            <Table striped fz="sm">
              <Table.Tbody>
                {view.data.map((d) => (
                  <Table.Tr key={d.key}>
                    <Table.Td><Anchor component={Link} to={`/admin/data/${d.key}`} ff="monospace" size="sm">{d.key}</Anchor></Table.Td>
                    <Table.Td>{d.description}</Table.Td>
                    <Table.Td><VisibilityBadge value={d.visibility} /></Table.Td>
                    <Table.Td style={{ whiteSpace: 'nowrap' }}>{formatDateTime(d.updatedAt, i18n.language)}</Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </>
        )}
      </Stack>
      <KVStore code={view.module.code} />
    </Stack>
  )
}

const kib = (n: number) => `${(n / 1024).toFixed(n < 10240 ? 1 : 0)} KiB`

/** How full a value is: grey, then yellow from half its limit, red from 80% (where the module's log warns). */
const fillColor = (share: number) => (share >= 0.8 ? 'red' : share >= 0.5 ? 'yellow' : 'gray')

/**
 * The module's private state (kv): what it keeps for itself, outside the data space. Read only, so it is no
 * black box: keys with their sizes against the limit, when written and until when kept, a key's value on click.
 */
function KVStore({ code }: { code: string }) {
  const { t, i18n } = useTranslation()
  const [prefix, setPrefix] = useState('')
  // Pages: the key each page starts after ('' for the first).
  const [pages, setPages] = useState<string[]>([''])
  const [open, setOpen] = useState<string | null>(null)
  const after = pages[pages.length - 1]
  const q = useModuleKV(code, prefix, after)
  const search = (v: string) => {
    setPrefix(v)
    setPages([''])
  }
  return (
    <Stack gap="xs" data-testid="module-kv">
      <Title order={4}>{t('admin.installed.kv.title')}</Title>
      <Text size="sm" c="dimmed" maw={720}>{t('admin.installed.kv.intro')}</Text>
      {q.isPending ? (
        <Loader size="sm" />
      ) : q.isError ? (
        <Alert color="red">{errorText(t, q.error)}</Alert>
      ) : q.data.stats.keys === 0 && prefix === '' ? (
        <Text c="dimmed" size="sm">{t('admin.installed.kv.empty')}</Text>
      ) : (
        <>
          <Text size="sm">
            {t('admin.installed.kv.stats', { keys: q.data.stats.keys, maxKeys: q.data.limits.maxKeys, size: kib(q.data.stats.bytes) })}
            {q.data.stats.largestKey && (
              <>
                {' · '}
                {t('admin.installed.kv.largest')} <Code>{q.data.stats.largestKey}</Code>{' '}
                <Text span c={fillColor(q.data.stats.largest / q.data.limits.maxValue) === 'gray' ? undefined : fillColor(q.data.stats.largest / q.data.limits.maxValue)} fw={600}>
                  {t('admin.installed.kv.ofLimit', { size: kib(q.data.stats.largest), limit: kib(q.data.limits.maxValue) })}
                </Text>
              </>
            )}
          </Text>
          <TextInput size="xs" maw={320} placeholder={t('admin.installed.kv.prefix')} value={prefix} onChange={(e) => search(e.currentTarget.value)}
            leftSection={<IconSearch size={14} />} aria-label={t('admin.installed.kv.prefix')} />
          <Table.ScrollContainer minWidth={560}>
            <Table striped fz="sm" highlightOnHover>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>{t('admin.installed.kv.key')}</Table.Th>
                  <Table.Th w={200}>{t('admin.installed.kv.size')}</Table.Th>
                  <Table.Th>{t('admin.installed.kv.updated')}</Table.Th>
                  <Table.Th>{t('admin.installed.kv.expires')}</Table.Th>
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {q.data.items.map((e) => {
                  const share = e.size / q.data.limits.maxValue
                  return (
                    <Table.Tr key={e.key}>
                      <Table.Td><Anchor component="button" type="button" ff="monospace" size="sm" onClick={() => setOpen(e.key)} style={{ wordBreak: 'break-all', textAlign: 'left' }}>{e.key}</Anchor></Table.Td>
                      <Table.Td>
                        <Group gap="xs" wrap="nowrap">
                          <Progress value={Math.min(100, share * 100)} color={fillColor(share)} w={80} size="sm" aria-hidden />
                          <Text size="xs" c={share >= 0.5 ? fillColor(share) : 'dimmed'} style={{ whiteSpace: 'nowrap' }}>{kib(e.size)}</Text>
                        </Group>
                      </Table.Td>
                      <Table.Td style={{ whiteSpace: 'nowrap' }}>{e.updatedAt ? formatDateTime(e.updatedAt, i18n.language) : '—'}</Table.Td>
                      <Table.Td style={{ whiteSpace: 'nowrap' }}>{e.expiresAt ? formatDateTime(e.expiresAt, i18n.language) : t('admin.installed.kv.forever')}</Table.Td>
                    </Table.Tr>
                  )
                })}
                {q.data.items.length === 0 && (
                  <Table.Tr><Table.Td colSpan={4}><Text c="dimmed" size="sm">{t('admin.installed.kv.noMatch')}</Text></Table.Td></Table.Tr>
                )}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
          <Group>
            {pages.length > 1 && <Button variant="default" size="xs" onClick={() => setPages((p) => p.slice(0, -1))}>{t('admin.installed.kv.back')}</Button>}
            {q.data.more && (
              <Button variant="default" size="xs" onClick={() => setPages((p) => [...p, q.data.items[q.data.items.length - 1].key])}>{t('admin.installed.kv.next')}</Button>
            )}
          </Group>
        </>
      )}
      <KVValueModal code={code} keyName={open} onClose={() => setOpen(null)} />
    </Stack>
  )
}

function KVValueModal({ code, keyName, onClose }: { code: string; keyName: string | null; onClose: () => void }) {
  const { t, i18n } = useTranslation()
  const q = useModuleKVValue(code, keyName)
  return (
    <Modal opened={keyName !== null} onClose={onClose} size="xl" title={<Text ff="monospace" fw={600} style={{ wordBreak: 'break-all' }}>{keyName}</Text>}>
      {q.isPending ? (
        <Loader size="sm" />
      ) : q.isError ? (
        <Alert color="red">{errorText(t, q.error)}</Alert>
      ) : (
        <Stack gap="xs">
          <Text size="sm" c="dimmed">
            {kib(q.data.entry.size)}
            {q.data.entry.updatedAt && ` · ${t('admin.installed.kv.updated')}: ${formatDateTime(q.data.entry.updatedAt, i18n.language)}`}
            {` · ${t('admin.installed.kv.expires')}: ${q.data.entry.expiresAt ? formatDateTime(q.data.entry.expiresAt, i18n.language) : t('admin.installed.kv.forever')}`}
          </Text>
          <Code block fz="xs" style={{ maxHeight: '60vh', overflow: 'auto' }}>{JSON.stringify(q.data.value, null, 2)}</Code>
        </Stack>
      )}
    </Modal>
  )
}

/** The module's webhooks: where systems send data, and which service accounts may. */
function Webhooks({ code, sa }: { code: string; sa: ServiceAccountsView }) {
  const { t } = useTranslation()
  const hooks = sa.hooks.filter((h) => h.module === code)
  return (
    <Stack>
      <Group justify="space-between" align="flex-start">
        <Text size="sm" c="dimmed" maw={720}>{t('admin.installed.webhooksIntro')}</Text>
        <Button component={Link} to="/admin/service-accounts" size="xs" variant="default" leftSection={<IconKey size={14} />}>
          {t('admin.installed.allAccounts')}
        </Button>
      </Group>
      {hooks.map((h) => {
        const accounts = sa.accounts.filter((a) => !a.revokedAt && a.scopes.includes(h.scope))
        const fields = Object.entries(h.schema ?? {})
        return (
          <Card key={h.scope} withBorder data-testid={`webhook-${h.hook}`}>
            <Stack gap="xs">
              <Code>POST {window.location.origin}{sa.hooksPath}{h.module}/{h.hook}</Code>
              {fields.length > 0 && (
                <Text size="sm"><Text span fw={600}>{t('admin.installed.webhookFields')}:</Text> {fields.map(([k, v]) => `${k} (${v})`).join(', ')}</Text>
              )}
              <Text size="sm" fw={600}>{t('admin.installed.webhookAccounts')}</Text>
              {accounts.length === 0 ? (
                <Text size="sm" c="dimmed">{t('admin.installed.noAccounts')}</Text>
              ) : (
                <Group gap="xs">
                  {accounts.map((a) => (
                    <Badge key={a.id} variant="light" color={a.active ? 'teal' : 'red'} tt="none">{a.name}</Badge>
                  ))}
                </Group>
              )}
              <Group>
                <Button component={Link} to={`/admin/service-accounts?new=${encodeURIComponent(h.scope)}`} size="xs" variant="light"
                  leftSection={<IconPlus size={14} />}>{t('admin.installed.addAccount')}</Button>
              </Group>
            </Stack>
          </Card>
        )
      })}
    </Stack>
  )
}

function Versions({ view }: { view: InstalledModuleView }) {
  const { t, i18n } = useTranslation()
  const code = view.module.code
  const [shown, setShown] = useState<string | null>(null)
  const source = useModuleVersion(code, shown)
  const rollback = useRollbackModule(code)
  return (
    <Stack>
      {rollback.error && <Alert color="red">{errorText(t, rollback.error)}</Alert>}
      <Table striped fz="sm">
        <Table.Tbody>
          {view.versions.map((v) => (
            <Table.Tr key={v.version} data-testid={`version-${v.version}`}>
              <Table.Td><Group gap={6}><Code>{v.version}</Code>{v.current && <Badge size="sm" variant="light">{t('admin.installed.current')}</Badge>}</Group></Table.Td>
              <Table.Td>{pickText(v.changes, i18n.language) || <Text span size="sm" c="dimmed">—</Text>}</Table.Td>
              <Table.Td>{formatDateTime(v.installedAt, i18n.language)}{v.installedBy ? ` · ${v.installedBy.name}` : ''}</Table.Td>
              <Table.Td>
                <Group gap="xs" justify="flex-end">
                  <Button size="xs" variant="default" onClick={() => setShown(v.version)}>{t('admin.installed.viewCode')}</Button>
                  {!v.current && (
                    <ConfirmButton size="xs" variant="light" color="orange" loading={rollback.isPending}
                      message={t('admin.installed.rollbackConfirm', { version: v.version })}
                      onConfirm={() => rollback.mutate({ version: v.version })}>
                      {t('admin.installed.rollback')}
                    </ConfirmButton>
                  )}
                </Group>
              </Table.Td>
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
      <Modal opened={shown !== null} onClose={() => setShown(null)} size="xl" title={t('admin.installed.codeOf', { version: shown ?? '' })}>
        {source.isPending ? <Loader /> : source.isError ? <Alert color="red">{errorText(t, source.error)}</Alert> : (
          <Spoiler maxHeight={480} showLabel={t('admin.proposals.module.show')} hideLabel={t('admin.proposals.module.hide')}>
            <Code block>{source.data.source}</Code>
          </Spoiler>
        )}
      </Modal>
    </Stack>
  )
}

/** One installed module: its switches, settings, log, metrics, data and versions. */
export function InstalledModulePage() {
  const { t, i18n } = useTranslation()
  const { code = '' } = useParams()
  const [params, setParams] = useSearchParams()
  const tab = params.get('tab') ?? 'settings'
  const q = useInstalledModule(code)
  const sa = useServiceAccounts()
  const hasHooks = !!sa.data?.hooks.some((h) => h.module === code)
  return (
    <Stack>
      <BackLink to="/admin/modules">{t('admin.modules.title')}</BackLink>
      {q.isPending ? (
        <Loader />
      ) : q.isError ? (
        <Alert color="red">{errorText(t, q.error)}</Alert>
      ) : (
        <>
          <PageHeader icon={IconPuzzle} title={pickText(q.data.module.name, i18n.language) || code}
            description={<>{pickText(q.data.module.description, i18n.language)} <Code>{code}</Code> <Code>{q.data.module.version}</Code></>}
            actions={<InstalledBadges m={q.data.module} />} />
          <Controls view={q.data} />
          <Tabs value={tab} onChange={(v) => setParams({ tab: v ?? 'settings' }, { replace: true })} keepMounted={false}>
            <Tabs.List mb="lg">
              <Tabs.Tab value="settings" leftSection={<IconSettings size={16} />}>{t('admin.installed.tabs.settings')}</Tabs.Tab>
              {allActions(q.data).length > 0 && <Tabs.Tab value="actions" leftSection={<IconClick size={16} />}>{t('admin.installed.tabs.actions')}</Tabs.Tab>}
              <Tabs.Tab value="log" leftSection={<IconList size={16} />}>{t('admin.installed.tabs.log')}</Tabs.Tab>
              <Tabs.Tab value="trace" leftSection={<IconRoute size={16} />}>{t('admin.trace.title')}</Tabs.Tab>
              {q.data.metrics && <Tabs.Tab value="metrics" leftSection={<IconChartLine size={16} />}>{t('admin.installed.tabs.metrics')}</Tabs.Tab>}
              <Tabs.Tab value="data" leftSection={<IconDatabase size={16} />}
                rightSection={q.data.data.length + (q.data.kvKeys ?? 0) > 0 ? <CountBadge size="xs" variant="light" n={q.data.data.length + (q.data.kvKeys ?? 0)} /> : undefined}>
                {t('admin.installed.tabs.data')}
              </Tabs.Tab>
              {hasHooks && <Tabs.Tab value="webhooks" leftSection={<IconWebhook size={16} />}>{t('admin.installed.tabs.webhooks')}</Tabs.Tab>}
              <Tabs.Tab value="versions" leftSection={<IconHistory size={16} />}>{t('admin.installed.tabs.versions')}</Tabs.Tab>
            </Tabs.List>
            <Tabs.Panel value="settings">
              {/* A new version brings a new schema: the form starts again from it. */}
              <ModuleSettingsForm key={q.data.module.version} view={q.data} />
            </Tabs.Panel>
            {allActions(q.data).length > 0 && <Tabs.Panel value="actions"><Actions view={q.data} /></Tabs.Panel>}
            <Tabs.Panel value="log"><Logs code={code} /></Tabs.Panel>
            <Tabs.Panel value="trace">
              <ModuleTraces module={code} failed={params.get('failed') === '1'}
                onFailed={(on) => setParams({ tab: 'trace', ...(on && { failed: '1' }) }, { replace: true })} />
            </Tabs.Panel>
            {q.data.metrics && <Tabs.Panel value="metrics"><Metrics code={code} /></Tabs.Panel>}
            <Tabs.Panel value="data"><Data view={q.data} /></Tabs.Panel>
            {hasHooks && sa.data && <Tabs.Panel value="webhooks"><Webhooks code={code} sa={sa.data} /></Tabs.Panel>}
            <Tabs.Panel value="versions"><Versions view={q.data} /></Tabs.Panel>
          </Tabs>
        </>
      )}
    </Stack>
  )
}
