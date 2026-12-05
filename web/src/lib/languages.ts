import { useTranslation } from 'react-i18next'
import { useSite } from '../api/public'
import { supportedLocales, type Locale } from '../i18n'

/** The languages the community uses (the shipped ones until the site is loaded). */
export function enabledLocales(languages: readonly string[] | undefined): Locale[] {
  if (!languages?.length) return [...supportedLocales]
  return [...languages]
}

/** The languages the community uses, from the site settings. */
export function useLanguages(): Locale[] {
  return enabledLocales(useSite().data?.languages)
}

const tags: Record<string, string> = { uk: 'УК', en: 'EN' }

/** A short tag for a language in switchers and input labels ("УК", "EN", "PL"). */
export function languageTag(code: string): string {
  return tags[code] ?? code.toUpperCase()
}

/** A language's name: its own name from the server, else the app's text, else its code. */
export function useLanguageName(): (code: string) => string {
  const { t } = useTranslation()
  const names = useSite().data?.languageNames
  return (code) => names?.[code] ?? t(`language.${code}`, { defaultValue: code })
}
