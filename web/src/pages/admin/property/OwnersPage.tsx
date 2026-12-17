import { Alert, Anchor, Badge, Button, Card, Group, Loader, Pagination, Select, Stack, Text, TextInput } from '@mantine/core'
import { useDebouncedValue, useMediaQuery } from '@mantine/hooks'
import { IconBuildingStore, IconPlus, IconSearch, IconUser, IconUsers } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'
import { fieldText, useFields } from '../../../api/fields'
import { useOwners, type Owner, type OwnerFieldFilter } from '../../../api/property'
import { EmptyState } from '../../../components/EmptyState'
import { errorText } from '../../../lib/errors'
import { useLocalized } from '../../../lib/localized'
import { ModuleGate } from '../ModuleOff'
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
  const shown = defs.filter((d) => d.listColumn)
  const columns = (o: Owner) => shown
    .map((d) => [label(d.names), (o.fields?.[d.code] ?? []).map((v) => fieldText(d, v, label, t('common.yes'), t('common.no'))).join(', ')] as const)
    .filter(([, v]) => v !== '')
    .map(([n, v]) => `${n}: ${v}`)
    .join(' · ')
  const owners = useOwners(debounced, page, pageSize, filter)
  const [creating, setCreating] = useState(false)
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
          value={q} onChange={(e) => set('q', e.currentTarget.value)} maw={420} style={{ flex: 1 }} />
        <Select aria-label={t('admin.property.filter')} placeholder={t('admin.property.filter')} clearable maw={320} data-testid="owners-field-filter"
          value={filter ? raw : null} onChange={(v) => set('filter', v ?? '')}
          data={[
            { value: 'records:none', label: t('admin.property.filterNoRecords') },
            ...defs.flatMap((d) => [
              { value: `${d.id}:missing`, label: t('admin.fields.filterMissing', { name: label(d.names) }) },
              { value: `${d.id}:filled`, label: t('admin.fields.filterFilled', { name: label(d.names) }) },
            ]),
          ]} />
        <Button leftSection={<IconPlus size={16} />} variant="light" ml="auto" onClick={() => setCreating(true)} data-testid="create-owner">
          {t('admin.property.addOwner')}</Button>
      </Group>
      {creating && <OwnerModal onClose={() => setCreating(false)} />}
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
                    {columns(o) && <Text size="xs" style={{ overflowWrap: 'anywhere' }} data-testid={`owner-columns-${o.id}`}>{columns(o)}</Text>}
                  </Stack>
                </Group>
                <Badge variant="light" color="gray" style={{ flexShrink: 0 }}>{t('admin.property.premisesCount', { count: o.premises })}</Badge>
              </Group>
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
export function OwnersPage() {
  return (
    <ModuleGate code="property">
      <Owners />
    </ModuleGate>
  )
}
