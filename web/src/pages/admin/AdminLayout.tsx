import { Alert, AppShell, Avatar, Box, Button, type MantineColorScheme, useMantineColorScheme, Burger, Center, Group, Indicator, Loader, Menu, NavLink, ScrollArea, Stack, Text, Title, UnstyledButton } from '@mantine/core'
import { useDisclosure } from '@mantine/hooks'
import { IconAddressBook, IconBell, IconBuildingCommunity, IconBuildingWarehouse, IconCar, IconChartBar, IconChartLine, IconCheck, IconChevronDown, IconClipboardList, IconDatabase, IconDatabaseExport, IconDeviceDesktop, IconExternalLink, IconFileCertificate, IconFileText, IconGavel, IconHammer, IconHistory, IconHome, IconInbox, IconKey, IconLanguage, IconLayoutDashboard, IconLogout, IconMessages, IconMoon, IconNews, IconPuzzle, IconRobot, IconShieldLock, IconSun, IconTags, IconUserCircle, IconUsers, IconWorld, type Icon } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { Link, Navigate, Outlet, useLocation } from 'react-router'
import { useSummary } from '../../api/admin'
import { useModuleEnabled } from '../../api/modules'
import { useLogout, useMe, useSite } from '../../api/public'
import type { Me } from '../../api/types'
import { CountBadge } from '../../components/CountBadge'
import { HelpButton } from '../../components/HelpButton'
import { LanguageSwitcher } from '../../components/LanguageSwitcher'
import { SiteLogo } from '../../components/SiteLogo'
import { AdminVersion, ReportBugLink } from '../../components/VersionFooter'
import { fullName } from '../../lib/format'
import { isStaff, operatorMayOpen } from '../../lib/roles'

interface NavItem {
  to: string
  icon: Icon
  label: string
  badge?: number
  /** Active only on this exact path, not on the paths below it. */
  exact?: boolean
  /** Another path prefix that belongs to this item (a version preview belongs to Site). */
  also?: string
  /** A page outside the app (the metrics dashboard), opened in a new tab. */
  external?: boolean
}

interface NavGroup {
  label?: string
  items: NavItem[]
}

