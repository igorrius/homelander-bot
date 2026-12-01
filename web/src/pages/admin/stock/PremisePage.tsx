import { Alert, Anchor, Badge, Breadcrumbs, Card, Loader, SimpleGrid, Stack, Table, Text, Title } from '@mantine/core'
import { IconDoor } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useParams } from 'react-router'
import { usePremise, useStock } from '../../../api/stock'
import { PageHeader } from '../../../components/PageHeader'
import { errorText } from '../../../lib/errors'
import { fullName } from '../../../lib/format'
import { useLocalized } from '../../../lib/localized'
import { premiseLabel } from '../../../lib/premises'
import { StatusBadge } from '../StatusBadge'
import { PremiseEditor } from './PremiseEditor'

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
      <PageHeader icon={IconDoor} title={premiseLabel(t, p)} description={p.houseName || t('premise.common')} />
      <SimpleGrid cols={{ base: 1, md: 2 }}>
        <Card withBorder>
          <Stack gap="sm">
            <Title order={3} size="h4">{t('admin.premises.edit')}</Title>
            <SimpleGrid cols={{ base: 2, sm: 3 }} spacing="sm">
              <Fact label={t('admin.premises.type')}>{t(`premise.type.${p.type}`)}</Fact>
              <Fact label={t('admin.premises.floor')}>{p.floor ?? '—'}</Fact>
              <Fact label={t('admin.premises.origin')}>
                <Badge variant="light" color={p.origin === 'manual' ? 'red' : p.origin === 'rule' ? 'blue' : 'gray'}>{t(`premise.origin.${p.origin}`)}</Badge>
              </Fact>
            </SimpleGrid>
            <PremiseEditor key={p.updatedAt} premise={p} siblings={siblings.data?.premises ?? []} showCardLink={false}
              defaults={{ houseId: p.houseId, floor: p.floor, number: p.number, type: p.type }}
              onDone={() => undefined} onRemoved={() => navigate(gridLink, { replace: true })} />
            <Anchor component={Link} to={gridLink} size="sm">{t('admin.premises.grid')}</Anchor>
          </Stack>
        </Card>
        <Card withBorder>
          <Stack gap="sm">
            <Title order={3} size="h4">{t('admin.premises.residents')}</Title>
            {residents.length === 0 ? (
              <Text size="sm" c="dimmed">{t('admin.premises.noResidentsCard')}</Text>
            ) : (
              <Table.ScrollContainer minWidth={360}>
                <Table>
                  <Table.Tbody>
                    {residents.map(({ user, residency }) => (
                      <Table.Tr key={residency.id}>
                        <Table.Td>
                          <Anchor component={Link} to={`/admin/users/${user.id}`}>{fullName(user)}</Anchor>
                          <Text size="xs" c="dimmed">{user.phone}</Text>
                        </Table.Td>
                        <Table.Td>{text(residency.statusNames)}</Table.Td>
                        <Table.Td><StatusBadge status={user.status} /></Table.Td>
                      </Table.Tr>
                    ))}
                  </Table.Tbody>
                </Table>
              </Table.ScrollContainer>
            )}
          </Stack>
        </Card>
      </SimpleGrid>
    </Stack>
  )
}
