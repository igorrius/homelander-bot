import { useTranslation } from 'react-i18next'
import { dayPattern, formatDayInput, parseDayInput } from '../lib/day'
import { PickerTextInput, type PickerFieldProps } from './PickerTextInput'

/**
 * A date ("YYYY-MM-DD" in and out) typed in the UI language's format: "15.06.2023" in Ukrainian, the
 * locale's order in English, whatever the browser's own language. The calendar button opens the
 * browser's date picker. While the text is not a whole date the value is '' and the field says so.
 */
export function DayInput(props: PickerFieldProps) {
  const { t, i18n } = useTranslation()
  const { order, sep } = dayPattern(i18n.language)
  return (
    <PickerTextInput {...props} picker="date" format={formatDayInput} parse={parseDayInput} inputMode="numeric" maxLength={10}
      placeholder={order.map((p) => t(`common.datePart.${p}`)).join(sep)} invalid={t('validation.invalidDate')} />
  )
}
