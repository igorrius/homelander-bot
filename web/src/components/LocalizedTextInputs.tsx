import { Stack, Textarea, TextInput } from '@mantine/core'
import type { LocalizedText } from '../api/types'
import type { Locale } from '../i18n'
import { useLanguages } from '../lib/languages'

const tags = { uk: 'УК', en: 'EN' } as const

/**
 * One input per language the community uses for admin-entered text; texts in
 * a language turned off stay in value untouched.
 */
export function LocalizedTextInputs({ label, value, onChange, error, multiline = false, locales }: {
  label: string
  value: LocalizedText
  onChange(v: LocalizedText): void
  error?: string
  multiline?: boolean
  /** The languages to show; default: the community's. */
  locales?: Locale[]
}) {
  const enabled = useLanguages()
  const shown = locales ?? enabled
  return (
    <Stack gap="xs">
      {shown.map((loc, i) => {
        const props = {
          label: shown.length > 1 ? `${label} (${tags[loc]})` : label,
          value: value[loc] ?? '',
          error: i === shown.length - 1 ? error : undefined,
          onChange: (e: { currentTarget: { value: string } }) => onChange({ ...value, [loc]: e.currentTarget.value }),
        }
        return multiline ? <Textarea key={loc} autosize minRows={3} {...props} /> : <TextInput key={loc} {...props} />
      })}
    </Stack>
  )
}
