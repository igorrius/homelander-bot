import { Alert, Anchor, Breadcrumbs, Button, Card, Group, List, Loader, SimpleGrid, Stack, Text, Title } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { IconBuilding, IconLayoutGrid } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { Link, useParams } from 'react-router'
import { useHouse, useStatuses, useUpdateHouse } from '../../api/admin'
import { useAreas } from '../../api/stock'
import { formatArea } from '../../lib/area'
import { premiseTypes, userStatuses, type HouseStats } from '../../api/types'
import { errorText } from '../../lib/errors'
import { useLocalized } from '../../lib/localized'
import { entranceLabel } from '../../lib/premises'
import { HouseForm } from './HouseForm'
import { PageHeader } from '../../components/PageHeader'
import { useCan } from '../../lib/permissions'
import { ReadOnly } from '../../components/ReadOnly'

/** The house's areas: total, living, the average apartment and how many premises have an area. */
function AreaCard({ houseId }: { houseId: number }) {
  const { t, i18n } = useTranslation()
  const areas = useAreas()
  const a = areas.data?.houses.find((h) => h.houseId === houseId)
  const area = (v: number) => formatArea(v, i18n.language)
  return (
    <Card withBorder data-testid="house-area">
      <Text size="sm" c="dimmed">{t('admin.house.area')}</Text>
      {!a || a.withArea === 0 ? (
        <Text size="sm" mt={4}>{areas.isPending ? '…' : t('admin.house.areaNone')}</Text>
      ) : (
        <>
          <Text size="xl" fw={700} style={{ whiteSpace: 'nowrap' }}>{area(a.areaTotal)}</Text>
          <List size="xs" listStyleType="none" mt={4} c="dimmed">
            {a.areaLiving > 0 && <List.Item>{t('admin.house.areaLiving', { area: area(a.areaLiving) })}</List.Item>}
            {a.apartmentsWithArea > 0 && <List.Item>{t('admin.house.areaAverage', { area: area(a.apartmentAverage) })}</List.Item>}
            <List.Item>{t('admin.house.areaKnown', { with: a.withArea, total: a.premises })}</List.Item>
          </List>
        </>
      )}
    </Card>
  )
}

function Stats({ houseId, stats }: { houseId: number; stats: HouseStats }) {
  const { t } = useTranslation()
  const text = useLocalized()
  const statuses = useStatuses()
  const byResidency = (statuses.data ?? [])
    .map((s) => ({ name: text(s.names) || s.code, n: stats.byResidencyStatus[String(s.id)] ?? 0 }))
    .filter((x) => x.n > 0)
  const byUser = userStatuses.map((s) => ({ s, n: stats.byUserStatus[s] ?? 0 })).filter((x) => x.n > 0)
  const apartments = stats.byType.apartment ?? { total: 0, withResidents: 0 }
  const others = premiseTypes.filter((x) => x !== 'apartment' && stats.byType[x])
  return (
    <SimpleGrid cols={{ base: 1, sm: 2, lg: 3 }}>
      <Card withBorder>
        <Text size="sm" c="dimmed">{t('admin.house.withResidents')}</Text>
        <Text size="xl" fw={700}>{`${apartments.withResidents} / ${apartments.total}`}</Text>
        {others.length > 0 && (
          <List size="xs" listStyleType="none" mt={4} c="dimmed">
            {others.map((x) => (
              <List.Item key={x}>
                {t('admin.house.typeLine', { type: t(`premise.types.${x}`), with: stats.byType[x]?.withResidents ?? 0, total: stats.byType[x]?.total ?? 0 })}
              </List.Item>
            ))}
          </List>
        )}
      </Card>
      {(stats.byEntrance ?? []).length > 0 && (
        <Card withBorder>
          <Text size="sm" c="dimmed">{t('admin.house.byEntrance')}</Text>
          <List size="sm" listStyleType="none" mt={4} data-testid="house-entrances">
            {(stats.byEntrance ?? []).map((e) => (
              <List.Item key={e.id}>
                {t('admin.house.entranceLine', { entrance: entranceLabel(t, e), with: e.apartments.withResidents, total: e.apartments.total })}
              </List.Item>
            ))}
          </List>
        </Card>
      )}
      <AreaCard houseId={houseId} />
      <Card withBorder>
        <Text size="sm" c="dimmed">{t('admin.house.people')}</Text>
        <Text size="xl" fw={700}>{stats.people}</Text>
      </Card>
      <Card withBorder>
        <Text size="sm" c="dimmed">{t('admin.house.byResidencyStatus')}</Text>
        <List size="sm" listStyleType="none">
          {byResidency.map((x) => <List.Item key={x.name}>{`${x.name}: ${x.n}`}</List.Item>)}
        </List>
      </Card>
      <Card withBorder>
        <Text size="sm" c="dimmed">{t('admin.house.byUserStatus')}</Text>
        <List size="sm" listStyleType="none">
          {byUser.map((x) => <List.Item key={x.s}>{`${t(`userStatus.${x.s}`)}: ${x.n}`}</List.Item>)}
        </List>
      </Card>
    </SimpleGrid>
  )
}

export function HousePage() {
  const { t } = useTranslation()
  const id = Number(useParams().id)
  const detail = useHouse(id)
  const update = useUpdateHouse(id)
  const mayEdit = useCan('stock.manage')
  if (detail.isPending) return <Loader />
  if (detail.isError) return <Alert color="red">{errorText(t, detail.error)}</Alert>
  const { house, stats } = detail.data
  return (
    <Stack>
      <Breadcrumbs>
        <Anchor component={Link} to="/admin/houses" size="sm">
          {t('admin.nav.houses')}
        </Anchor>
        <Text size="sm" c="dimmed">
          {house.name}
        </Text>
      </Breadcrumbs>
      <PageHeader icon={IconBuilding} title={house.name} description={house.address || undefined}
        actions={
          <Button component={Link} to={`/admin/stock/${house.id}`} variant="light" leftSection={<IconLayoutGrid size={16} />}>
            {t('admin.house.openGrid')}
          </Button>
        } />
      <Stats houseId={house.id} stats={stats} />
      <Card withBorder>
        <Stack>
          <Group justify="space-between">
            <Title order={3}>{t('admin.house.settings')}</Title>
          </Group>
          <ReadOnly readOnly={!mayEdit}>
            <HouseForm key={JSON.stringify(house)} initial={house} busy={update.isPending} error={update.error}
              onSave={(v) => update.mutate(v, { onSuccess: () => notifications.show({ message: t('common.saved'), color: 'green' }) })} />
          </ReadOnly>
        </Stack>
      </Card>
    </Stack>
  )
}
