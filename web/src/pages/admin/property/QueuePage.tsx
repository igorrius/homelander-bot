import { Alert, Anchor, Badge, Button, Card, Group, Loader, Pagination, Select, SimpleGrid, Stack, Text, Tooltip } from '@mantine/core'
import { useMediaQuery } from '@mantine/hooks'
import { notifications } from '@mantine/notifications'
import { IconArrowLeft, IconChecklist, IconCircleCheck, IconPaperclip } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'
import { useHouses } from '../../../api/admin'
import { fieldText, useOwnershipFields } from '../../../api/fields'
import { formatDay, usePropertyQueue, useRecordAction, type QueueItem } from '../../../api/property'
import { useEntrances, type HouseKey } from '../../../api/stock'
import { EmptyState } from '../../../components/EmptyState'
import { errorText } from '../../../lib/errors'
import { formatDateTime } from '../../../lib/format'
import { useLocalized } from '../../../lib/localized'
import { entranceLabel, orderedHouses, premisePlace } from '../../../lib/premises'
import { ModuleGate } from '../ModuleOff'
import { DocumentViewer } from './DocumentViewer'
import { FieldsEdit } from './FieldValues'
import { PropertyHeader } from './PropertyHeader'
import { ReasonModal } from './ReasonModal'
import { StateBadge } from './StateBadge'

const pageSize = 10

/** "o12" for ownership 12, "p3" for power of attorney 3: the item picked in the URL. */
const itemKey = (it: QueueItem) => (it.ownership ? `o${it.ownership.id}` : `p${it.poa!.id}`)

function Fact({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div style={{ minWidth: 0 }}>
      <Text size="xs" c="dimmed">{label}</Text>
      <Text size="sm" style={{ overflowWrap: 'anywhere' }}>{children}</Text>
    </div>
  )
}

/** What a pending record says, as the checker compares it with the papers. */
export function RecordFacts({ item }: { item: QueueItem }) {
  const { t, i18n } = useTranslation()
  const o = item.ownership
  const p = item.poa
  const rec = o ?? p!
  const defs = useOwnershipFields()
  const label = useLocalized()
  return (
    <SimpleGrid cols={{ base: 1, xs: 2 }} spacing="sm" verticalSpacing="xs">
      <Fact label={t('admin.property.premise')}>
        <Anchor component={Link} to={`/admin/premises/${item.premise.id}`}>{premisePlace(t, item.premise)}</Anchor>
      </Fact>
      <Fact label={t('admin.property.owner')}>
        <Anchor component={Link} to={`/admin/property/owners/${item.owner.id}`}>{item.owner.name}</Anchor>
        {item.owner.kind === 'organisation' && <Text span c="dimmed">{` · ${t('admin.property.ownerKind.organisation')}`}</Text>}
      </Fact>
      {o && <Fact label={t('admin.property.share')}>{o.share}</Fact>}
      {o && defs.filter((d) => d.listColumn).map((d) => (
        <Fact key={d.code} label={label(d.names)}>{fieldText(d, o.fields?.[d.code], label, t('common.yes'), t('common.no')) || '—'}</Fact>
      ))}
      {p && <Fact label={t('admin.property.rep')}>{p.repUserName || p.repName}</Fact>}
      {p && <Fact label={t('admin.property.scope')}>{p.scope}</Fact>}
      <Fact label={t('admin.property.from')}>{formatDay(rec.validFrom, i18n.language)}</Fact>
      {rec.validTo && <Fact label={o ? t('admin.property.ownershipTo') : t('admin.property.poaTo')}>{formatDay(rec.validTo, i18n.language)}</Fact>}
      {rec.createdBy && <Fact label={t('admin.property.enteredBy')}>{`${rec.createdBy.name}, ${formatDateTime(rec.createdAt, i18n.language)}`}</Fact>}
    </SimpleGrid>
  )
}

/** Marks a record a resident submitted from the cabinet. */
function CabinetBadge({ size }: { size?: 'sm' }) {
  const { t } = useTranslation()
  return (
    <Tooltip label={t('admin.property.fromCabinetHint')} withinPortal>
      <Badge variant="outline" color="grape" size={size} data-testid="from-cabinet">{t('admin.property.fromCabinet')}</Badge>
    </Tooltip>
  )
}

