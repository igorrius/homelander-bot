import { Button, Tabs } from '@mantine/core'
import { IconChecklist, IconFileCertificate, IconFileZip, IconReportAnalytics, IconSettings, IconUsers } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate } from 'react-router'
import { PageHeader } from '../../../components/PageHeader'
import { useMe } from '../../../api/public'
import { canOpen } from '../../../lib/permissions'

export type PropertyView = 'queue' | 'owners' | 'report' | 'export'

const paths: Record<PropertyView, string> = { queue: '/admin/property', owners: '/admin/property/owners', report: '/admin/property/report', export: '/admin/property/export' }

/** Where the module's settings (its additional fields) are. */
export const settingsPath = '/admin/modules/property/settings'

/** The top of the property pages: title and the queue / owners switch. */
export function PropertyHeader({ view }: { view: PropertyView }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const me = useMe().data // each tab shows for whoever its page opens for
  const may = (v: PropertyView) => canOpen(me, paths[v])
  return (
    <>
      <PageHeader icon={IconFileCertificate} title={t('admin.property.title')} description={t('admin.property.description')}
        actions={canOpen(me, settingsPath) && (
          <Button variant="default" component={Link} to={settingsPath} leftSection={<IconSettings size={16} />} data-testid="property-settings">
            {t('admin.property.settings')}
          </Button>
        )} />
      <Tabs value={view} onChange={(v) => navigate(paths[(v as PropertyView) ?? 'queue'])}>
        <Tabs.List>
          {may('queue') && <Tabs.Tab value="queue" leftSection={<IconChecklist size={16} />}>{t('admin.property.queue')}</Tabs.Tab>}
          {may('owners') && <Tabs.Tab value="owners" leftSection={<IconUsers size={16} />}>{t('admin.property.owners')}</Tabs.Tab>}
          {may('report') && <Tabs.Tab value="report" leftSection={<IconReportAnalytics size={16} />}>{t('admin.property.report')}</Tabs.Tab>}
          {may('export') && <Tabs.Tab value="export" leftSection={<IconFileZip size={16} />}>{t('admin.property.export.tab')}</Tabs.Tab>}
        </Tabs.List>
      </Tabs>
    </>
  )
}
