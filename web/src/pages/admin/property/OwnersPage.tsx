import { Alert, Anchor, Badge, Button, Card, Group, Loader, Pagination, Select, Stack, Text, TextInput } from '@mantine/core'
import { useDebouncedValue, useMediaQuery } from '@mantine/hooks'
import { IconBuildingStore, IconFileImport, IconPlus, IconSearch, IconUser, IconUsers } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'
import { fieldText, useFields, type FieldDef } from '../../../api/fields'
import { useOwners, type Owner, type OwnerFieldFilter, type OwnerListRecord } from '../../../api/property'
import { premisePlace } from '../../../lib/premises'
import { EmptyState } from '../../../components/EmptyState'
import { errorText } from '../../../lib/errors'
import { useLocalized } from '../../../lib/localized'
import { ModuleGate } from '../ModuleOff'
import { ImportModal } from './FieldsPage'
import { OwnerModal } from './OwnerModal'
import { PropertyHeader } from './PropertyHeader'

const pageSize = 20

function Owners() {
  const { t } = useTranslation()
  const phone = useMediaQuery('(max-width: 48em)')
  const [params, setParams] = useSearchParams()
  const q = params.get('q') ?? ''
  const page = Number(params.get('page') ?? '1') || 1
  const [debounced] = useDebouncedValue(q, 250)
  const label = useLocalized()
  const defs = useFields().data?.items ?? []
  // ?filter=<field id>:missing|filled keeps the owners whose current record has that field empty or filled;
  // ?filter=records:none the cards no record names (the ones that can be deleted).
  const raw = params.get('filter') ?? ''
  const [fid, op] = raw.split(':')
  const filter: OwnerFieldFilter | undefined = raw === 'records:none' ? { records: 'none' }
    : Number(fid) > 0 && (op === 'missing' || op === 'filled') ? { field: Number(fid), op } : undefined
  const shown = defs.filter((d) => d.listColumn && !d.archived)
  const owners = useOwners(debounced, page, pageSize, filter)
  const [creating, setCreating] = useState(false)
  const [importing, setImporting] = useState(false)
  const inUse = defs.filter((d) => !d.archived)
  const set = (k: string, v: string) =>
    setParams((p) => {
      const next = new URLSearchParams(p)
      if (v) next.set(k, v)
      else next.delete(k)
      if (k !== 'page') next.delete('page')
      return next
    }, { replace: true })
  const total = owners.data?.total ?? 0
  return (
    <Stack>
      <PropertyHeader view="owners" />
      <Group gap="xs" align="flex-start">
        <TextInput placeholder={t('admin.property.search')} aria-label={t('admin.property.search')} leftSection={<IconSearch size={16} />}
          value={q} onChange={(e) => set('q', e.currentTarget.value)} maw={420} miw={220} style={{ flex: 1 }} />
        <Select aria-label={t('admin.property.filter')} placeholder={t('admin.property.filter')} clearable maw={320} miw={200} style={{ flex: 1 }} data-testid="owners-field-filter"
          value={filter ? raw : null} onChange={(v) => set('filter', v ?? '')}
          data={[
            { value: 'records:none', label: t('admin.property.filterNoRecords') },
            ...defs.flatMap((d) => [
              { value: `${d.id}:missing`, label: t('admin.fields.filterMissing', { name: label(d.names) }) },
              { value: `${d.id}:filled`, label: t('admin.fields.filterFilled', { name: label(d.names) }) },
            ]),
          ]} />
        <Group gap="xs" ml="auto">
          {inUse.length > 0 && (
            <Button leftSection={<IconFileImport size={16} />} variant="default" onClick={() => setImporting(true)} data-testid="import-fields">
              {t('admin.fields.import')}</Button>
          )}
          <Button leftSection={<IconPlus size={16} />} variant="light" onClick={() => setCreating(true)} data-testid="create-owner">
            {t('admin.property.addOwner')}</Button>
        </Group>
      </Group>
      {creating && <OwnerModal onClose={() => setCreating(false)} />}
      {importing && <ImportModal names={new Map(inUse.map((d) => [d.code, label(d.names) || d.code]))} onClose={() => setImporting(false)} />}
      {owners.isPending ? (
        <Loader />
      ) : owners.isError ? (
        <Alert color="red">{errorText(t, owners.error)}</Alert>
      ) : owners.data.items.length === 0 ? (
        <EmptyState icon={IconUsers} title={t('admin.property.noResults')} />
      ) : (
        <Stack gap="xs" data-testid="owners-list">
          {owners.data.items.map((o) => (
            <Card key={o.id} withBorder p="sm">
              <Group justify="space-between" gap="xs" wrap="nowrap">
                <Group gap="sm" wrap="nowrap" miw={0}>
                  {o.kind === 'organisation' ? <IconBuildingStore size={20} style={{ flexShrink: 0 }} /> : <IconUser size={20} style={{ flexShrink: 0 }} />}
                  <Stack gap={0} miw={0}>
                    <Anchor component={Link} to={`/admin/property/owners/${o.id}`} fw={500} truncate="end">{o.name}</Anchor>
                    <Text size="xs" c="dimmed" truncate="end">{o.userName ? `${t('admin.property.user')}: ${o.userName}` : t('admin.property.noUser')}</Text>
                  </Stack>
                </Group>
                <Badge variant="light" color="gray" style={{ flexShrink: 0 }}>{t('admin.property.premisesCount', { count: o.premises })}</Badge>
              </Group>
              <OwnerRecords owner={o} shown={shown} />
            </Card>
          ))}
          {total > pageSize && (
            <Pagination total={Math.ceil(total / pageSize)} value={page} onChange={(p) => set('page', String(p))}
              size={phone ? 'sm' : 'md'} siblings={phone ? 0 : 1} />
          )}
        </Stack>
      )}
    </Stack>
  )
}