/** One pending record opened: the data and the actions next to its documents. */
function QueueDetail({ item, onDone }: { item: QueueItem; onDone(): void }) {
  const { t, i18n } = useTranslation()
  const kind = item.ownership ? 'ownership' : 'poa'
  const id = (item.ownership ?? item.poa!).id
  const action = useRecordAction(kind)
  const defs = useOwnershipFields()
  const [rejecting, setRejecting] = useState(false)
  const noDocs = item.documents.length === 0
  const verify = () =>
    action.mutate({ id, action: 'verify' }, {
      onSuccess: () => {
        notifications.show({ message: t('admin.property.saved'), color: 'green' })
        onDone()
      },
    })
  return (
    <SimpleGrid cols={{ base: 1, md: 2 }} spacing="md" data-testid="queue-detail">
      <Card withBorder>
        <Stack gap="md">
          <Group justify="space-between" gap="xs">
            <Group gap="xs">
              <Badge variant="light">{t(`admin.property.kind.${kind}`)}</Badge>
              {(item.ownership ?? item.poa!).source === 'cabinet' && <CabinetBadge />}
            </Group>
            <StateBadge state="pending" />
          </Group>
          <RecordFacts item={item} />
          {item.ownership && <FieldsEdit rec={item.ownership} defs={defs} />}
          {item.poa && !item.grantorOwns && (
            <Alert color="yellow" p="xs" data-testid="grantor-warning"><Text size="sm">{t('admin.property.grantorNotOnRecord')}</Text></Alert>
          )}
          {item.ownership && (
            <Alert color={item.shares.ok ? 'green' : item.shares.sum === '0/1' ? 'gray' : 'yellow'} p="xs">
              <Text size="sm">
                {item.shares.ok ? t('admin.property.sharesLine', { sum: item.shares.sum })
                  : item.shares.sum === '0/1' ? t('admin.property.noVerifiedShares')
                    : t('admin.property.sharesWarning', { sum: item.shares.sum, date: formatDay(item.shares.day, i18n.language) })}
              </Text>
            </Alert>
          )}
          {action.error && <Alert color="red">{errorText(t, action.error)}</Alert>}
          <Group gap="sm">
            <Tooltip label={t('admin.property.verifyHint')} disabled={!noDocs}>
              <Button color="green" leftSection={<IconCircleCheck size={16} />} onClick={verify} loading={action.isPending && !rejecting}
                disabled={noDocs} data-testid="verify">
                {t('admin.property.verify')}
              </Button>
            </Tooltip>
            <Button color="red" variant="light" onClick={() => setRejecting(true)} data-testid="reject">{t('admin.property.reject')}</Button>
          </Group>
        </Stack>
      </Card>
      <DocumentViewer documents={item.documents} />
      <ReasonModal opened={rejecting} title={t('admin.property.rejectTitle')} hint={t('admin.property.rejectHint')}
        action={t('admin.property.reject').replace('…', '')} error={action.error} busy={action.isPending}
        onClose={() => { setRejecting(false); action.reset() }}
        onConfirm={(reason) => action.mutate({ id, action: 'reject', reason }, { onSuccess: () => { setRejecting(false); onDone() } })} />
    </SimpleGrid>
  )
}

/** A pending record in the list. */
function QueueRow({ item, onOpen }: { item: QueueItem; onOpen(): void }) {
  const { t, i18n } = useTranslation()
  const rec = item.ownership ?? item.poa!
  return (
    <Card withBorder p="sm" component="button" type="button" onClick={onOpen} data-testid="queue-item"
      style={{ display: 'block', width: '100%', textAlign: 'left', cursor: 'pointer', font: 'inherit', color: 'inherit' }}>
      <Group justify="space-between" gap="xs" wrap="nowrap" align="flex-start">
        <Stack gap={2} miw={0}>
          <Text size="sm" fw={500} truncate="end">{premisePlace(t, item.premise)}</Text>
          <Text size="sm" c="dimmed" truncate="end">
            {item.ownership ? `${item.owner.name} · ${item.ownership.share}` : `${item.owner.name} → ${item.poa!.repUserName || item.poa!.repName}`}
          </Text>
          <Text size="xs" c="dimmed">{formatDateTime(rec.updatedAt, i18n.language)}</Text>
        </Stack>
        <Stack gap={4} align="flex-end" style={{ flexShrink: 0 }}>
          <Badge variant="light" size="sm">{t(`admin.property.kind.${item.kind}`)}</Badge>
          {rec.source === 'cabinet' && <CabinetBadge size="sm" />}
          <Group gap={4} c={item.documents.length ? undefined : 'red'}>
            <IconPaperclip size={14} />
            <Text size="xs">{item.documents.length}</Text>
          </Group>
        </Stack>
      </Group>
    </Card>
  )
}

