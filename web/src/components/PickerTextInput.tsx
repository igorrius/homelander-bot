import { ActionIcon, TextInput } from '@mantine/core'
import { IconCalendar } from '@tabler/icons-react'
import { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

export type PickerFieldProps = {
  label: string
  description?: string
  value: string
  /** The new value, '' while the text is not a whole one; `bad` says the field holds text that is not. */
  onChange(v: string, bad: boolean): void
  required?: boolean
  disabled?: boolean
  error?: string
  /** The earliest value the picker offers, in the value's own form. */
  min?: string
  miw?: number
  maw?: number
  'data-autofocus'?: boolean
}

/**
 * A text field for a date (or date and time) typed in the UI language's format, with a calendar button that
 * opens the browser's own picker. The value is in the picker's form; `format` and `parse` translate it.
 */
export function PickerTextInput({ label, description, value, onChange, required, disabled, error, min, miw, maw, picker: pickerType,
  format, parse, placeholder, invalid, maxLength, inputMode, ...rest }: PickerFieldProps & {
  picker: 'date' | 'datetime-local'
  format(value: string, lang: string): string
  parse(text: string, lang: string): string | null
  placeholder: string
  /** What the field says while its text is not a whole value. */
  invalid: string
  maxLength: number
  inputMode?: 'numeric'
}) {
  const { t, i18n } = useTranslation()
  const lang = i18n.language
  const [text, setText] = useState(() => format(value, lang))
  const [seen, setSeen] = useState(value)
  const picker = useRef<HTMLInputElement>(null)
  // A value set from outside (the picker, a reset) replaces what was typed.
  if (value !== seen) {
    setSeen(value)
    if (value !== '' || parse(text, lang) !== null) setText(format(value, lang))
  }
  const bad = text.trim() !== '' && parse(text, lang) === null
  const type = (next: string) => {
    setText(next)
    const v = parse(next, lang) ?? ''
    setSeen(v)
    onChange(v, next.trim() !== '' && v === '')
  }
  return (
    <div style={{ position: 'relative', minWidth: miw, maxWidth: maw }}>
      <TextInput label={label} description={description} required={required} disabled={disabled} value={text} placeholder={placeholder}
        inputMode={inputMode} maxLength={maxLength} error={error ?? (bad ? invalid : undefined)} onChange={(e) => type(e.currentTarget.value)}
        rightSection={
          <ActionIcon variant="subtle" color="gray" aria-label={t('common.pickDate')} disabled={disabled} onClick={() => {
            const el = picker.current
            if (!el) return
            if (typeof el.showPicker === 'function') el.showPicker()
            else el.click()
          }}>
            <IconCalendar size={16} />
          </ActionIcon>
        }
        {...rest} />
      <input ref={picker} type={pickerType} tabIndex={-1} aria-hidden value={value} min={min}
        onChange={(e) => type(format(e.currentTarget.value, lang))}
        style={{ position: 'absolute', left: 0, bottom: 0, width: 1, height: 1, opacity: 0, pointerEvents: 'none' }} />
    </div>
  )
}