/** Every owner party, searchable by name, notes or searchable additional fields, 20 a page. */
/**
 * An owner's current records in the list as a small tree: each premise with its share, and under it, indented,
 * the fields shown in lists, one per line ("—" when empty, so a missing number is seen).
 */
// premiseOrder sorts an owner's premises the way people read an address: house, then apartments before other types, then number.
function premiseOrder(a: OwnerListRecord, b: OwnerListRecord): number {
  const x = a.premise, y = b.premise
  return x.houseName.localeCompare(y.houseName, undefined, { numeric: true })
    || Number(x.type !== 'apartment') - Number(y.type !== 'apartment')
    || x.type.localeCompare(y.type)
    || x.number.localeCompare(y.number, undefined, { numeric: true })
}

const recordsFolded = 3

function OwnerRecords({ owner, shown }: { owner: Owner; shown: FieldDef[] }) {
  const { t } = useTranslation()
  const label = useLocalized()
  const [open, setOpen] = useState(false)
  const recs = [...(owner.records ?? [])].sort(premiseOrder)
  if (recs.length === 0) return null
  // A short fold leaves nothing worth hiding: «Ще 1» costs as much room as the record itself.
  const fold = !open && recs.length > recordsFolded + 1
  const visible = fold ? recs.slice(0, recordsFolded) : recs
  return (
    <Stack gap={4} mt="xs" pl={32} data-testid={`owner-records-${owner.id}`}>
      {visible.map((r) => (
        <Group key={r.id} gap={6} wrap="wrap" align="baseline" data-testid={`owner-record-${r.id}`}>
          <Anchor component={Link} to={`/admin/premises/${r.premise.id}`} size="sm">{premisePlace(t, r.premise)}</Anchor>
          <Badge variant="outline" color="gray" size="sm" tt="none">{r.share}</Badge>
          {shown.length > 0 && (
            // The fields move to the next line together on a narrow screen, never split from each other.
            <Group gap={8} wrap="wrap">
              {shown.map((d) => (
                <Text key={d.code} size="xs" style={{ overflowWrap: 'anywhere' }}>
                  <Text span c="dimmed" size="xs">{`${label(d.names)}: `}</Text>
                  {fieldText(d, r.fields[d.code], label, t('common.yes'), t('common.no')) || '—'}
                </Text>
              ))}
            </Group>
          )}
        </Group>
      ))}
      {recs.length > recordsFolded + 1 && (
        <Anchor component="button" type="button" size="xs" ta="left" onClick={() => setOpen(!open)} data-testid={`owner-records-more-${owner.id}`}>
          {open ? t('admin.property.recordsLess') : t('admin.property.recordsMore', { n: recs.length - recordsFolded })}
        </Anchor>
      )}
    </Stack>
  )
}

export function OwnersPage() {
  return (
    <ModuleGate code="property">
      <Owners />
    </ModuleGate>
  )
}
