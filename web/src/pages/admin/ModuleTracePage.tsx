import { Accordion, Alert, Badge, Box, Button, Card, Group, Loader, Select, Stack, Switch, Text, ThemeIcon } from '@mantine/core'
import { IconArrowRight, IconBolt, IconClock, IconDatabase, IconHandClick, IconMessage, IconRobot, IconRoute, IconSettings, IconWebhook, type Icon } from '@tabler/icons-react'
import type { TFunction } from 'i18next'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'
import { pickText, useInstalledModules, useModuleTraces, type ModuleTrace, type ModuleTraceState, type ModuleTraceStep } from '../../api/installedModules'
import { BackLink } from '../../components/BackLink'
import { EmptyState } from '../../components/EmptyState'
import { PageHeader } from '../../components/PageHeader'
import { errorText } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'

const stateColor: Record<ModuleTraceState, string> = { ok: 'teal', retried: 'yellow', retrying: 'yellow', failed: 'red' }

/** Events by the start of their name: the locale key of what happened and its icon. */
const events: [prefix: string, key: string, icon: Icon][] = [
  ['webhook:', 'webhook', IconWebhook],
  ['schedule:', 'schedule', IconClock],
  ['data.changed:', 'data', IconDatabase],
  ['bus:', 'bus', IconBolt],
  ['group.message', 'groupMessage', IconMessage],
  ['message:', 'message', IconMessage],
  ['chat.join_request', 'joinRequest', IconMessage],
  ['button', 'button', IconHandClick],
  ['action:', 'action', IconHandClick],
  ['view:', 'view', IconHandClick],
  ['call:', 'call', IconHandClick],
  ['form:', 'form', IconHandClick],
  ['method:', 'method', IconArrowRight],
  ['install', 'install', IconRobot],
  ['upgrade', 'upgrade', IconRobot],
  ['settings.changed', 'settings', IconSettings],
]

/** What happened, in words. An event the panel does not know keeps its own name. */
function eventOf(t: TFunction, event: string): { text: string; icon: Icon } {
  const found = events.find(([prefix]) => (prefix.endsWith(':') ? event.startsWith(prefix) : event === prefix))
  if (!found) return { text: event, icon: IconBolt }
  return { text: t(`admin.trace.event.${found[1]}`, { on: event.slice(found[0].length) }), icon: found[2] }
}

function duration(ms: number, lang: string): string {
  const inSeconds = ms >= 1000
  return new Intl.NumberFormat(lang, { style: 'unit', unit: inSeconds ? 'second' : 'millisecond', unitDisplay: 'short', maximumFractionDigits: inSeconds ? 1 : 0 })
    .format(inSeconds ? ms / 1000 : Math.max(1, ms))
}

/** How deep each step is under the one that started the chain. A step whose cause is not kept any more counts as first. */
function depths(steps: ModuleTraceStep[]): number[] {
  const by = new Map<string, number>()
  return steps.map((s) => {
    const d = by.has(s.parent) ? by.get(s.parent)! + 1 : 0
    by.set(s.step, d)
    return d
  })
}

function StepRow({ step: s, depth, name }: { step: ModuleTraceStep; depth: number; name: string }) {
  const { t, i18n } = useTranslation()
  // A long chain stops moving right, so its text keeps room on a phone.
  const level = Math.min(depth, 4)
  return (
    <Box pl={{ base: level * 14, sm: level * 32 }} data-testid="trace-step" data-depth={depth}>
      <Card withBorder padding="sm">
        <Group justify="space-between" align="flex-start" wrap="nowrap" gap="sm">
          <Group gap="sm" align="flex-start" wrap="nowrap" style={{ minWidth: 0 }}>
            <ThemeIcon variant="light" size={32} color={stateColor[s.state]} aria-hidden>
              <IconRobot size={18} stroke={1.6} />
            </ThemeIcon>
            <Stack gap={2} style={{ minWidth: 0, overflowWrap: 'anywhere' }}>
              <Text fw={600} size="sm">{name}</Text>
              <Text size="sm" c="dimmed">{eventOf(t, s.event).text}</Text>
              {s.did.map((d) => (
                <Text key={`${d.call} ${d.on ?? ''}`} size="sm">
                  {t(`admin.trace.did.${d.call.replace('.', '_')}`, { on: d.on ?? '', defaultValue: d.call })}
                  {d.times > 1 && ` × ${d.times}`}
                </Text>
              ))}
              {/* The lines after the first are the code's stack: the module's log has them. */}
              {s.error && <Text size="sm" c="red">{s.error.split('\n')[0]}</Text>}
              {s.attempts > 1 && <Text size="sm" c={s.state === 'failed' ? 'red' : 'dimmed'}>{t('admin.trace.attempts', { n: s.attempts })}</Text>}
            </Stack>
          </Group>
          <Text size="xs" c="dimmed" style={{ whiteSpace: 'nowrap' }} mt={3}>{duration(s.durationMs, i18n.language)}</Text>
        </Group>
      </Card>
    </Box>
  )
}

