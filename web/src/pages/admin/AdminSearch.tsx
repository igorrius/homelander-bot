import { Group, Kbd, Text, UnstyledButton } from '@mantine/core'
import { Spotlight, spotlight, type SpotlightActionData } from '@mantine/spotlight'
import { IconAdjustments, IconBuildingWarehouse, IconDeviceMobile, IconFileImport, IconHome, IconPalette, IconPhoneCheck, IconSearch, IconTag } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import type { Me } from '../../api/types'
import { useTabs } from '../../lib/appHistory'
import { openWindow } from '../../lib/oneWindow'
import { canOpen } from '../../lib/permissions'
import type { MyPage } from '../../api/modulePages'
import { systemGroups, withModulePages, workGroups, type AdminNavItem } from './adminNav'

/** Places inside sections that people look for by name, though the menu does not list them. */
const deeper: { to: string; icon: AdminNavItem['icon']; label: string; parent: string }[] = [
  { to: '/admin/applications/auto-approve', icon: IconPhoneCheck, label: 'admin.residentList.title', parent: 'admin.nav.applications' },
  { to: '/admin/chats/labels', icon: IconTag, label: 'admin.labels.title', parent: 'admin.nav.chats' },
  { to: '/admin/stock/list', icon: IconBuildingWarehouse, label: 'admin.search.premisesList', parent: 'admin.nav.stock' },
  { to: '/admin/stock/import', icon: IconFileImport, label: 'admin.search.stockImport', parent: 'admin.nav.stock' },
  { to: '/admin/site?tab=settings', icon: IconAdjustments, label: 'admin.site.tabs.settings', parent: 'admin.nav.site' },
  { to: '/admin/site?tab=appearance', icon: IconPalette, label: 'admin.site.tabs.appearance', parent: 'admin.nav.site' },
  { to: '/admin/site?tab=menu', icon: IconDeviceMobile, label: 'admin.site.tabs.menu', parent: 'admin.nav.site' },
  { to: '/admin/site?tab=home', icon: IconHome, label: 'admin.site.tabs.home', parent: 'admin.nav.site' },
]

/**
 * "Find a section" (Ctrl+K / ⌘K): jumps to any page of the panel the person may open, by its name in
 * the interface's language or in English. Built from the same lists as the menu and the Settings page.
 */
export function AdminSearch({ me, moduleOn, pages }: { me: Me; moduleOn(code: string): boolean; pages?: readonly MyPage[] }) {
  const { t, i18n } = useTranslation()
  const en = i18n.getFixedT('en')
  const tabs = useTabs('/admin')
  const may = (to: string) => canOpen(me, to)
  const action = (id: string, to: string, icon: AdminNavItem['icon'], label: string, group: string, description?: string, keywords: string[] = []): SpotlightActionData => {
    const IconC = icon
    return {
      id, label, description, group, keywords,
      leftSection: <IconC size={18} stroke={1.6} />,
      onClick: () => to.startsWith('/api/') ? openWindow(to) : tabs.go(to),
    }
  }
  const actions: SpotlightActionData[] = []
  for (const g of withModulePages(workGroups, pages, i18n.language)) {
    for (const it of g.items) {
      if ((it.module && !moduleOn(it.module)) || !may(it.to)) continue
      actions.push(action(it.to, it.to, it.icon, it.text ?? t(it.label), g.label ? t(g.label) : t('admin.nav.overview'), undefined, it.text ? [] : [en(it.label)]))
    }
  }
  for (const s of systemGroups) {
    for (const it of s.items) {
      if (!may(it.to)) continue
      actions.push(action(it.to, it.to, it.icon, t(it.label), t(s.label!), it.description && t(it.description), [en(it.label)]))
    }
  }
  for (const d of deeper) {
    if (!may(d.to)) continue
    actions.push(action(d.to, d.to, d.icon, t(d.label), t(d.parent), undefined, [en(d.label), t(d.parent)]))
  }
  return (
    <Spotlight actions={actions} highlightQuery limit={12} shortcut={['mod + K', '/']}
      nothingFound={t('admin.search.nothing')}
      searchProps={{ leftSection: <IconSearch size={18} stroke={1.6} />, placeholder: t('admin.search.placeholder') }} />
  )
}

/** The menu's search field: opens the search, and shows its shortcut. */
export function SearchButton() {
  const { t } = useTranslation()
  const mac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform)
  return (
    <UnstyledButton onClick={() => spotlight.open()} data-testid="admin-search" aria-label={t('admin.search.placeholder')}
      px="sm" py={6} mb="xs" w="100%"
      style={{ border: '1px solid var(--mantine-color-default-border)', borderRadius: 'var(--mantine-radius-md)' }}>
      <Group justify="space-between" wrap="nowrap" gap="xs">
        <Group gap={8} wrap="nowrap">
          <IconSearch size={16} stroke={1.6} color="var(--mantine-color-dimmed)" />
          <Text size="sm" c="dimmed">{t('admin.search.placeholder')}</Text>
        </Group>
        <Kbd size="xs" visibleFrom="sm">{mac ? '⌘ K' : 'Ctrl K'}</Kbd>
      </Group>
    </UnstyledButton>
  )
}
