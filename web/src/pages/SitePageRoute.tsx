import { useTranslation } from 'react-i18next'
import { useParams } from 'react-router'
import { useSite } from '../api/public'
import { BootScreen } from '../components/BootScreen'
import { FullPage } from '../components/FullPage'
import { PageFrame } from '../components/PageFrame'
import { SiteHeader } from '../components/SiteHeader'
import { useLocalized } from '../lib/localized'
import { NotFoundPage } from './NotFoundPage'

/** A published page at its own address (/contacts → contacts.html), or not found; page names it on a fixed route. */
export function SitePageRoute({ page: fixed }: { page?: string }) {
  const { t, i18n } = useTranslation()
  const params = useParams()
  const page = fixed ?? params.page ?? ''
  const site = useSite()
  const text = useLocalized()
  const name = text(site.data?.communityName) || t('home.title')
  // Neither our header nor a page until we know which layout the site has (see HomePage).
  if (site.isPending) return <BootScreen />
  if (!site.data?.pages?.includes(`/${page}`)) return <NotFoundPage />
  if (site.data.pageLayout === 'full') {
    return (
      <FullPage>
        <PageFrame src={`/site/${page}.html`} lang={i18n.language} title={name} fill loading={site.data.pageLoading} />
      </FullPage>
    )
  }
  return (
    <>
      <SiteHeader title={name} />
      <PageFrame src={`/site/${page}.html`} lang={i18n.language} title={name} />
    </>
  )
}
