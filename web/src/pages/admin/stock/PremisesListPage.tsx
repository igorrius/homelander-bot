import { Alert, Anchor, Badge, Button, Card, CloseButton, Collapse, Group, Loader, NumberInput, Pagination, Select, Stack, Table, Text, TextInput } from '@mantine/core'
import { useDebouncedCallback, useDisclosure, useMediaQuery } from '@mantine/hooks'
import { IconFilter, IconSearch } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'
import { useHouses } from '../../../api/admin'
import { useModuleEnabled } from '../../../api/modules'
import { useEntrances, usePremises, type PremiseQuery } from '../../../api/stock'
import { premiseTypes, type PremiseType } from '../../../api/types'
import { EmptyState } from '../../../components/EmptyState'
import { formatArea } from '../../../lib/area'
import { errorText } from '../../../lib/errors'
import { entranceLabel, orderedHouses, premiseLabel } from '../../../lib/premises'
import { light, strong, typeColor } from './colors'
import { StockHeader } from './StockHeader'

const pageSize = 20

/** Every premise as a table: search by number, filters by house, floor, type and residents and area, 20 a page. */
export function PremisesListPage() {
  const { t, i18n } = useTranslation()
  const [params, setParams] = useSearchParams()
  const [search, setSearch] = useState(params.get('q') ?? '')
  const [floor, setFloor] = useState<number | string>(params.get('floor') ?? '')
  const houses = useHouses(true)
  const house = params.get('house')
  const type = params.get('type')
  const occupied = params.get('occupied')
  const area = params.get('area')
  const entrance = params.get('entrance')
  const ownership = params.get('ownership')
  const propertyOn = useModuleEnabled('property') === true
  const allEntrances = useEntrances()
  // The entrance column shows once any house has entrances; the filter, for a house that has them.
  const withEntrances = (allEntrances.data ?? []).length > 0
  const houseEntrances = (allEntrances.data ?? []).filter((e) => String(e.houseId) === house)
  const q: PremiseQuery = {
    q: params.get('q') || undefined,
    house: house === 'common' ? 'common' : house ? Number(house) : undefined,
    floor: params.get('floor') ? Number(params.get('floor')) : undefined,
    type: premiseTypes.includes(type as PremiseType) ? (type as PremiseType) : undefined,
    occupied: occupied === 'true' ? true : occupied === 'false' ? false : undefined,
    entrance: entrance === 'none' ? 'none' : Number(entrance) > 0 ? Number(entrance) : undefined,
    area: area === 'known' || area === 'missing' ? area : undefined,
    ownership: propertyOn && (ownership === 'verified' || ownership === 'pending' || ownership === 'none') ? ownership : undefined,
    page: Number(params.get('page')) > 0 ? Number(params.get('page')) : 1,
    pageSize,
  }
  const list = usePremises(q)
  const setParam = (key: string, value: string | null) =>
    setParams((prev) => {
      const next = new URLSearchParams(prev)
      if (value) next.set(key, value)
      else next.delete(key)
      if (key !== 'page') next.delete('page')
      if (key === 'house') next.delete('entrance')
      return next
    }, { replace: true })
  const searchLater = useDebouncedCallback((v: string) => setParam('q', v.trim() || null), 300)
  const floorLater = useDebouncedCallback((v: number | string) => setParam('floor', v === '' ? null : String(v)), 300)
  const total = list.data?.total ?? 0
  // On a phone the filters fold under a button, so the list starts on the first screen.
  const phone = useMediaQuery('(max-width: 48em)')
  const [filtersOpen, filters] = useDisclosure(false)
  const active = [house, entrance, params.get('floor'), type, occupied, area, propertyOn ? ownership : null].filter(Boolean).length
  const filterFields = (
    <>
      <Select label={t('admin.premises.house')} placeholder={t('admin.premises.any')} clearable value={house} w={180}
        data={[...orderedHouses(houses.data ?? []).map((h) => ({ value: String(h.id), label: h.name })), { value: 'common', label: t('premise.common') }]}
        onChange={(v) => setParam('house', v)} />
      {houseEntrances.length > 0 && (
        <Select label={t('admin.premises.entrance')} placeholder={t('admin.premises.any')} clearable value={entrance} w={150}
          data={[...houseEntrances.map((e) => ({ value: String(e.id), label: entranceLabel(t, e) })), { value: 'none', label: t('premise.noEntrance') }]}
          onChange={(v) => setParam('entrance', v)} />
      )}
      <NumberInput label={t('admin.premises.floor')} value={floor} allowDecimal={false} w={100}
        onChange={(v) => {
          setFloor(v)
          floorLater(v)
        }} />
      <Select label={t('admin.premises.type')} placeholder={t('admin.premises.any')} clearable value={type} w={170}
        data={premiseTypes.map((x) => ({ value: x, label: t(`premise.type.${x}`) }))} onChange={(v) => setParam('type', v)} />
      <Select label={t('admin.premises.occupied')} placeholder={t('admin.premises.any')} clearable value={occupied} w={160}
        data={[{ value: 'true', label: t('admin.premises.withResidents') }, { value: 'false', label: t('admin.premises.noResidents') }]}
        onChange={(v) => setParam('occupied', v)} />
      <Select label={t('admin.premises.area')} placeholder={t('admin.premises.any')} clearable value={area} w={150}
        data={[{ value: 'known', label: t('admin.premises.areaKnown') }, { value: 'missing', label: t('admin.premises.areaMissing') }]}
        onChange={(v) => setParam('area', v)} />
      {propertyOn && (
        <Select label={t('admin.premises.ownershipFilter')} placeholder={t('admin.premises.any')} clearable value={ownership} w={190}
          data={(['verified', 'pending', 'none'] as const).map((x) => ({ value: x, label: t(`admin.property.grid.${x}`) }))}
          onChange={(v) => setParam('ownership', v)} />
      )}
    </>
  )
  return (
    <Stack>
      <StockHeader view="list" />
      <Group align="flex-end" gap="sm">
        <TextInput label={t('admin.premises.search')} value={search} leftSection={<IconSearch size={16} />} w={160}
          onChange={(e) => {
            setSearch(e.currentTarget.value)
            searchLater(e.currentTarget.value)
          }}
          rightSection={search ? <CloseButton size="sm" aria-label={t('common.clear')} onClick={() => { setSearch(''); setParam('q', null) }} /> : undefined} />
        {phone && (
          <Button variant={active ? 'light' : 'default'} leftSection={<IconFilter size={16} />} onClick={filters.toggle} aria-expanded={filtersOpen}>
            {active ? `${t('admin.premises.filters')} · ${active}` : t('admin.premises.filters')}
          </Button>
        )}
        {!phone && filterFields}
      </Group>
      {phone && (
        <Collapse expanded={filtersOpen}>
          <Group align="flex-end" gap="sm">{filterFields}</Group>
        </Collapse>
      )}
      {list.isPending ? (
        <Loader />
      ) : list.isError ? (
        <Alert color="red">{errorText(t, list.error)}</Alert>
      ) : list.data.items.length === 0 ? (
        <Card>
          <EmptyState icon={IconSearch} title={t('admin.premises.empty')} />
        </Card>
      ) : (
        <Card p={0}>
          <Table.ScrollContainer minWidth={820}>
            <Table striped>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>{t('admin.stock.number')}</Table.Th>
                  <Table.Th>{t('admin.premises.house')}</Table.Th>
                  {withEntrances && <Table.Th>{t('admin.premises.entrance')}</Table.Th>}
                  <Table.Th>{t('admin.premises.floor')}</Table.Th>
                  <Table.Th>{t('admin.premises.type')}</Table.Th>
                  <Table.Th ta="right">{t('admin.premises.areaTotal')}</Table.Th>
                  <Table.Th ta="right">{t('admin.premises.areaLiving')}</Table.Th>
                  <Table.Th ta="right">{t('admin.premises.rooms')}</Table.Th>
                  <Table.Th>{t('admin.premises.residents')}</Table.Th>
                  <Table.Th>{t('admin.premises.origin')}</Table.Th>
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {list.data.items.map((p) => (
                  <Table.Tr key={p.id}>
                    <Table.Td>
                      <Anchor component={Link} to={`/admin/premises/${p.id}`} aria-label={premiseLabel(t, p)}>{p.number}</Anchor>
                    </Table.Td>
                    <Table.Td>{p.houseName || t('premise.common')}</Table.Td>
                    {withEntrances && <Table.Td style={{ whiteSpace: 'nowrap' }}>{p.entranceNumber ? entranceLabel(t, { number: p.entranceNumber, name: p.entranceName }) : '—'}</Table.Td>}
                    <Table.Td>{p.floor === null ? '—' : p.floor === 0 ? t('admin.stock.groundFloor') : p.floor}</Table.Td>
                    <Table.Td>
                      <Badge variant="light" style={{ background: light(typeColor[p.type]), color: strong(typeColor[p.type]) }}>
                        {t(`premise.type.${p.type}`)}
                      </Badge>
                    </Table.Td>
                    <Table.Td ta="right" style={{ whiteSpace: 'nowrap' }}>{formatArea(p.areaTotal, i18n.language)}</Table.Td>
                    <Table.Td ta="right" style={{ whiteSpace: 'nowrap' }}>{formatArea(p.areaLiving, i18n.language)}</Table.Td>
                    <Table.Td ta="right">{p.rooms ?? '—'}</Table.Td>
                    <Table.Td>{p.residents || '—'}</Table.Td>
                    <Table.Td><Text size="sm" c="dimmed">{t(`premise.origin.${p.origin}`)}</Text></Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        </Card>
      )}
      <Group justify="space-between">
        <Text size="sm" c="dimmed">{t('admin.premises.total', { count: total })}</Text>
        {total > pageSize && (
          <Pagination total={Math.ceil(total / pageSize)} value={q.page} onChange={(p) => setParam('page', String(p))}
            size={phone ? 'sm' : 'md'} siblings={phone ? 0 : 1} />
        )}
      </Group>
    </Stack>
  )
}
