import { AppShell, Box, Center, Container, Group, Loader, NavLink, Stack } from '@mantine/core'
import { useMediaQuery } from '@mantine/hooks'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, Navigate, Outlet, useLocation, useNavigate, useNavigationType } from 'react-router'
import { useMe, useSite } from '../../api/public'
import { ResidentBottomBar } from '../../cabinet/ResidentBottomBar'
import { BOTTOM_BAR_HEIGHT, type NavItem, useResidentNav, WIDE } from '../../cabinet/residentNav'
import { CABINET, isStart, markLaunched, useStartPath } from '../../cabinet/startPage'
import { HelpButton } from '../../components/HelpButton'
import { LanguageSwitcher } from '../../components/LanguageSwitcher'
import { Account, Brand } from '../../components/SiteHeader'
import { VersionFooter } from '../../components/VersionFooter'
import { openTab } from '../../lib/appHistory'
import { useLocalized } from '../../lib/localized'
import { InstallNavLink } from './InstallCard'


/** The sidebar: the pages of the bottom bar, in the community's order, the middle one first. */
function SideNav({ items }: { items: NavItem[] }) {
  return (
    <Stack gap={2}>
      {items.filter((e) => e.to !== undefined).map((e) => (
        <NavLink
          key={e.id}
          component={Link}
          to={e.to ?? '/my'}
          label={e.label}
          leftSection={<e.icon size={18} stroke={1.6} />}
          active={e.active}
          aria-current={e.active ? 'page' : undefined}
        />
      ))}
    </Stack>
  )
}

/**
 * The resident cabinet frame and its guard: any signed-in (so active) user
 * gets in, a guest is sent to log in and brought back. Phones get a bottom
 * bar, wide screens a sidebar; both list the items of useResidentNav in the community's order.
 */
export function CabinetLayout() {
  const { t } = useTranslation()
  const me = useMe()
  const site = useSite()
  const text = useLocalized()
  const { pathname, search, state } = useLocation()
  const wide = useMediaQuery(WIDE, false, { getInitialValueInEffect: false })
  const { items } = useResidentNav()
  // Opened as a start (the app's icon, or just signed in) the cabinet hands over to the page on the
  // middle button of the bar, which the community chose as the main one.
  const navigationType = useNavigationType()
  const [starting] = useState(() => pathname === CABINET && isStart(state, navigationType))
  const start = useStartPath()
  const navigate = useNavigate()
  const started = useRef(false)
  useEffect(() => markLaunched(), [])
  useEffect(() => {
    if (!starting || started.current || !me.data || start === null) return
    started.current = true
    // A main page already open underneath is gone back to: a second one would be a dead press of back.
    if (start !== CABINET) openTab(navigate, pathname, start, start)
  }, [starting, start, me.data, navigate, pathname])
  const communityName = text(site.data?.communityName)
  // iOS names a home-screen icon after this tag when the cabinet is added.
  useEffect(() => {
    if (communityName) document.querySelector('meta[name="apple-mobile-web-app-title"]')?.setAttribute('content', communityName)
  }, [communityName])
  // Nothing may widen the cabinet sideways: on Android a page wider than the screen also moves the
  // header and the bottom bar (they are fixed to the widened page), so a stray wide element
  // would push them off screen.
  useEffect(() => {
    const root = document.documentElement
    const before = root.style.overflowX
    root.style.overflowX = 'clip'
    return () => {
      root.style.overflowX = before
    }
  }, [])
  if (me.isPending || (starting && me.data && start === null)) {
    return (
      <Center h="100vh">
        <Loader />
      </Center>
    )
  }
  if (!me.data) return <Navigate to={'/login?next=' + encodeURIComponent(pathname + search)} replace />
  const name = communityName || t('cabinet.title')
  const navLabel = t('cabinet.nav.label')
  return (
    <AppShell
      header={{ height: 60 }}
      navbar={wide ? { width: 240, breakpoint: 'sm' } : undefined}
      footer={wide ? undefined : { height: BOTTOM_BAR_HEIGHT }}
      padding="md"
    >
      <AppShell.Header>
        <Group h="100%" px="md" justify="space-between" wrap="nowrap" gap="md">
          <Brand title={name} to="/my" home={start ?? CABINET} testId="cabinet-header-name" />
          <Group gap="sm" wrap="nowrap" style={{ flex: 'none' }}>
            <Account />
            <HelpButton />
            <LanguageSwitcher />
          </Group>
        </Group>
      </AppShell.Header>
      {wide ? (
        <AppShell.Navbar p="sm" aria-label={navLabel}>
          <SideNav items={items} />
          <InstallNavLink />
        </AppShell.Navbar>
      ) : (
        <AppShell.Footer>
          <ResidentBottomBar label={navLabel} />
        </AppShell.Footer>
      )}
      <AppShell.Main bg="light-dark(var(--mantine-color-gray-0), var(--mantine-color-dark-8))">
        <Container size={640} px={0} py={{ base: 'xs', sm: 'md' }}>
          <Outlet />
          {/* The version, for residents' screenshots when they report a problem. */}
          <Box mt="xl">
            <VersionFooter />
          </Box>
        </Container>
      </AppShell.Main>
    </AppShell>
  )
}
