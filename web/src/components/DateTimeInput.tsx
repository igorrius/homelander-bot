import { useTranslation } from 'react-i18next'
import { dateTimePlaceholder, formatDateTimeInput, parseDateTimeInput } from '../lib/dateTime'
import { PickerTextInput, type PickerFieldProps } from './PickerTextInput'

/**
 * A date and time ("2023-06-15T18:00" in and out, as <input type="datetime-local"> holds it: the viewer's time
 * zone) typed in the UI language's format: "15.06.2023 18:00" in Ukrainian, "06/15/2023 6:00 PM" in English,
 * whatever the browser's own language. The calendar button opens the browser's date-and-time picker. While the
 * text is not a whole date and time the value is '' and the field says so; `onChange`'s second argument tells.
 */
export function DateTimeInput(props: PickerFieldProps) {
  const { t, i18n } = useTranslation()
  return (
    <PickerTextInput {...props} picker="datetime-local" format={formatDateTimeInput} parse={parseDateTimeInput} maxLength={24}
      placeholder={dateTimePlaceholder(i18n.language, t)} invalid={t('validation.invalidDateTime')} />
  )
}
