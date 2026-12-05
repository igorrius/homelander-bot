import { SegmentedControl } from '@mantine/core'
import { useTranslation } from 'react-i18next'
import { setLocale, type Locale } from '../i18n'
import { useLanguages } from '../lib/languages'

const labels: Record<Locale, string> = { uk: 'УК', en: 'EN' }

/** The language switcher; hidden when the community uses one language. */
export function LanguageSwitcher() {
  const { t, i18n } = useTranslation()
  const languages = useLanguages()
  if (languages.length < 2) return null
  return (
    <SegmentedControl
      aria-label={t('language.label')}
      size="xs"
      value={i18n.language}
      onChange={(v) => void setLocale(v as Locale)}
      data={languages.map((l) => ({ value: l, label: labels[l] }))}
    />
  )
}