function Chain({ trace, nameOf }: { trace: ModuleTrace; nameOf: (code: string) => string }) {
  const { t, i18n } = useTranslation()
  const first = trace.steps[0]
  const { text, icon: IconC } = eventOf(t, first.event)
  const modules = new Set(trace.steps.map((s) => s.module)).size
  const depth = depths(trace.steps)
  return (
    <Accordion.Item value={trace.trace} data-testid="trace">
      <Accordion.Control>
        <Group gap="sm" wrap="nowrap" align="center" pr="sm">
          <ThemeIcon variant="light" size={36} color={stateColor[trace.state]} aria-hidden>
            <IconC size={20} stroke={1.6} />
          </ThemeIcon>
          <Stack gap={0} flex={1} style={{ minWidth: 0, overflowWrap: 'anywhere' }}>
            <Text fw={600} size="sm">{text}</Text>
            <Text size="xs" c="dimmed">
              {formatDateTime(trace.at, i18n.language)}, {modules === 1 ? nameOf(first.module) : t('admin.trace.modules', { count: modules })}
            </Text>
          </Stack>
          <Badge variant="light" color={stateColor[trace.state]} tt="none" style={{ flexShrink: 0 }}>{t(`admin.trace.state.${trace.state}`)}</Badge>
        </Group>
      </Accordion.Control>
      <Accordion.Panel>
        <Stack gap="xs">
          {trace.steps.map((s, i) => <StepRow key={s.step} step={s} depth={depth[i]} name={nameOf(s.module)} />)}
        </Stack>
      </Accordion.Panel>
    </Accordion.Item>
  )
}

/** The chains, newest first, with the ones that failed on demand. A module narrows them to those it took part in. */
export function ModuleTraces({ module, failed, onFailed, picker }: { module: string; failed: boolean; onFailed(on: boolean): void; picker?: ReactNode }) {
  const { t, i18n } = useTranslation()
  const installed = useInstalledModules()
  const q = useModuleTraces(module, failed)
  const nameOf = (code: string) => pickText(installed.data?.items.find((m) => m.code === code)?.name, i18n.language) || code
  const chains = q.data?.pages.flatMap((p) => p.items) ?? []
  return (
    <Stack>
      <Group align="center" justify="space-between" gap="sm">
        {picker}
        <Switch label={t('admin.trace.onlyFailed')} checked={failed} onChange={(e) => onFailed(e.currentTarget.checked)} />
      </Group>
      {q.isPending ? (
        <Loader />
      ) : q.isError ? (
        <Alert color="red">{errorText(t, q.error)}</Alert>
      ) : chains.length === 0 ? (
        <EmptyState icon={IconRoute} title={t(failed ? 'admin.trace.noFailed' : 'admin.trace.empty')} />
      ) : (
        <>
          <Accordion variant="separated"
            styles={{ item: { background: 'var(--mantine-color-body)', border: '1px solid var(--mantine-color-default-border)' } }}>
            {chains.map((c) => <Chain key={c.trace} trace={c} nameOf={nameOf} />)}
          </Accordion>
          {q.hasNextPage && (
            <Group>
              <Button variant="default" size="xs" loading={q.isFetchingNextPage} onClick={() => void q.fetchNextPage()}>{t('admin.installed.older')}</Button>
            </Group>
          )}
        </>
      )}
    </Stack>
  )
}

/** The event trace: what started the modules, which passed an event to which, and where it failed. */
export function ModuleTracePage() {
  const { t, i18n } = useTranslation()
  const [params, setParams] = useSearchParams()
  const module = params.get('module') ?? ''
  const installed = useInstalledModules()
  const set = (key: string, value: string) => setParams((p) => {
    if (value) p.set(key, value)
    else p.delete(key)
    return p
  }, { replace: true })
  return (
    <Stack maw={960}>
      <BackLink to="/admin/modules">{t('admin.modules.title')}</BackLink>
      <PageHeader icon={IconRoute} title={t('admin.trace.title')} description={t('admin.trace.description')} />
      <ModuleTraces module={module} failed={params.get('failed') === '1'} onFailed={(on) => set('failed', on ? '1' : '')} picker={
        <Select aria-label={t('admin.trace.module')} w={{ base: '100%', xs: 260 }} value={module} allowDeselect={false}
          data={[{ value: '', label: t('admin.trace.all') }, ...(installed.data?.items ?? []).map((m) => ({ value: m.code, label: pickText(m.name, i18n.language) || m.code }))]}
          onChange={(v) => set('module', v ?? '')} />
      } />
    </Stack>
  )
}
