import { Alert, Anchor, Chip, Group, Loader, Stack, Text } from '@mantine/core'
import { useTranslation } from 'react-i18next'
import { Link, Navigate, useNavigate, useParams } from 'react-router'
import { useHouses } from '../../../api/admin'
import { useStock, type HouseKey } from '../../../api/stock'
import { errorText } from '../../../lib/errors'
import { orderedHouses } from '../../../lib/premises'
import { FloorGrid } from './FloorGrid'
import { RulesPanel } from './RulesPanel'
import { StockHeader } from './StockHeader'
import { useCan } from '../../../lib/permissions'

/** The floor grid of one house (or of the community premises), picked by the chips at the top. */
export function StockPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const param = useParams().house
  const houses = useHouses(false)
  const key: HouseKey | null = param === 'common' ? 'common' : param && Number(param) > 0 ? Number(param) : null
  const stock = useStock(key)
  const mayRules = useCan('stock.manage') // the floor rules make premises
  if (houses.isPending) return <Loader />
  if (houses.isError) return <Alert color="red">{errorText(t, houses.error)}</Alert>
  const list = orderedHouses(houses.data)
  if (key === null) return <Navigate to={`/admin/stock/${list[0]?.id ?? 'common'}`} replace />
  return (
    <Stack>
      <StockHeader view="grid" />
      <Chip.Group multiple={false} value={String(key)} onChange={(v) => navigate(`/admin/stock/${v}`)}>
        <Group gap="xs" aria-label={t('admin.stock.houses')}>
          {list.map((h) => (
            <Chip key={h.id} value={String(h.id)} size="sm">{h.name}</Chip>
          ))}
          <Chip value="common" size="sm">{t('premise.common')}</Chip>
        </Group>
      </Chip.Group>
      {stock.isPending ? (
        <Loader />
      ) : stock.isError ? (
        <Alert color="red">{errorText(t, stock.error)}</Alert>
      ) : (
        <>
          {stock.data.house && (
            <>
              <Text size="sm">
                <Anchor component={Link} to={`/admin/houses/${stock.data.house.id}`}>{stock.data.house.name}</Anchor>
                {stock.data.house.address && <Text span c="dimmed">{` · ${stock.data.house.address}`}</Text>}
              </Text>
              {mayRules && (
                <RulesPanel key={`${stock.data.house.id}:${JSON.stringify(stock.data.rules)}`} house={stock.data.house} rules={stock.data.rules}
                  entrances={stock.data.entrances} />
              )}
            </>
          )}
          <FloorGrid house={stock.data.house} premises={stock.data.premises} entrances={stock.data.entrances}
            hasRules={stock.data.rules.length > 0} />
        </>
      )}
    </Stack>
  )
}
