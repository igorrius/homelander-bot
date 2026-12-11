import { Alert, AppShell, Avatar, Box, Button, Collapse, type MantineColorScheme, useMantineColorScheme, Burger, Center, Group, Indicator, Loader, Menu, NavLink, ScrollArea, Stack, Text, Title, UnstyledButton } from '@mantine/core'
import { useDisclosure, useLocalStorage } from '@mantine/hooks'
import { IconCheck, IconChevronDown, IconDeviceDesktop, IconExternalLink, IconHome, IconLogout, IconMoon, IconSun, IconUserCircle, type Icon } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { Link, Navigate, Outlet, useLocation } from 'react-router'
import { useSummary } from '../../api/admin'
import { useAdminModules } from '../../api/modules'
import { useLogout, useMe, useSite } from '../../api/public'
import type { Me } from '../../api/types'
import { CountBadge } from '../../components/CountBadge'
import { HelpButton } from '../../components/HelpButton'
import { LanguageSwitcher } from '../../components/LanguageSwitcher'
import { SiteLogo } from '../../components/SiteLogo'
import { AdminVersion, ReportBugLink } from '../../components/VersionFooter'
import { fullName } from '../../lib/format'
import { isStaff, operatorMayOpen } from '../../lib/roles'
import { AdminSearch, SearchButton } from './AdminSearch'
import { badgeOf, isActive, systemGroups, workGroups, type AdminNavItem } from './adminNav'

function NavItemLink({ it, badge, active, onNavigate }: { it: AdminNavItem; badge: number; active: boolean; onNavigate(): void }) {
  const { t } = useTranslation()
  return it.external ? (
    <NavLink
      component="a"
      href={it.to}
      target="_blank"
      rel="noopener"
      label={t(it.label)}
      leftSection={<it.icon size={18} stroke={1.6} />}
      rightSection={<IconExternalLink size={14} stroke={1.6} />}
      onClick={onNavigate}
    />
  ) : (
    <NavLink
      component={Link}
      to={it.to}
      label={t(it.label)}
      leftSection={<it.icon size={18} stroke={1.6} />}
      active={active}
      onClick={onNavigate}
      rightSection={badge ? <CountBadge size="sm" n={badge} /> : undefined}
    />
  )
}

/** A heading that folds its group; while folded it carries the group's counters. */
function GroupHeading({ label, open, badge, onToggle }: { label: string; open: boolean; badge: number; onToggle(): void }) {
  const { t } = useTranslation()
  return (
    <UnstyledButton onClick={onToggle} px="sm" pb={4} aria-expanded={open} aria-label={t('admin.navGroupToggle', { name: label })}
      data-testid="nav-group">
      <Group justify="space-between" wrap="nowrap" gap={6}>
        <Text size="xs" fw={600} c="dimmed" tt="uppercase">
          {label}
        </Text>
        <Group gap={6} wrap="nowrap">
          {!open && badge > 0 && <CountBadge size="sm" n={badge} />}
          <IconChevronDown size={14} color="var(--mantine-color-dimmed)"
            style={{ transform: open ? undefined : 'rotate(-90deg)', transition: 'transform 150ms ease' }} />
        </Group>
      </Group>
    </UnstyledButton>
  )
}

/**
 * The side menu: the day-to-day work grouped by task, then the system's own groups (admins only),
 * folded until opened. Each group remembers whether it is open; the group of the current page is
 * always open.
 */
function Nav({ onNavigate, isAdmin }: { onNavigate(): void; isAdmin: boolean }) {
  const { t } = useTranslation()
  const { pathname } = useLocation()
  const summary = useSummary().data
  const modules = useAdminModules().data
  const moduleOn = (code: string) => modules?.find((m) => m.code === code)?.enabled === true
  const [toggled, setToggled] = useLocalStorage<Record<string, boolean>>({ key: 'admin-nav-groups', defaultValue: {} })
  // Operators see only the day-to-day sections; the system stays with admins.
  const groups = [...workGroups, ...(isAdmin ? systemGroups : [])]
    .map((g) => ({ ...g, items: g.items.filter((it) => (!it.module || moduleOn(it.module)) && (isAdmin || operatorMayOpen(it.to))) }))
    .filter((g) => g.items.length > 0)
  return (
    <Stack gap="md">
      <Box>
        <SearchButton />
        <AdminSearch isAdmin={isAdmin} moduleOn={moduleOn} />
      </Box>
      {groups.map((g, i) => {
        const here = g.items.some((it) => isActive(it, pathname))
        const open = !g.label || here || (toggled[g.label] ?? !g.folded)
        return (
          <Stack key={g.label ?? i} gap={2}>
            {g.label && (
              <GroupHeading label={t(g.label)} open={open} badge={g.items.reduce((n, it) => n + badgeOf(it, summary), 0)}
                onToggle={() => setToggled({ ...toggled, [g.label!]: !open })} />
            )}
            <Collapse expanded={open} transitionDuration={150}>
              <Stack gap={2}>
                {g.items.map((it) => (
                  <NavItemLink key={it.to} it={it} badge={badgeOf(it, summary)} active={isActive(it, pathname)} onNavigate={onNavigate} />
                ))}
              </Stack>
            </Collapse>
          </Stack>
        )
      })}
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
