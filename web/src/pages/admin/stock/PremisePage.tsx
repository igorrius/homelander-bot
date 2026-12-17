import { Alert, Anchor, Badge, Breadcrumbs, Card, Group, Loader, SimpleGrid, Stack, Text, Title } from '@mantine/core'
import { IconDoor } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useParams } from 'react-router'
import { usePremise, useStock } from '../../../api/stock'
import { PageHeader } from '../../../components/PageHeader'
import { errorText } from '../../../lib/errors'
import { fullName } from '../../../lib/format'
import { useLocalized } from '../../../lib/localized'
import { premiseEntrance, premiseLabel } from '../../../lib/premises'
import { StatusBadge } from '../StatusBadge'
import { PremiseProperty } from '../property/PremiseProperty'
import { PremiseEditor } from './PremiseEditor'
import { useCan } from '../../../lib/permissions'
import { RecordSections } from '../../../components/modulePage/RecordSections'

function Fact({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div>
      <Text size="xs" c="dimmed">{label}</Text>
      <Text size="sm">{children}</Text>
    </div>
  )
}

/** One premise: its fields, who is registered in it, and the editor. */
export function PremisePage() {
  const { t } = useTranslation()
  const text = useLocalized()
  const navigate = useNavigate()
  const id = Number(useParams().id)
  const card = usePremise(id)
  const houseKey = card.data ? (card.data.premise.houseId ?? 'common') : null
  const siblings = useStock(houseKey)
  // Without people.view the server sends no residents: the block is left out, not shown empty.
  const mayPeople = useCan('people.view')
  const mayProperty = useCan('property.manage')
  if (card.isPending) return <Loader />
  if (card.isError) return <Alert color="red">{errorText(t, card.error)}</Alert>
  const { premise: p, residents } = card.data
  const gridLink = `/admin/stock/${p.houseId ?? 'common'}`
  return (
    <Stack>
      <Breadcrumbs>
        <Anchor component={Link} to="/admin/stock/list" size="sm">{t('admin.stock.title')}</Anchor>
        <Anchor component={Link} to={gridLink} size="sm">{p.houseName || t('premise.common')}</Anchor>
        <Text size="sm" c="dimmed">{p.number}</Text>
      </Breadcrumbs>
      <PageHeader icon={IconDoor} title={premiseLabel(t, p)}
        description={[p.houseName || t('premise.common'), premiseEntrance(t, p)].filter(Boolean).join(' · ')} />
      <SimpleGrid cols={{ base: 1, md: 2 }}>
        <Card withBorder>
          <Stack gap="sm">
            <Title order={3} size="h4">{t('admin.premises.edit')}</Title>
            <Fact label={t('admin.premises.origin')}>
              <Badge variant="light" color={p.origin === 'manual' ? 'red' : p.origin === 'rule' ? 'blue' : 'gray'}>{t(`premise.origin.${p.origin}`)}</Badge>
            </Fact>
            <PremiseEditor key={p.updatedAt} premise={p} siblings={siblings.data?.premises ?? []} showCardLink={false} variant="card"
              defaults={{ houseId: p.houseId, floor: p.floor, number: p.number, type: p.type, entranceId: p.entranceId }}
              entrances={siblings.data?.entrances ?? []}
              onDone={() => undefined} onRemoved={() => navigate(gridLink, { replace: true })} />
            <Anchor component={Link} to={gridLink} size="sm">{t('admin.premises.grid')}</Anchor>
          </Stack>
        </Card>
        {mayPeople && <Card withBorder>
          <Stack gap="sm">
            <Title order={3} size="h4">{t('admin.premises.residents')}</Title>
            {residents.length === 0 ? (
              <Text size="sm" c="dimmed">{t('admin.premises.noResidentsCard')}</Text>
            ) : (
              <Stack gap="sm">
                {residents.map(({ user, residency }) => (
                  <Group key={residency.id} justify="space-between" gap="xs" wrap="wrap">
                    <div>
                      <Anchor component={Link} to={`/admin/users/${user.id}`}>{fullName(user)}</Anchor>
                      <Text size="xs" c="dimmed">{user.phone}</Text>
                    </div>
                    <Group gap="xs">
                      <Text size="sm">{text(residency.statusNames)}</Text>
                      <StatusBadge status={user.status} />
                    </Group>
                  </Group>
                ))}
              </Stack>
            )}
          </Stack>
        </Card>}
      </SimpleGrid>
      {mayProperty && <PremiseProperty premiseId={p.id} />}
      <RecordSections surface="premise" record={p.id} />
    </Stack>
  )
}
