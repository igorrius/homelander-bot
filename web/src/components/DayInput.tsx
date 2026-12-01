import { ActionIcon, TextInput } from '@mantine/core'
import { IconCalendar } from '@tabler/icons-react'
import { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { dayPattern, formatDayInput, parseDayInput } from '../lib/day'

/**
 * A date ("YYYY-MM-DD" in and out) typed in the UI language's format: "15.06.2023" in Ukrainian, the
 * locale's order in English, whatever the browser's own language. The calendar button opens the
 * browser's date picker. While the text is not a whole date the value is '' and the field says so.
 */
export function DayInput({ label, description, value, onChange, required, error, min, miw, ...rest }: {
  label: string
  description?: string
  value: string
  onChange(v: string): void
  required?: boolean
  error?: string
  /** The earliest date the picker offers ("YYYY-MM-DD"). */
  min?: string
  miw?: number
  'data-autofocus'?: boolean
}) {
  const { t, i18n } = useTranslation()
  const lang = i18n.language
  const [text, setText] = useState(() => formatDayInput(value, lang))
  const [seen, setSeen] = useState(value)
  const picker = useRef<HTMLInputElement>(null)
  // A value set from outside (the picker, a reset) replaces what was typed.
  if (value !== seen) {
    setSeen(value)
    if (value !== '' || parseDayInput(text, lang) !== null) setText(formatDayInput(value, lang))
  }
  const { order, sep } = dayPattern(lang)
  const placeholder = order.map((p) => t(`common.datePart.${p}`)).join(sep)
  const bad = text.trim() !== '' && parseDayInput(text, lang) === null
  const type = (next: string) => {
    setText(next)
    const iso = parseDayInput(next, lang) ?? ''
    setSeen(iso)
    onChange(iso)
  }
  return (
    <div style={{ position: 'relative', minWidth: miw }}>
      <TextInput label={label} description={description} required={required} value={text} placeholder={placeholder} inputMode="numeric"
        maxLength={10} error={error ?? (bad ? t('validation.invalidDate') : undefined)} onChange={(e) => type(e.currentTarget.value)}
        rightSection={
          <ActionIcon variant="subtle" color="gray" aria-label={t('common.pickDate')} onClick={() => {
            const el = picker.current
            if (!el) return
            if (typeof el.showPicker === 'function') el.showPicker()
            else el.click()
          }}>
            <IconCalendar size={16} />
          </ActionIcon>
        }
        {...rest} />
      <input ref={picker} type="date" tabIndex={-1} aria-hidden value={value} min={min}
        onChange={(e) => type(formatDayInput(e.currentTarget.value, lang))}
        style={{ position: 'absolute', left: 0, bottom: 0, width: 1, height: 1, opacity: 0, pointerEvents: 'none' }} />
    </div>
  )
}
