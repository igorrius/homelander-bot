import { Alert, Button, Card, Group, Loader, Modal, NumberInput, Select, SimpleGrid, Stack, Tabs, Text, TextInput } from '@mantine/core'
import { IconBell, IconDoor, IconPalette, IconPencil, IconPlus, IconPrinter, IconSettings } from '@tabler/icons-react'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'
import { useCreatePoint, useDoorbellAdmin, useRemovePoint, useRenamePoint, useReplacePoint, useSaveDoorSettings, useSignTemplates, type DoorbellAdmin,
  type DoorPoint } from '../../api/doorbell'
import { ConfirmButton } from '../../components/ConfirmButton'
import { CountBadge } from '../../components/CountBadge'
import { SignPrint } from '../../components/doorbell/SignPrint'
import { EmptyState } from '../../components/EmptyState'
import { PageHeader } from '../../components/PageHeader'
import { errorText, useApiErrors } from '../../lib/errors'
import { useCan } from '../../lib/permissions'
import { ModuleGate } from './ModuleOff'
import { SignDesigns } from './SignDesigns'

function PointCard({ p, onPrint, onRename }: { p: DoorPoint; onPrint(): void; onRename(): void }) {
  const { t } = useTranslation()
  const replace = useReplacePoint()
  const remove = useRemovePoint()
  const error = replace.error ?? remove.error
  return (
    <Card withBorder data-testid={`point-${p.id}`}>
      <Group justify="space-between" gap="sm">
        <Stack gap={2} style={{ minWidth: 0 }}>
          <Text fw={600}>{p.title}</Text>
          <Text size="sm" c="dimmed">{t('admin.doorbell.points.calls', { n: p.calls })}</Text>
          {error && <Text size="sm" c="red">{errorText(t, error)}</Text>}
        </Stack>
        <Group gap="xs" grow preventGrowOverflow={false}>
          <Button size="xs" leftSection={<IconPrinter size={14} />} onClick={onPrint} data-testid={`point-print-${p.id}`}>{t('admin.doorbell.points.print')}</Button>
          {p.kind === 'community' && (
            <Button size="xs" variant="light" leftSection={<IconPencil size={14} />} onClick={onRename}>{t('admin.doorbell.points.rename')}</Button>
          )}
          <ConfirmButton size="xs" variant="light" message={t('doorbell.sign.replaceConfirm')} onConfirm={() => replace.mutate(p.id)}>
            {t('doorbell.sign.replace')}
          </ConfirmButton>
          <ConfirmButton size="xs" variant="light" color="red" message={t('admin.doorbell.points.removeConfirm', { place: p.title })} onConfirm={() => remove.mutate(p.id)}>
            {t('admin.doorbell.points.remove')}
          </ConfirmButton>
        </Group>
      </Group>
    </Card>
  )
}

/** The choice of a place that is neither an entrance nor a house. */
const ownName = 'own'

function AddPoint({ free, onDone }: { free: DoorbellAdmin['free']; onDone(id: number): void }) {
  const { t } = useTranslation()
  const create = useCreatePoint()
  const [place, setPlace] = useState<string | null>(null)
  const [name, setName] = useState('')
  const { message, fields } = useApiErrors(create.error)
  const submit = (e: FormEvent) => {
    e.preventDefault()
    const f = free.find((x) => key(x) === place)
    create.mutate(f ? { entranceId: f.entranceId, houseId: f.houseId } : { name }, { onSuccess: (p) => onDone(p.id) })
  }
  const key = (x: DoorbellAdmin['free'][number]) => (x.entranceId ? `e${x.entranceId}` : `h${x.houseId}`)
  return (
    <form onSubmit={submit}>
      <Stack>
        <Select label={t('admin.doorbell.points.where')} description={t('admin.doorbell.points.whereHint')} searchable value={place} onChange={setPlace} data-testid="point-place"
          data={[...free.map((x) => ({ value: key(x), label: x.title })), { value: ownName, label: t('admin.doorbell.points.own') }]} />
        {place === ownName && (
          <TextInput label={t('admin.doorbell.points.name')} description={t('admin.doorbell.points.nameHint')} value={name} maxLength={60} error={fields.name}
            onChange={(e) => setName(e.currentTarget.value)} data-testid="point-name" />
        )}
        {message && <Alert color="red" p="xs">{message}</Alert>}
        <Group justify="flex-end"><Button type="submit" disabled={!place} loading={create.isPending} data-testid="point-create">{t('admin.doorbell.points.create')}</Button></Group>
      </Stack>
    </form>
  )
}

