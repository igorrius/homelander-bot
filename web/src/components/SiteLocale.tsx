import { useEffect } from 'react'
import { useSite } from '../api/public'
import { applyDefaultLocale } from '../i18n'

/** Switches to the site's default language for visitors who never chose one, or chose one the community turned off. */
export function SiteLocale() {
  const site = useSite().data
  const lang = site?.defaultLocale
  const enabled = (site?.languages ?? []).join(',')
  useEffect(() => {
    if (lang) applyDefaultLocale(lang, enabled ? enabled.split(',') : [])
  }, [lang, enabled])
  return null
}