function Nav({ onNavigate, isAdmin }: { onNavigate(): void; isAdmin: boolean }) {
  const { t } = useTranslation()
  const { pathname } = useLocation()
  const summary = useSummary()
  const pending = summary.data?.pendingApplications ?? 0
  const newChats = summary.data?.newChats ?? 0
  const feedOn = useModuleEnabled('feed') === true
  const penaltiesOn = useModuleEnabled('penalties') === true
  const pagesOn = useModuleEnabled('pages') === true
  const pollsOn = useModuleEnabled('polls') === true
  const questionnairesOn = useModuleEnabled('questionnaires') === true
  const projectsOn = useModuleEnabled('projects') === true
  const propertyOn = useModuleEnabled('property') === true
  const vehiclesOn = useModuleEnabled('vehicles') === true
  const pendingProperty = summary.data?.pendingProperty ?? 0
  const pendingProposals = summary.data?.pendingProposals ?? 0
  const openAppeals = summary.data?.openAppeals ?? 0
  const pendingContributions = summary.data?.pendingContributions ?? 0
  const pausedModules = summary.data?.pausedModules ?? 0
  const all: NavGroup[] = [
    { items: [{ to: '/admin', icon: IconLayoutDashboard, label: t('admin.nav.overview'), exact: true }] },
    {
      label: t('admin.navGroup.people'),
      items: [
        { to: '/admin/applications', icon: IconInbox, label: t('admin.nav.applications'), badge: pending },
        { to: '/admin/users', icon: IconUsers, label: t('admin.nav.users') },
        { to: '/admin/resident-list', icon: IconAddressBook, label: t('admin.nav.residentList') },
        { to: '/admin/service-accounts', icon: IconKey, label: t('admin.nav.serviceAccounts') },
      ],
    },
    {
      label: t('admin.navGroup.community'),
      items: [
        { to: '/admin/houses', icon: IconBuildingCommunity, label: t('admin.nav.houses') },
        { to: '/admin/stock', icon: IconBuildingWarehouse, label: t('admin.nav.stock'), also: '/admin/premises' },
        ...(propertyOn ? [{ to: '/admin/property', icon: IconFileCertificate, label: t('admin.nav.property'), badge: pendingProperty }] : []),
        { to: '/admin/chats', icon: IconMessages, label: t('admin.nav.chats'), badge: newChats },
        ...(feedOn ? [{ to: '/admin/modules/feed', icon: IconNews, label: t('admin.nav.feed') }] : []),
        ...(pollsOn ? [{ to: '/admin/modules/polls', icon: IconChartBar, label: t('admin.nav.polls') }] : []),
        ...(questionnairesOn ? [{ to: '/admin/modules/questionnaires', icon: IconClipboardList, label: t('admin.nav.questionnaires') }] : []),
        ...(projectsOn ? [{ to: '/admin/modules/projects', icon: IconHammer, label: t('admin.nav.projects'), badge: pendingContributions }] : []),
        ...(vehiclesOn ? [{ to: '/admin/modules/vehicles', icon: IconCar, label: t('admin.nav.vehicles') }] : []),
        ...(penaltiesOn ? [{ to: '/admin/modules/penalties', icon: IconGavel, label: t('admin.nav.penalties'), badge: openAppeals }] : []),
        ...(pagesOn ? [{ to: '/admin/modules/pages', icon: IconFileText, label: t('admin.nav.simplePages') }] : []),
      ],
    },
    {
      label: t('admin.navGroup.settings'),
      items: [
        { to: '/admin/site', icon: IconWorld, label: t('admin.nav.site'), also: '/admin/pages' },
        { to: '/admin/languages', icon: IconLanguage, label: t('admin.nav.languages') },
        { to: '/admin/data', icon: IconDatabase, label: t('admin.nav.data') },
        { to: '/admin/proposals', icon: IconRobot, label: t('admin.nav.proposals'), badge: pendingProposals },
        { to: '/admin/modules', icon: IconPuzzle, label: t('admin.nav.modules'), exact: true, badge: pausedModules },
        { to: '/admin/notifications', icon: IconBell, label: t('admin.nav.notifications') },
        { to: '/admin/privacy', icon: IconShieldLock, label: t('admin.nav.privacy') },
        { to: '/admin/backups', icon: IconDatabaseExport, label: t('admin.nav.backups') },
        { to: '/admin/statuses', icon: IconTags, label: t('admin.nav.statuses') },
        { to: '/admin/audit', icon: IconHistory, label: t('admin.nav.audit') },
        { to: '/api/v1/admin/metrics/', icon: IconChartLine, label: t('admin.nav.metrics'), external: true },
      ],
    },
  ]
  // Operators see only the day-to-day sections; the system stays with admins.
  const groups = isAdmin ? all : all
    .map((g) => ({ ...g, items: g.items.filter((it) => !it.external && operatorMayOpen(it.to)) }))
    .filter((g) => g.items.length > 0)
  return (
    <Stack gap="lg">
      {groups.map((g, i) => (
        <Stack key={g.label ?? i} gap={2}>
          {g.label && (
            <Text size="xs" fw={600} c="dimmed" tt="uppercase" px="sm" pb={4}>
              {g.label}
            </Text>
          )}
          {g.items.map((it) => it.external ? (
            <NavLink
              key={it.to}
              component="a"
              href={it.to}
              target="_blank"
              rel="noopener"
              label={it.label}
              leftSection={<it.icon size={18} stroke={1.6} />}
              rightSection={<IconExternalLink size={14} stroke={1.6} />}
              onClick={onNavigate}
            />
          ) : (
            <NavLink
              key={it.to}
              component={Link}
              to={it.to}
              label={it.label}
              leftSection={<it.icon size={18} stroke={1.6} />}
              active={it.exact ? pathname === it.to : pathname.startsWith(it.to) || (!!it.also && pathname.startsWith(it.also))}
              onClick={onNavigate}
              rightSection={it.badge ? <CountBadge size="sm" n={it.badge} /> : undefined}
            />
          ))}
        </Stack>
      ))}
    </Stack>
  )
}

/** Whether anything in the menu waits for an admin (its badges), for the folded menu's button on phones. */
function useWaiting(): boolean {
  const d = useSummary().data
  return !!d && [d.pendingApplications, d.newChats, d.pendingProperty, d.pendingProposals, d.openAppeals, d.pendingContributions, d.pausedModules]
    .some((n) => (n ?? 0) > 0)
}

/** The phone menu's button. The menu is folded away there, so a dot on it says something inside waits. */
function MenuButton({ opened, onClick }: { opened: boolean; onClick(): void }) {
  const { t } = useTranslation()
  const waiting = useWaiting()
  return (
    <Indicator disabled={opened || !waiting} size={9} offset={2} color="red" hiddenFrom="sm" data-testid="menu-waiting" data-waiting={waiting}>
      <Burger opened={opened} onClick={onClick} hiddenFrom="sm" size="sm" aria-label={t('admin.menu')} />
    </Indicator>
  )
}

function initials(me: Me): string {
  const s = `${me.firstName.charAt(0)}${me.lastName.charAt(0)}`.trim()
  return s || '·'
}

const themes: { value: MantineColorScheme; icon: Icon }[] = [
  { value: 'light', icon: IconSun },
  { value: 'dark', icon: IconMoon },
  { value: 'auto', icon: IconDeviceDesktop },
]

