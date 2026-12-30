import { ActionIcon, Alert, AppShell, Avatar, Box, Button, Collapse, type MantineColorScheme, useMantineColorScheme, Burger, Center, Group, Indicator, Loader, Menu, NavLink, ScrollArea, Stack, Text, Title, Tooltip, UnstyledButton } from '@mantine/core'
import { useDisclosure, useLocalStorage } from '@mantine/hooks'
import { IconCheck, IconChevronDown, IconDeviceDesktop, IconExternalLink, IconHome, IconLogout, IconMoon, IconPuzzle, IconSun, IconUserCircle, type Icon } from '@tabler/icons-react'
import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef, type MouseEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, Navigate, Outlet, useLocation } from 'react-router'
import { qka, useSummary } from '../../api/admin'
import { useAdminModules } from '../../api/modules'
import { useLogout, useMe, useSite } from '../../api/public'
import type { Me } from '../../api/types'
import { CountBadge } from '../../components/CountBadge'
import { HelpButton } from '../../components/HelpButton'
import { LanguageSwitcher } from '../../components/LanguageSwitcher'
import { SiteLogo } from '../../components/SiteLogo'
import { AdminVersion, ReportBugLink } from '../../components/VersionFooter'
import { CABINET, useStartPath } from '../../cabinet/startPage'
import { useTabs } from '../../lib/appHistory'
import { useCloseOnBack } from '../../lib/closeOnBack'
import { fullName } from '../../lib/format'
import { can, canOpen } from '../../lib/permissions'
import { AdminSearch, SearchButton } from './AdminSearch'
import { useMyPages } from '../../api/modulePages'
import { badgeOf, isActive, systemGroups, withModulePages, workGroups, type AdminNavItem } from './adminNav'

function NavItemLink({ it, badge, active, onNavigate }: { it: AdminNavItem; badge: number; active: boolean; onNavigate(): void }) {
  const { t } = useTranslation()
  const { link } = useTabs('/admin')
  const tab = link(it.to)
  return it.external ? (
    <NavLink
      component="a"
      href={it.to}
      target="_blank"
      rel="noopener"
      label={it.text ?? t(it.label)}
      leftSection={<it.icon size={18} stroke={1.6} />}
      rightSection={<IconExternalLink size={14} stroke={1.6} />}
      onClick={onNavigate}
    />
  ) : (
    <NavLink
      component={Link}
      {...tab}
      label={it.text ?? t(it.label)}
      leftSection={<it.icon size={18} stroke={1.6} />}
      active={active}
      onClick={(e: MouseEvent) => {
        tab.onClick(e)
        onNavigate()
      }}
      rightSection={
        it.fromModule ? (
          <Group gap={6} wrap="nowrap">
            <ModuleMark {...it.fromModule} onNavigate={onNavigate} />
            {badge ? <CountBadge size="sm" n={badge} /> : null}
          </Group>
        ) : badge ? (
          <CountBadge size="sm" n={badge} />
        ) : undefined
      }
    />
  )
}

/**
 * The quiet mark on a module page's item: which module (and version) the item comes from, on hover; a click opens the
 * module's card when the person may manage modules. Staff only see module pages in the panel.
 */
function ModuleMark({ code, name, version, onNavigate }: { code: string; name: string; version?: string; onNavigate(): void }) {
  const { t } = useTranslation()
  const me = useMe().data
  const tabs = useTabs('/admin')
  const card = `/admin/modules/installed/${encodeURIComponent(code)}`
  const open = canOpen(me, card)
  const label = (
    <>
      <Text size="sm" fw={600}>{t('admin.moduleMark.module', { name })}</Text>
      {version && <Text size="xs" opacity={0.8}>{t('admin.moduleMark.version', { version })}</Text>}
      {open && <Text size="xs" opacity={0.8}>{t('admin.moduleMark.openCard')}</Text>}
    </>
  )
  return (
    <Tooltip label={label} position="right" withArrow multiline maw={260}>
      <ActionIcon
        component="span"
        variant="subtle"
        color="gray"
        size="sm"
        // Inside the item's own link: hidden from screen readers, which hear the module on the page itself.
        aria-hidden
        data-testid={`module-mark-${code}`}
        onClick={(e) => {
          if (!open) return
          e.preventDefault()
          e.stopPropagation()
          onNavigate()
          tabs.go(card)
        }}
      >
        <IconPuzzle size={15} stroke={1.6} color="var(--mantine-color-gray-5)" />
      </ActionIcon>
    </Tooltip>
  )
}

