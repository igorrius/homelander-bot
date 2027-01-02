import { Box, Container } from '@mantine/core'
import { useMediaQuery } from '@mantine/hooks'
import { lazy, Suspense, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Navigate, useLocation, useNavigate, useParams } from 'react-router'
import { useMe, useRegisterOptions, useSite } from '../api/public'
import { usePublicData } from '../api/publicData'
import type { HomeItem } from '../api/types'
import { BootScreen } from '../components/BootScreen'
import { ResidentBottomBar } from '../cabinet/ResidentBottomBar'
import { CABINET, useStartPath } from '../cabinet/startPage'
import { BOTTOM_BAR_HEIGHT, WIDE } from '../cabinet/residentNav'
import { FullPage } from '../components/FullPage'
import { PageFrame } from '../components/PageFrame'
import { SiteHeader } from '../components/SiteHeader'
import { VersionFooter } from '../components/VersionFooter'
import { useTabs } from '../lib/appHistory'
import { useLocalized } from '../lib/localized'
import { isStandalone } from '../lib/pwa'
import { wasSignedIn } from '../lib/signedInMark'
import { loadFresh } from '../lib/staleBuild'
import { NotFoundPage } from './NotFoundPage'

// Loaded only where the built-in home shows: a site's visitors never need it.
const BuiltInHome = lazy(() => loadFresh(() => import('../components/BuiltInHome')).then((m) => ({ default: m.BuiltInHome })))

/**
 * The site's addresses: the home page (/) and the published pages at their own addresses (/contacts →
 * contacts.html; page names it on a fixed route). One component for all of them, so going from one page
 * to another keeps the same frame: a link between pages (the frame asks with homelander:navigate) only
 * changes the route, the frame swaps its document and the current page stays on screen until the next
 * is ready, instead of the whole app loading again.
 *
 * Until it knows what is published it shows the loading screen, neither a page nor the built-in home, nor
 * even our header (its default title would flash before a full-window page); index.html usually brings
 * the answer along. A home page that does not show up gives way to the built-in one.
 *
 * In the installed app a session that ended brings up the sign-in, as it does in the cabinet: the site
 * without the bottom bar would look like the app had lost its menu.
 */
export function SiteRoute({ page: fixed }: { page?: string }) {
  const { t, i18n } = useTranslation()
  const params = useParams()
  const navigate = useNavigate()
  const { pathname, search } = useLocation()
  const me = useMe().data
  const signedIn = !!me
  const home = useStartPath(signedIn) ?? CABINET
  const tabs = useTabs(home)
  const page = fixed ?? params.page ?? ''
  const site = useSite()
  const text = useLocalized()
  const name = text(site.data?.communityName) || t('home.title')
  // The page that failed to show up; the built-in home stands in for it until another one is published.
  const [failed, setFailed] = useState<string | null>(null)
  const bar = useSiteBar()
  if (me === null && isStandalone() && wasSignedIn()) return <Navigate to={'/login?next=' + encodeURIComponent(pathname + search)} replace />
  if (site.isPending) return <BootScreen />
  const pages = site.data?.pages ?? []
  let src: string | null
  if (page === '') {
    const pageUrl = site.data?.pageUrl
    src = pageUrl && pageUrl !== failed ? pageUrl : null
  } else {
    if (!pages.includes(`/${page}`)) return <NotFoundPage />
    src = `/site/${page}.html`
  }
  if (!src) {
    return (
      <>
        <BuiltInHomePage name={name} welcome={text(site.data?.welcomeText) || t('home.welcomeDefault')}
          homeItems={site.data?.homeItems ?? []} />
        {bar && <SiteBottomBar spacer />}
      </>
    )
  }
  const current = src
  // A link on the page. The home page and the cabinet are tabs (see appHistory); other pages are steps,
  // and the page already open is not one.
  const follow = (to: string) => {
    if (to === '/' || to === '/my') tabs.go(to)
    else void navigate(to, { replace: to === pathname })
  }
  const frame = (
    <PageFrame src={current} lang={i18n.language} title={name} pages={pages} onNavigate={follow} appLinks
      onFail={page === '' ? () => setFailed(current) : undefined} fill={site.data?.pageLayout === 'full'}
      loading={site.data?.pageLoading} />
  )
  if (site.data?.pageLayout === 'full') {
    return (
      <>
        <FullPage bottom={bar ? SITE_BAR_SPACE : undefined}>{frame}</FullPage>
        {bar && <SiteBottomBar />}
      </>
    )
  }
  return (
    <>
      <SiteHeader title={name} />
      {/* Full width below our header: the page owns its own layout. */}
      {frame}
      {bar && <SiteBottomBar spacer />}
    </>
  )
}

/** The room the bottom bar takes at the bottom of the window. */
const SITE_BAR_SPACE = `calc(${BOTTOM_BAR_HEIGHT}px + env(safe-area-inset-bottom))`

/** Whether the site shows the resident bottom bar: on a phone, to someone signed in. */
function useSiteBar(): boolean {
  const me = useMe()
  const wide = useMediaQuery(WIDE, false, { getInitialValueInEffect: false })
  return !wide && !!me.data
}

/**
 * The cabinet's bottom bar under the site, so a resident moves between the site and the cabinet as
 * between an app's tabs. spacer: also keep room for it at the end of the page.
 */
function SiteBottomBar({ spacer = false }: { spacer?: boolean }) {
  const { t } = useTranslation()
  return (
    <>
      {spacer && <Box h={SITE_BAR_SPACE} />}
      <Box pos="fixed" left={0} right={0} bottom={0} bg="var(--mantine-color-body)" data-testid="site-bottom-bar"
        style={{ zIndex: 200, height: SITE_BAR_SPACE, paddingBottom: 'env(safe-area-inset-bottom)', borderTop: '1px solid var(--mantine-color-default-border)' }}>
        <Box h={BOTTOM_BAR_HEIGHT}>
          <ResidentBottomBar label={t('cabinet.nav.label')} onSite />
        </Box>
      </Box>
    </>
  )
}

/** The built-in home: when nothing is published, or the published page did not show up. */
function BuiltInHomePage({ name, welcome, homeItems }: { name: string; welcome: string; homeItems: HomeItem[] }) {
  const options = useRegisterOptions()
  const publicData = usePublicData(homeItems.length > 0)
  return (
    <>
      <SiteHeader title={name} />
      <Suspense fallback={null}>
        <BuiltInHome name={name} welcome={welcome} houses={options.data?.houses} homeItems={homeItems} data={publicData.data} />
      </Suspense>
      <Container size="lg" py="lg">
        <VersionFooter />
      </Container>
    </>
  )
}
