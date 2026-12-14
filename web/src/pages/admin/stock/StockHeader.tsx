import { Tabs } from '@mantine/core'
import { IconBuildingWarehouse, IconFileImport, IconLayoutGrid, IconList, IconReportAnalytics, IconRuler2 } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'
import { PageHeader } from '../../../components/PageHeader'
import { useMe } from '../../../api/public'
import { canOpen } from '../../../lib/permissions'

export type StockView = 'grid' | 'list' | 'areas' | 'reports' | 'import'

const paths: Record<StockView, string> = { grid: '/admin/stock', list: '/admin/stock/list', areas: '/admin/stock/areas', reports: '/admin/stock/reports', import: '/admin/stock/import' }

/** The top of the housing stock pages: title and the floor grid / list / areas / reports / import switch. */
export function StockHeader({ view }: { view: StockView }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const me = useMe().data // each tab shows for whoever its page opens for
  const may = (v: StockView) => canOpen(me, paths[v])
  return (
    <>
      <PageHeader icon={IconBuildingWarehouse} title={t('admin.stock.title')} description={t('admin.stock.description')} />
      <Tabs value={view} onChange={(v) => navigate(paths[(v as StockView) ?? 'grid'])}>
        <Tabs.List>
          <Tabs.Tab value="grid" leftSection={<IconLayoutGrid size={16} />}>{t('admin.stock.grid')}</Tabs.Tab>
          <Tabs.Tab value="list" leftSection={<IconList size={16} />}>{t('admin.stock.list')}</Tabs.Tab>
          <Tabs.Tab value="areas" leftSection={<IconRuler2 size={16} />}>{t('admin.stock.areas')}</Tabs.Tab>
          {may('reports') && <Tabs.Tab value="reports" leftSection={<IconReportAnalytics size={16} />}>{t('admin.stock.reports')}</Tabs.Tab>}
          {may('import') && <Tabs.Tab value="import" leftSection={<IconFileImport size={16} />}>{t('admin.stock.import')}</Tabs.Tab>}
        </Tabs.List>
      </Tabs>
    </>
  )
}
