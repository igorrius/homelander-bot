import i18next from 'i18next'
import { initReactI18next } from 'react-i18next'
import { loadFresh } from './lib/staleBuild'

/** The languages shipped with the app; others come as language packs from the server. */
export const supportedLocales = ['uk', 'en'] as const
/** A language code: a shipped one or a language pack's (e.g. "pl"). */
export type Locale = string
export const defaultLocale: Locale = 'uk'
const storageKey = 'locale'
const shipped = new Set<string>(supportedLocales)

/**
 * The shipped languages' texts, each a file of its own: a visitor downloads only the language they see.
 */
const shippedTexts: Record<string, () => Promise<{ default: Record<string, unknown> }>> = {
  uk: () => import('./locales/uk.json'),
  en: () => import('./locales/en.json'),
}

/**
 * The language to start in: the one this browser chose, else the site's default from the settings the
 * server put into index.html, else the app default. A language pack's texts arrive later (applyDefaultLocale).
 */
function startLocale(): Locale {
  const saved = typeof localStorage === 'undefined' ? null : localStorage.getItem(storageKey)
  if (saved && shipped.has(saved)) return saved
  const el = typeof document === 'undefined' ? null : document.getElementById('homelander-site')
  try {
    const site = JSON.parse(el?.textContent ?? '') as { defaultLocale?: string } | null
    if (site?.defaultLocale && shipped.has(site.defaultLocale)) return site.defaultLocale
  } catch {
    // no settings in the page
  }
  return defaultLocale
}

export const i18n = i18next.createInstance()

/** Initialises i18next without texts: prepareI18n (or loadLocale) brings them. */
export function initI18n() {
  if (!i18n.isInitialized) {
    void i18n.use(initReactI18next).init({
      resources: {},
      lng: startLocale(),
      fallbackLng: defaultLocale,
      interpolation: { escapeValue: false },
      initAsync: false,
    })
    i18n.on('languageChanged', (lng) => {
      document.documentElement.lang = lng
    })
    document.documentElement.lang = i18n.language
  }
  return i18n
}

/** Loads the texts of the language the app starts in; render after it. */
export async function prepareI18n() {
  initI18n()
  await loadLocale(i18n.language)
}

/** Makes sure the texts of a language are loaded: shipped, or a language pack from the server. */
export async function loadLocale(locale: Locale): Promise<boolean> {
  if (i18n.hasResourceBundle(locale, 'translation')) return true
  const shippedText = shippedTexts[locale]
  try {
    if (shippedText) {
      i18n.addResourceBundle(locale, 'translation', (await loadFresh(shippedText)).default, true, true)
      return true
    }
    const res = await fetch(`/api/v1/i18n/${encodeURIComponent(locale)}`, { headers: { 'X-Requested-With': 'homelander' } })
    if (!res.ok) return false
    i18n.addResourceBundle(locale, 'translation', await res.json(), true, true)
    return true
  } catch {
    return false
  }
}

/** Switches the language and remembers the choice in this browser. */
export async function setLocale(locale: Locale) {
  if (!(await loadLocale(locale))) return
  localStorage.setItem(storageKey, locale)
  await i18n.changeLanguage(locale)
}

/**
 * Uses the site's default language unless this browser already chose one of
 * the languages the community uses (enabled; empty means the shipped ones).
 * Texts a language pack lacks show in the default language (English when the
 * default is itself a pack).
 */
export function applyDefaultLocale(locale: string, enabled: readonly string[] = []) {
  const usable = (l: string | null): l is Locale => !!l && (enabled.length === 0 ? shipped.has(l) : enabled.includes(l))
  const fallback = shipped.has(locale) ? locale : 'en'
  i18n.options.fallbackLng = [fallback]
  const saved = localStorage.getItem(storageKey)
  const want = usable(saved) ? saved : locale
  if (!usable(want)) return
  if (i18n.language === want) return
  if (i18n.hasResourceBundle(want, 'translation') && i18n.hasResourceBundle(fallback, 'translation')) {
    void i18n.changeLanguage(want)
    return
  }
  // A language pack falls back to a shipped language: its texts come along.
  void Promise.all([loadLocale(want), want === fallback ? true : loadLocale(fallback)]).then(async ([ok]) => {
    if (ok) await i18n.changeLanguage(want)
  })
}

initI18n()