/** A heading that folds its group. */
function GroupHeading({ label, open, onToggle }: { label: string; open: boolean; onToggle(): void }) {
  const { t } = useTranslation()
  return (
    <UnstyledButton onClick={onToggle} px="sm" pb={4} aria-expanded={open} aria-label={t('admin.navGroupToggle', { name: label })}
      data-testid="nav-group">
      <Group justify="space-between" wrap="nowrap" gap={6}>
        <Text size="xs" fw={600} c="dimmed" tt="uppercase">
          {label}
        </Text>
        <IconChevronDown size={14} color="var(--mantine-color-dimmed)"
          style={{ transform: open ? undefined : 'rotate(-90deg)', transition: 'transform 150ms ease' }} />
      </Group>
    </UnstyledButton>
  )
}

/** Asks for the counters again when another page opens, so they agree with the list it has just loaded. */
function useFreshCounts(pathname: string) {
  const qc = useQueryClient()
  const shown = useRef(pathname)
  useEffect(() => {
    if (shown.current === pathname) return
    shown.current = pathname
    void qc.invalidateQueries({ queryKey: qka.summary })
  }, [pathname, qc])
}

/**
 * The side menu: the day-to-day work grouped by task, then the system's own groups, folded until
 * opened. It lists only the pages the person's permissions open. Each group remembers whether it is
 * open; the group of the current page is always open. A folded group still shows the items where something waits,
 * so the number stands next to the name it belongs to.
 */
function Nav({ onNavigate, me }: { onNavigate(): void; me: Me }) {
  const { t, i18n } = useTranslation()
  const pages = useMyPages().data
  const { pathname } = useLocation()
  const summary = useSummary().data
  useFreshCounts(pathname)
  const modules = useAdminModules().data
  const moduleOn = (code: string) => modules?.find((m) => m.code === code)?.enabled === true
  const [toggled, setToggled] = useLocalStorage<Record<string, boolean>>({ key: 'admin-nav-groups', defaultValue: {} })
  const groups = [...withModulePages(workGroups, pages, i18n.language), ...systemGroups]
    .map((g) => ({ ...g, items: g.items.filter((it) => (!it.module || moduleOn(it.module)) && canOpen(me, it.to)) }))
    .filter((g) => g.items.length > 0)
  return (
    <Stack gap="md">
      <Box>
        <SearchButton />
        <AdminSearch me={me} moduleOn={moduleOn} pages={pages} />
      </Box>
      {groups.map((g, i) => {
        const here = g.items.some((it) => isActive(it, pathname))
        const open = !g.label || here || (toggled[g.label] ?? !g.folded)
        return (
          <Box key={g.label ?? i}>
            {g.label && (
              <GroupHeading label={t(g.label)} open={open}
                onToggle={() => setToggled({ ...toggled, [g.label!]: !open })} />
            )}
            {g.items.map((it) => {
              const badge = badgeOf(it, summary)
              return (
                <Collapse key={it.to} expanded={open || badge > 0} transitionDuration={150}>
                  <Box pt={2}>
                    <NavItemLink it={it} badge={badge} active={isActive(it, pathname)} onNavigate={onNavigate} />
                  </Box>
                </Collapse>
              )
            })}
          </Box>
        )
      })}
    </Stack>
  )
}

/** Whether anything in the menu waits for the person (the badges of pages they may open), for the folded menu's button on phones. */
function useWaiting(): boolean {
  const d = useSummary().data
  const me = useMe().data
  const { i18n } = useTranslation()
  const pages = useMyPages().data
  return !!d && [...withModulePages(workGroups, pages, i18n.language), ...systemGroups].some((g) => g.items.some((it) => canOpen(me, it.to) && badgeOf(it, d) > 0))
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
  const tabs = useTabs(useStartPath() ?? CABINET)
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
        <Menu.Item component={Link} {...tabs.link('/')} leftSection={<IconHome size={16} />}>
          {t('admin.residentPage')}
        </Menu.Item>
        <Menu.Item component={Link} {...tabs.link('/my')} leftSection={<IconUserCircle size={16} />}>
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
  useCloseOnBack(opened, close)
  if (me.isPending) {
    return (
      <Center h="100vh">
        <Loader />
      </Center>
    )
  }
  if (!me.data) return <Navigate to="/login" replace />
  if (!can(me.data, 'staff')) return <Navigate to="/" replace />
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
          <Nav onNavigate={close} me={me.data} />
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
        {canOpen(me.data, pathname) ? <Outlet /> : (
          <Alert color="gray" title={t('admin.roles.noAccess.title')} data-testid="no-access">
            {t('admin.roles.noAccess.text')}
          </Alert>
        )}
      </AppShell.Main>
    </AppShell>
  )
}
