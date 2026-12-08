import { Container } from '@mantine/core'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useRegisterOptions, useSite } from '../api/public'
import { usePublicData } from '../api/publicData'
import { BootScreen } from '../components/BootScreen'
import { BuiltInHome } from '../components/BuiltInHome'
import { FullPage } from '../components/FullPage'
import { PageFrame } from '../components/PageFrame'
import { SiteHeader } from '../components/SiteHeader'
import { VersionFooter } from '../components/VersionFooter'
import { useLocalized } from '../lib/localized'

export function HomePage() {
  const { t, i18n } = useTranslation()
  const site = useSite()
  const options = useRegisterOptions()
  const text = useLocalized()
  const name = text(site.data?.communityName) || t('home.title')
  const welcome = text(site.data?.welcomeText) || t('home.welcomeDefault')
  // The page that failed to show up; the built-in home stands in for it until another one is published.
  const [failed, setFailed] = useState<string | null>(null)
  const pageUrl = site.data?.pageUrl
  const framed = pageUrl && pageUrl !== failed ? pageUrl : null
  const homeItems = site.data?.homeItems ?? []
  const publicData = usePublicData(!framed && homeItems.length > 0)
  // Until we know whether a page is published, show neither it nor the built-in home, nor even our header
  // (its default title would flash before a full-window page). index.html usually brings the answer along.
  if (site.isPending) return <BootScreen />
  if (framed && site.data?.pageLayout === 'full') {
    return (
      <FullPage>
        <PageFrame src={framed} lang={i18n.language} title={name} onFail={() => setFailed(framed)} fill
          loading={site.data.pageLoading} />
      </FullPage>
    )
  }
  if (framed) {
    return (
      <>
        <SiteHeader title={name} />
        {/* Full width below our header: the page owns its own layout. */}
        <PageFrame src={framed} lang={i18n.language} title={name} onFail={() => setFailed(framed)} />
      </>
    )
  }
  return (
    <>
      <SiteHeader title={name} />
      <BuiltInHome name={name} welcome={welcome} houses={site.isPending ? undefined : options.data?.houses} homeItems={homeItems}
        data={publicData.data} />
      <Container size="lg" py="lg">
        <VersionFooter />
      </Container>
    </>
  )
}
