import { Tabs } from '@mantine/core'
import { IconChecklist, IconFileCertificate, IconFileZip, IconForms, IconReportAnalytics, IconUsers } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'
import { PageHeader } from '../../../components/PageHeader'
import { useMe } from '../../../api/public'
import { canOpen } from '../../../lib/permissions'

export type PropertyView = 'queue' | 'owners' | 'report' | 'fields' | 'export'

const paths: Record<PropertyView, string> = { queue: '/admin/property', owners: '/admin/property/owners', report: '/admin/property/report', fields: '/admin/property/fields', export: '/admin/property/export' }

/** The top of the property pages: title and the queue / owners switch. */
export function PropertyHeader({ view }: { view: PropertyView }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const me = useMe().data // each tab shows for whoever its page opens for
  const may = (v: PropertyView) => canOpen(me, paths[v])
  return (
    <>
      <PageHeader icon={IconFileCertificate} title={t('admin.property.title')} description={t('admin.property.description')} />
      <Tabs value={view} onChange={(v) => navigate(paths[(v as PropertyView) ?? 'queue'])}>
        <Tabs.List>
          {may('queue') && <Tabs.Tab value="queue" leftSection={<IconChecklist size={16} />}>{t('admin.property.queue')}</Tabs.Tab>}
          {may('owners') && <Tabs.Tab value="owners" leftSection={<IconUsers size={16} />}>{t('admin.property.owners')}</Tabs.Tab>}
          {may('report') && <Tabs.Tab value="report" leftSection={<IconReportAnalytics size={16} />}>{t('admin.property.report')}</Tabs.Tab>}
          {may('fields') && <Tabs.Tab value="fields" leftSection={<IconForms size={16} />}>{t('admin.fields.tab')}</Tabs.Tab>}
          {may('export') && <Tabs.Tab value="export" leftSection={<IconFileZip size={16} />}>{t('admin.property.export.tab')}</Tabs.Tab>}
        </Tabs.List>
      </Tabs>
    </>
  )
}
