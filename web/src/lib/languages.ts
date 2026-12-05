import { useSite } from '../api/public'
import { supportedLocales, type Locale } from '../i18n'

/** The languages the community uses, in the system's order (all until the site is loaded). */
export function enabledLocales(languages: readonly string[] | undefined): Locale[] {
  if (!languages?.length) return [...supportedLocales]
  return supportedLocales.filter((l) => languages.includes(l))
}

/** The languages the community uses, from the site settings. */
export function useLanguages(): Locale[] {
  return enabledLocales(useSite().data?.languages)
}