function RenamePoint({ p, onDone }: { p: DoorPoint; onDone(): void }) {
  const { t } = useTranslation()
  const rename = useRenamePoint()
  const [name, setName] = useState(p.name)
  const { message, fields } = useApiErrors(rename.error)
  return (
    <form onSubmit={(e) => { e.preventDefault(); rename.mutate({ id: p.id, name }, { onSuccess: onDone }) }}>
      <Stack>
        <TextInput label={t('admin.doorbell.points.name')} value={name} maxLength={60} error={fields.name} onChange={(e) => setName(e.currentTarget.value)} />
        {message && <Alert color="red" p="xs">{message}</Alert>}
        <Group justify="flex-end"><Button type="submit" loading={rename.isPending}>{t('common.save')}</Button></Group>
      </Stack>
    </form>
  )
}

/** Places everyone passes, each with its sign to print, and how much they are used. */
function Points({ data }: { data: DoorbellAdmin }) {
  const { t } = useTranslation()
  const [adding, setAdding] = useState(false)
  const [printId, setPrintId] = useState<number | null>(null)
  const [renaming, setRenaming] = useState<DoorPoint | null>(null)
  const print = data.points.find((p) => p.id === printId)
  const add = <Button leftSection={<IconPlus size={16} />} onClick={() => setAdding(true)} data-testid="point-add">{t('admin.doorbell.points.add')}</Button>
  return (
    <Stack>
      <SimpleGrid cols={{ base: 2, sm: 3, lg: 6 }} spacing="sm">
        {(['calls', 'answered', 'declined', 'missed', 'spam', 'flatSigns'] as const).map((k) => (
          <Card key={k} withBorder padding="sm" data-testid={`door-stat-${k}`}>
            <Text size="xl" fw={700}>{data.stats[k]}</Text>
            <Text size="xs" c="dimmed">{t(`admin.doorbell.stats.${k}`)}</Text>
          </Card>
        ))}
      </SimpleGrid>
      <Text size="sm" c="dimmed">{t('admin.doorbell.stats.hint')}</Text>
      {data.points.length === 0 ? <EmptyState icon={IconDoor} title={t('admin.doorbell.points.empty')} hint={t('admin.doorbell.points.emptyHint')} action={add} /> : (
        <>
          <Group justify="flex-end">{add}</Group>
          <Stack gap="sm">{data.points.map((p) => <PointCard key={p.id} p={p} onPrint={() => setPrintId(p.id)} onRename={() => setRenaming(p)} />)}</Stack>
        </>
      )}
      <Modal opened={adding} onClose={() => setAdding(false)} title={t('admin.doorbell.points.add')}>
        {adding && <AddPoint free={data.free} onDone={(id) => { setAdding(false); setPrintId(id) }} />}
      </Modal>
      <Modal opened={print !== undefined} onClose={() => setPrintId(null)} title={t('admin.doorbell.points.signTitle', { place: print?.title })} size="xl">
        {print && <SignPrint of={{ pointId: print.id }} kind="entrance" />}
      </Modal>
      <Modal opened={renaming !== null} onClose={() => setRenaming(null)} title={t('admin.doorbell.points.rename')}>
        {renaming && <RenamePoint p={renaming} onDone={() => setRenaming(null)} />}
      </Modal>
    </Stack>
  )
}

