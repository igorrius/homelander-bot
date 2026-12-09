import { useEffect } from 'react'
import { useLocation } from 'react-router'
import { useSite } from '../api/public'
import { useLocalized } from '../lib/localized'
import { siteTitle } from '../lib/siteTitle'

/**
 * Keeps the browser tab's title on the community's name, and on a site page's own title on its address,
 * as the server already put into index.html. A simple page (/p/…) sets its own title.
 */
export function SiteTitle() {
  const { pathname } = useLocation()
  const site = useSite().data
  const text = useLocalized()
  const name = text(site?.communityName)
  const title = site ? siteTitle(pathname, site.pageTitles, site.pageUrl ? site.pages : [], name) : ''
  const simplePage = pathname.startsWith('/p/')
  useEffect(() => {
    if (title && !simplePage) document.title = title
  }, [title, simplePage])
  return null
}