function Queue() {
  const { t } = useTranslation()
  const phone = useMediaQuery('(max-width: 48em)')
  const [params, setParams] = useSearchParams()
  const houseParam = params.get('house')
  const house: HouseKey | undefined = houseParam === 'common' ? 'common' : houseParam ? Number(houseParam) : undefined
  const entrance = params.get('entrance') ? Number(params.get('entrance')) : undefined
  const page = Number(params.get('page') ?? '1') || 1
  const picked = params.get('item')
  const houses = useHouses(false)
  const entrances = useEntrances()
  const queue = usePropertyQueue({ house, entrance, page, pageSize })
  const set = (k: string, v: string | null) =>
    setParams((p) => {
      const next = new URLSearchParams(p)
      if (v) next.set(k, v)
      else next.delete(k)
      if (k !== 'page' && k !== 'item') next.delete('page')
      if (k === 'house') next.delete('entrance')
      if (k !== 'item') next.delete('item')
      return next
    })
  const houseEntrances = typeof house === 'number' ? (entrances.data ?? []).filter((e) => e.houseId === house) : []
  const items = queue.data?.items ?? []
  const open = picked ? items.find((it) => itemKey(it) === picked) : undefined
  const total = queue.data?.total ?? 0
  return (
    <Stack>
      <PropertyHeader view="queue" />
      <Group gap="sm" align="flex-end">
        <Select aria-label={t('admin.property.house')} w={{ base: '100%', xs: 220 }}
          data={[{ value: '', label: t('admin.property.allHouses') },
            ...orderedHouses(houses.data ?? []).map((h) => ({ value: String(h.id), label: h.name })),
            { value: 'common', label: t('premise.common') }]}
          value={houseParam ?? ''} onChange={(v) => set('house', v || null)} allowDeselect={false} />
        {houseEntrances.length > 0 && (
          <Select aria-label={t('admin.property.entrance')} w={{ base: '100%', xs: 200 }}
            data={[{ value: '', label: t('admin.property.allEntrances') }, ...houseEntrances.map((e) => ({ value: String(e.id), label: entranceLabel(t, e) }))]}
            value={params.get('entrance') ?? ''} onChange={(v) => set('entrance', v || null)} allowDeselect={false} />
        )}
      </Group>
      {queue.isPending ? (
        <Loader />
      ) : queue.isError ? (
        <Alert color="red">{errorText(t, queue.error)}</Alert>
      ) : open ? (
        <Stack gap="sm">
          <Group>
            <Button variant="subtle" size="compact-sm" leftSection={<IconArrowLeft size={14} />} onClick={() => set('item', null)}>
              {t('admin.property.queue')}
            </Button>
          </Group>
          <QueueDetail key={picked} item={open} onDone={() => set('item', null)} />
        </Stack>
      ) : items.length === 0 ? (
        <EmptyState icon={IconChecklist} title={t('admin.property.queueEmpty')} />
      ) : (
        <Stack gap="xs">
          <Text size="sm" c="dimmed">{t('admin.property.pick')}</Text>
          <SimpleGrid cols={{ base: 1, md: 2 }} spacing="xs" data-testid="queue-list">
            {items.map((it) => <QueueRow key={itemKey(it)} item={it} onOpen={() => set('item', itemKey(it))} />)}
          </SimpleGrid>
          {total > pageSize && (
            <Pagination total={Math.ceil(total / pageSize)} value={page} onChange={(p) => set('page', String(p))}
              size={phone ? 'sm' : 'md'} siblings={phone ? 0 : 1} />
          )}
        </Stack>
      )}
    </Stack>
  )
}

/** The verification queue: records waiting for a check, newest first, each opened next to its documents. */
export function QueuePage() {
  return (
    <ModuleGate code="property">
      <Queue />
    </ModuleGate>
  )
}
