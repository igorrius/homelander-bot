import { Alert, Button, Card, Loader, Stack, Table, Text } from '@mantine/core'
import { IconFileImport, IconRuler2 } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useAreas, type AreaStats } from '../../../api/stock'
import { EmptyState } from '../../../components/EmptyState'
import { formatArea } from '../../../lib/area'
import { errorText } from '../../../lib/errors'
import { StockHeader } from './StockHeader'
import { useCan } from '../../../lib/permissions'

/** Total and living area per house and in total, with the average apartment. */
export function AreasPage() {
  const { t, i18n } = useTranslation()
  const areas = useAreas()
  const mayImport = useCan('stock.manage')
  const area = (v: number, known: number) => (known > 0 ? formatArea(v, i18n.language) : '—')
  const cells = (a: AreaStats) => (
    <>
      <Table.Td ta="right">{a.premises}</Table.Td>
      <Table.Td ta="right">{a.withArea}</Table.Td>
      <Table.Td ta="right" style={{ whiteSpace: 'nowrap' }}>{area(a.areaTotal, a.withArea)}</Table.Td>
      <Table.Td ta="right" style={{ whiteSpace: 'nowrap' }}>{area(a.areaLiving, a.areaLiving)}</Table.Td>
      <Table.Td ta="right" style={{ whiteSpace: 'nowrap' }}>{area(a.apartmentAverage, a.apartmentsWithArea)}</Table.Td>
    </>
  )
  return (
    <Stack>
      <StockHeader view="areas" />
      {areas.isPending ? (
        <Loader />
      ) : areas.isError ? (
        <Alert color="red">{errorText(t, areas.error)}</Alert>
      ) : areas.data.total.premises === 0 ? (
        <Card>
          <EmptyState icon={IconRuler2} title={t('admin.areas.empty')} />
        </Card>
      ) : (
        <>
          <Card p={0}>
            <Table.ScrollContainer minWidth={640}>
              <Table striped data-testid="areas-table">
                <Table.Thead>
                  <Table.Tr>
                    <Table.Th>{t('admin.areas.house')}</Table.Th>
                    <Table.Th ta="right">{t('admin.areas.premises')}</Table.Th>
                    <Table.Th ta="right">{t('admin.areas.withArea')}</Table.Th>
                    <Table.Th ta="right">{t('admin.areas.total')}</Table.Th>
                    <Table.Th ta="right">{t('admin.areas.living')}</Table.Th>
                    <Table.Th ta="right">{t('admin.areas.average')}</Table.Th>
                  </Table.Tr>
                </Table.Thead>
                <Table.Tbody>
                  {areas.data.houses.map((h) => (
                    <Table.Tr key={h.houseId ?? 'common'}>
                      <Table.Td>{h.houseName || t('premise.common')}</Table.Td>
                      {cells(h)}
                    </Table.Tr>
                  ))}
                </Table.Tbody>
                <Table.Tfoot>
                  <Table.Tr fw={700} data-testid="areas-total">
                    <Table.Td>{t('admin.areas.sum')}</Table.Td>
                    {cells(areas.data.total)}
                  </Table.Tr>
                </Table.Tfoot>
              </Table>
            </Table.ScrollContainer>
          </Card>
          <Text size="sm" c="dimmed">{t('admin.areas.hint')}</Text>
          {mayImport && (
            <div>
              <Button component={Link} to="/admin/stock/import" variant="light" leftSection={<IconFileImport size={16} />}>
                {t('admin.areas.fill')}
              </Button>
            </div>
          )}
        </>
      )}
    </Stack>
  )
}