function UserMenu({ me }: { me: Me }) {
  const { t } = useTranslation()
  const logout = useLogout()
  const { colorScheme, setColorScheme } = useMantineColorScheme()
  const repoUrl = useSite().data?.build?.repoUrl
  return (
    <Menu position="bottom-end" width={220}>
      <Menu.Target>
        <UnstyledButton aria-label={fullName(me)}>
          <Group gap={6} wrap="nowrap">
            <Avatar size={30} radius="xl" color="teal">
              {initials(me)}
            </Avatar>
            <Text size="sm" fw={500} visibleFrom="sm">
              {fullName(me)}
            </Text>
            <Box visibleFrom="sm" lh={0}>
              <IconChevronDown size={14} />
            </Box>
          </Group>
        </UnstyledButton>
      </Menu.Target>
      <Menu.Dropdown>
        <Menu.Item component={Link} to="/" leftSection={<IconHome size={16} />}>
          {t('admin.residentPage')}
        </Menu.Item>
        <Menu.Item component={Link} to="/my" leftSection={<IconUserCircle size={16} />}>
          {t('admin.residentCabinet')}
        </Menu.Item>
        <Menu.Divider />
        <Menu.Label>{t('admin.theme.title')}</Menu.Label>
        {themes.map(({ value, icon: IconC }) => (
          <Menu.Item key={value} leftSection={<IconC size={16} />} rightSection={colorScheme === value ? <IconCheck size={14} /> : undefined}
            onClick={() => setColorScheme(value)}>
            {t(`admin.theme.${value}`)}
          </Menu.Item>
        ))}
        <Menu.Divider />
        <Menu.Item color="red" leftSection={<IconLogout size={16} />} disabled={logout.isPending} onClick={() => logout.mutate()}>
          {t('home.logout')}
        </Menu.Item>
        {/* The credit (NOTICE, ADR-0002): quiet, at the very end, out of the sidebar's way. */}
        {repoUrl && (
          <>
            <Menu.Divider />
            <Menu.Item component="a" href={repoUrl} target="_blank" rel="noopener" c="dimmed" fz="xs" py={6}
              rightSection={<IconExternalLink size={12} />} data-testid="powered-by">
              {t('app.poweredBy')} {t('app.name')}
            </Menu.Item>
          </>
        )}
      </Menu.Dropdown>
    </Menu>
  )
}

/** Admin area frame: header, grouped menu with the applications counter, and the access guard. */
export function AdminLayout() {
  const { t } = useTranslation()
  const me = useMe()
  const { pathname } = useLocation()
  const [opened, { toggle, close }] = useDisclosure(false)
  if (me.isPending) {
    return (
      <Center h="100vh">
        <Loader />
      </Center>
    )
  }
  if (!me.data) return <Navigate to="/login" replace />
  if (!isStaff(me.data)) return <Navigate to="/" replace />
  const isAdmin = me.data.isAdmin
  return (
    <AppShell header={{ height: 60 }} navbar={{ width: 250, breakpoint: 'sm', collapsed: { mobile: !opened } }} padding="lg">
      <AppShell.Header>
        <Group h="100%" px="md" justify="space-between" wrap="nowrap">
          <Group gap="sm" wrap="nowrap">
            <MenuButton opened={opened} onClick={toggle} />
            <SiteLogo />
            <Stack gap={0} visibleFrom="xs">
              <Title order={1} size="h4" lh={1.2}>
                {t('admin.title')}
              </Title>
              <AdminVersion />
            </Stack>
          </Group>
          <Group gap="sm" wrap="nowrap">
            <Button component="a" href="/" target="_blank" rel="noopener" variant="default" size="xs"
              aria-label={t('admin.openSite')} title={t('admin.openSite')} leftSection={<IconExternalLink size={16} />}>
              <Box component="span" visibleFrom="sm">{t('admin.openSite')}</Box>
            </Button>
            <HelpButton />
            <LanguageSwitcher />
            <UserMenu me={me.data} />
          </Group>
        </Group>
      </AppShell.Header>
      <AppShell.Navbar p="sm">
        <AppShell.Section grow component={ScrollArea}>
          <Nav onNavigate={close} isAdmin={isAdmin} />
        </AppShell.Section>
        <AppShell.Section pt="sm" px="sm" style={{ borderTop: '1px solid var(--app-shell-border-color)' }}>
          {/* On phones the header has no room for the title, so the version is here. */}
          <Box hiddenFrom="xs" mb={4}>
            <AdminVersion />
          </Box>
          <ReportBugLink />
        </AppShell.Section>
      </AppShell.Navbar>
      <AppShell.Main bg="light-dark(var(--mantine-color-gray-0), var(--mantine-color-dark-8))">
        {isAdmin || operatorMayOpen(pathname) ? <Outlet /> : (
          <Alert color="gray" title={t('admin.roles.adminOnly.title')} data-testid="admin-only">
            {t('admin.roles.adminOnly.text')}
          </Alert>
        )}
      </AppShell.Main>
    </AppShell>
  )
}
