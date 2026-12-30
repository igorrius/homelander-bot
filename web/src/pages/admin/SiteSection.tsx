import { Alert, Loader, Stack, Tabs } from '@mantine/core'
import { IconAdjustments, IconDeviceMobile, IconHome, IconLayout, IconPalette, IconWorld } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'
import { useAdminSite, useSummary } from '../../api/admin'
import { CountBadge } from '../../components/CountBadge'
import { PageHeader } from '../../components/PageHeader'
import { errorText } from '../../lib/errors'
import { SiteAppearanceTab } from './SiteAppearanceTab'
import { SiteHomeTab } from './SiteHomeTab'
import { SiteMenuTab } from './SiteMenuTab'
import { SitePagesTab, UploadZipButton } from './SitePagesTab'
import { SiteSettingsTab } from './SiteSettingsTab'

type Tab = 'pages' | 'settings' | 'appearance' | 'menu' | 'home'

const tabs: Tab[] = ['pages', 'settings', 'appearance', 'menu', 'home']

/** The site in one place: published pages and drafts, the site's settings and look, the residents' phone menu and the built-in home page. */
export function SiteSection() {
  const { t } = useTranslation()
  const [params, setParams] = useSearchParams()
  const p = params.get('tab')
  const tab: Tab = tabs.find((x) => x === p) ?? 'pages'
  const site = useAdminSite()
  // The same number as in the menu: drafts an agent left for an admin to decide on, not the admins' own.
  const drafts = useSummary().data?.agentSiteDrafts ?? 0
  return (
    <Stack>
      <PageHeader icon={IconWorld} title={t('admin.site.title')} description={t('admin.site.description')}
        actions={tab === 'pages' && <UploadZipButton />} />
      <Tabs value={tab} onChange={(v) => setParams({ tab: v ?? 'pages' }, { replace: true })} keepMounted={false}>
        <Tabs.List mb="lg">
          <Tabs.Tab value="pages" leftSection={<IconLayout size={16} />}
            rightSection={drafts > 0 && <CountBadge size="sm" n={drafts} data-testid="site-drafts-count" />}>{t('admin.site.tabs.pages')}</Tabs.Tab>
          <Tabs.Tab value="settings" leftSection={<IconAdjustments size={16} />}>{t('admin.site.tabs.settings')}</Tabs.Tab>
          <Tabs.Tab value="appearance" leftSection={<IconPalette size={16} />}>{t('admin.site.tabs.appearance')}</Tabs.Tab>
          <Tabs.Tab value="menu" leftSection={<IconDeviceMobile size={16} />}>{t('admin.site.tabs.menu')}</Tabs.Tab>
          <Tabs.Tab value="home" leftSection={<IconHome size={16} />}>{t('admin.site.tabs.home')}</Tabs.Tab>
        </Tabs.List>
        <Tabs.Panel value="pages">
          <SitePagesTab />
        </Tabs.Panel>
        <Tabs.Panel value="settings">
          <SiteSettingsTab />
        </Tabs.Panel>
        <Tabs.Panel value="appearance">
          {site.isPending ? <Loader /> : site.isError ? <Alert color="red">{errorText(t, site.error)}</Alert> : <SiteAppearanceTab site={site.data} />}
        </Tabs.Panel>
        <Tabs.Panel value="menu">
          {site.isPending ? <Loader /> : site.isError ? <Alert color="red">{errorText(t, site.error)}</Alert> : <SiteMenuTab site={site.data} />}
        </Tabs.Panel>
        <Tabs.Panel value="home">
          {site.isPending ? <Loader /> : site.isError ? <Alert color="red">{errorText(t, site.error)}</Alert> : <SiteHomeTab site={site.data} />}
        </Tabs.Panel>
      </Tabs>
    </Stack>
  )
}