function Settings({ data }: { data: DoorbellAdmin }) {
  const { t } = useTranslation()
  const save = useSaveDoorSettings()
  const [callsPerDay, setCallsPerDay] = useState(data.settings.callsPerDay)
  const { message, fields } = useApiErrors(save.error)
  return (
    <Card withBorder padding="lg" maw={720}>
      <Stack>
        <NumberInput label={t('admin.doorbell.settings.callsPerDay')} description={t('admin.doorbell.settings.callsPerDayHint')} min={1} max={500} maw={360}
          allowDecimal={false} value={callsPerDay} onChange={(n) => setCallsPerDay(Number(n) || 0)} error={fields.callsPerDay} data-testid="setting-callsPerDay" />
        <Text size="sm" c="dimmed">{t('admin.doorbell.settings.rules')}</Text>
        {message && <Alert color="red" p="xs">{message}</Alert>}
        <Group justify="flex-end" gap="sm">
          {save.isSuccess && callsPerDay === data.settings.callsPerDay && <Text size="sm" c="teal">{t('admin.vehicles.settings.saved')}</Text>}
          <Button loading={save.isPending} onClick={() => save.mutate({ callsPerDay })} data-testid="door-settings-save">{t('common.save')}</Button>
        </Group>
      </Stack>
    </Card>
  )
}

function StockTab({ part }: { part: 'points' | 'settings' }) {
  const { t, i18n } = useTranslation()
  const q = useDoorbellAdmin(i18n.language)
  if (q.isPending) return <Loader />
  if (q.isError) return <Alert color="red">{errorText(t, q.error)}</Alert>
  return part === 'points' ? <Points data={q.data} /> : <Settings data={q.data} />
}

function PointsCount() {
  const { i18n } = useTranslation()
  const n = useDoorbellAdmin(i18n.language).data?.points.length ?? 0
  return n > 0 ? <CountBadge n={n} variant="light" /> : null
}

function DesignsCount() {
  const { i18n } = useTranslation()
  const n = useSignTemplates(i18n.language).data?.items.filter((x) => x.id > 0).length ?? 0
  return n > 0 ? <CountBadge n={n} variant="light" /> : null
}

const tabs = ['points', 'designs', 'settings'] as const

/** The doorbell: places with a code, designs of the printed signs, and the module's settings. */
export function DoorbellAdminPage() {
  const { t } = useTranslation()
  const [params, setParams] = useSearchParams()
  const stock = useCan('stock.manage')
  const signs = useCan('signs.manage')
  const open = tabs.filter((x) => (x === 'designs' ? signs : stock))
  const tab = open.find((x) => x === params.get('tab')) ?? open[0]
  return (
    <Stack>
      <PageHeader icon={IconBell} title={t('admin.doorbell.title')} description={t('admin.doorbell.description')} />
      <ModuleGate code="doorbell">
        <Tabs value={tab} onChange={(v) => setParams(v ? { tab: v } : {}, { replace: true })} keepMounted={false}>
          <Tabs.List mb="lg">
            {stock && <Tabs.Tab value="points" leftSection={<IconDoor size={16} />} rightSection={<PointsCount />}>{t('admin.doorbell.tabs.points')}</Tabs.Tab>}
            {signs && <Tabs.Tab value="designs" leftSection={<IconPalette size={16} />} rightSection={<DesignsCount />}>{t('admin.doorbell.tabs.designs')}</Tabs.Tab>}
            {stock && <Tabs.Tab value="settings" leftSection={<IconSettings size={16} />}>{t('admin.doorbell.tabs.settings')}</Tabs.Tab>}
          </Tabs.List>
          {stock && <Tabs.Panel value="points"><StockTab part="points" /></Tabs.Panel>}
          {signs && <Tabs.Panel value="designs"><SignDesigns /></Tabs.Panel>}
          {stock && <Tabs.Panel value="settings"><StockTab part="settings" /></Tabs.Panel>}
        </Tabs>
      </ModuleGate>
    </Stack>
  )
}
