import { Alert, Badge, Box, Card, Group, Paper, SimpleGrid, Skeleton, Stack, Text, ThemeIcon, Title } from '@mantine/core'
import { IconBuilding, IconHome } from '@tabler/icons-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { useMyHome } from '../../api/cabinet'
import { useMyModules } from '../../api/modules'
import { useMyProperty, type MyPremise } from '../../api/myProperty'
import type { Home } from '../../api/types'
import { formatArea } from '../../lib/area'
import { errorText } from '../../lib/errors'
import { useLocalized } from '../../lib/localized'
import { entranceLabel, premiseLabel } from '../../lib/premises'
import { CommunityNumbers } from '../../components/CommunityReports'
import { OwnershipBlock } from './OwnershipBlock'

function Fact({ label, children }: { label: string; children: ReactNode }) {
  return (
    <Stack gap={2}>
      <Text size="xs" c="dimmed" tt="uppercase" fw={600}>
        {label}
      </Text>
      <Text component="div" fw={600}>
        {children}
      </Text>
    </Stack>
  )
}

/** Ownership documents of a premise: hidden while the Property module is off; a placeholder while loading. */
type PropertyState = { on: false } | { on: true; loading: boolean; byId: Map<number, MyPremise> }

function HomeBlock({ home, property }: { home: Home; property: PropertyState }) {
  const { t, i18n } = useTranslation()
  const text = useLocalized()
  const status = text(home.statusNames)
  return (
    <Paper withBorder p="md" data-testid={`cabinet-home-${home.id}`}>
      <Group gap="sm" wrap="nowrap" align="flex-start">
        <ThemeIcon variant="light" size={40} radius="md">
          <IconBuilding size={22} stroke={1.6} />
        </ThemeIcon>
        <Stack gap={0} style={{ minWidth: 0 }}>
          <Text fw={650}>{home.houseName || t('premise.common')}</Text>
          {home.address && (
            <Text size="sm" c="dimmed">
              {home.address}
            </Text>
          )}
        </Stack>
      </Group>
      <SimpleGrid cols={{ base: 2, xs: 4 }} spacing="sm" mt="md">
        <Fact label={t('cabinet.myHome.premise')}>{premiseLabel(t, home)}</Fact>
        {home.entranceNumber != null && (
          <Fact label={t('cabinet.myHome.entrance')}>{entranceLabel(t, { number: home.entranceNumber, name: home.entranceName ?? '' })}</Fact>
        )}
        {home.floor != null && <Fact label={t('cabinet.myHome.floor')}>{home.floor === 0 ? t('admin.stock.groundFloor') : home.floor}</Fact>}
        {home.floors != null && <Fact label={t('cabinet.myHome.floors')}>{home.floors}</Fact>}
        {home.areaTotal != null && <Fact label={t('cabinet.myHome.areaTotal')}>{formatArea(home.areaTotal, i18n.language)}</Fact>}
        {home.areaLiving != null && <Fact label={t('cabinet.myHome.areaLiving')}>{formatArea(home.areaLiving, i18n.language)}</Fact>}
        {home.rooms != null && <Fact label={t('cabinet.myHome.rooms')}>{home.rooms}</Fact>}
        {status && (
          <Fact label={t('cabinet.myHome.status')}>
            <Badge variant="light" size="md" radius="sm">
              {status}
            </Badge>
            {home.proxyStatusNames && (
              <Badge variant="light" color="grape" size="md" radius="sm" ml="xs" title={t('premise.proxyHint')} data-testid={`cabinet-proxy-${home.id}`}>
                {t('premise.proxyStatus', { status: text(home.proxyStatusNames) })}
              </Badge>
            )}
          </Fact>
        )}
      </SimpleGrid>
      {property.on && (
        <Box mt="md">
          {property.loading ? <Skeleton h={60} /> : (
            <OwnershipBlock premise={property.byId.get(home.premiseId)} premiseId={home.premiseId} canSubmit
              title={[home.houseName || t('premise.common'), premiseLabel(t, home)].join(' · ')} />
          )}
        </Box>
      )}
    </Paper>
  )
}

/** A premise the user has records on but does not live in (a flat they own elsewhere): its records only. */
function RecordsOnly({ premise }: { premise: MyPremise }) {
  const { t } = useTranslation()
  const label = [premise.houseName || t('premise.common'), premiseLabel(t, premise)].join(' · ')
  return (
    <Paper withBorder p="md" data-testid={`cabinet-records-${premise.premiseId}`}>
      <Group gap="sm" wrap="nowrap" mb="sm">
        <ThemeIcon variant="light" color="gray" size={40} radius="md">
          <IconBuilding size={22} stroke={1.6} />
        </ThemeIcon>
        <Text fw={650} style={{ overflowWrap: 'anywhere' }}>{label}</Text>
      </Group>
      <OwnershipBlock premise={premise} premiseId={premise.premiseId} canSubmit={false} title={label} />
    </Paper>
  )
}

/** "My home": every premise of the signed-in user, with its house. */
export function MyHomeCard() {
  const { t } = useTranslation()
  const home = useMyHome()
  const on = useMyModules().data?.some((m) => m.code === 'property') ?? false
  const mine = useMyProperty(on)
  const list = mine.data?.premises ?? []
  const property: PropertyState = on ? { on, loading: mine.isPending, byId: new Map(list.map((p) => [p.premiseId, p])) } : { on }
  const lived = new Set((home.data?.homes ?? []).map((h) => h.premiseId))
  const elsewhere = list.filter((p) => !lived.has(p.premiseId) && p.records.length > 0)
  return (
    <Card>
      <Group gap="xs" mb="md">
        <IconHome size={20} stroke={1.7} color="var(--mantine-color-teal-filled)" />
        <Title order={2} size="h4">
          {t('cabinet.myHome.title')}
        </Title>
      </Group>
      {home.isPending ? (
        <Skeleton h={110} />
      ) : home.error ? (
        <Alert color="red">{errorText(t, home.error)}</Alert>
      ) : home.data.homes.length === 0 ? (
        <Stack gap={4}>
          <Text fw={500}>{t('cabinet.myHome.empty')}</Text>
          <Text size="sm" c="dimmed">
            {t('cabinet.myHome.emptyHint')}
          </Text>
        </Stack>
      ) : (
        <Stack gap="sm">
          {home.data.homes.map((h) => (
            <HomeBlock key={h.id} home={h} property={property} />
          ))}
          {elsewhere.map((p) => <RecordsOnly key={p.premiseId} premise={p} />)}
        </Stack>
      )}
      <CommunityNumbers />
    </Card>
  )
}
