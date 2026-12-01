import { Tabs } from '@mantine/core'
import { IconBuildingWarehouse, IconLayoutGrid, IconList } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'
import { PageHeader } from '../../../components/PageHeader'

/** The top of the housing stock pages: title and the floor grid / list switch. */
export function StockHeader({ view }: { view: 'grid' | 'list' }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  return (
    <>
      <PageHeader icon={IconBuildingWarehouse} title={t('admin.stock.title')} description={t('admin.stock.description')} />
      <Tabs value={view} onChange={(v) => navigate(v === 'list' ? '/admin/stock/list' : '/admin/stock')}>
        <Tabs.List>
          <Tabs.Tab value="grid" leftSection={<IconLayoutGrid size={16} />}>{t('admin.stock.grid')}</Tabs.Tab>
          <Tabs.Tab value="list" leftSection={<IconList size={16} />}>{t('admin.stock.list')}</Tabs.Tab>
        </Tabs.List>
      </Tabs>
    </>
  )
}
