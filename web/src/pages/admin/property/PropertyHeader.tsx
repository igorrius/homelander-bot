import { Tabs } from '@mantine/core'
import { IconChecklist, IconFileCertificate, IconFileZip, IconReportAnalytics, IconUsers } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'
import { PageHeader } from '../../../components/PageHeader'

export type PropertyView = 'queue' | 'owners' | 'report' | 'export'

const paths: Record<PropertyView, string> = { queue: '/admin/property', owners: '/admin/property/owners', report: '/admin/property/report', export: '/admin/property/export' }

/** The top of the property pages: title and the queue / owners switch. */
export function PropertyHeader({ view }: { view: PropertyView }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  return (
    <>
      <PageHeader icon={IconFileCertificate} title={t('admin.property.title')} description={t('admin.property.description')} />
      <Tabs value={view} onChange={(v) => navigate(paths[(v as PropertyView) ?? 'queue'])}>
        <Tabs.List>
          <Tabs.Tab value="queue" leftSection={<IconChecklist size={16} />}>{t('admin.property.queue')}</Tabs.Tab>
          <Tabs.Tab value="owners" leftSection={<IconUsers size={16} />}>{t('admin.property.owners')}</Tabs.Tab>
          <Tabs.Tab value="report" leftSection={<IconReportAnalytics size={16} />}>{t('admin.property.report')}</Tabs.Tab>
          <Tabs.Tab value="export" leftSection={<IconFileZip size={16} />}>{t('admin.property.export.tab')}</Tabs.Tab>
        </Tabs.List>
      </Tabs>
    </>
  )
}
