/**
 * A date and time as people type it in the UI language: "15.06.2023 18:00" in Ukrainian, "06/15/2023 6:00 PM"
 * in English. The value is what <input type="datetime-local"> holds ("2023-06-15T18:00", the viewer's time zone),
 * so lib/datetimeLocal turns it into the instant the API gets.
 */
import { dayPattern, formatDayInput, parseDayInput } from './day'

/** Whether the language writes time with AM/PM ("6:00 PM") rather than 24 hours ("18:00"). */
export function uses12Hours(lang: string): boolean {
  const hc = new Intl.DateTimeFormat(lang, { hour: 'numeric' }).resolvedOptions().hourCycle
  return hc === 'h12' || hc === 'h11'
}

const p2 = (n: number) => String(n).padStart(2, '0')

/** "2023-06-15T18:00" as the language writes it ("15.06.2023 18:00"); '' for none or a bad value. */
export function formatDateTimeInput(value: string, lang: string): string {
  const m = value.match(/^(\d{4}-\d{2}-\d{2})T(\d{2}):(\d{2})/)
  if (!m) return ''
  const day = formatDayInput(m[1], lang)
  if (!day) return ''
  const h = Number(m[2])
  const time = uses12Hours(lang) ? `${h % 12 || 12}:${m[3]} ${h < 12 ? 'AM' : 'PM'}` : `${m[2]}:${m[3]}`
  return `${day} ${time}`
}

/** Reads "18:00", "18.00", "6:00 pm", "6pm" as [18, 0]; null if it is not a time. Either clock works in any language. */
export function parseTime(text: string): [number, number] | null {
  const m = text.trim().match(/^(\d{1,2})(?:[:.](\d{2}))?\s*(?:([ap])\.?\s*m\.?)?$/i)
  if (!m) return null
  const period = m[3]?.toLowerCase()
  if (m[2] === undefined && !period) return null
  let h = Number(m[1])
  const min = m[2] === undefined ? 0 : Number(m[2])
  if (min > 59) return null
  if (period) {
    if (h < 1 || h > 12) return null
    h = (h % 12) + (period === 'p' ? 12 : 0)
  } else if (h > 23) return null
  return [h, min]
}

/** Reads a typed date and time ("15.06.2023 18:00", "15.06.2023, 18.00") as "2023-06-15T18:00"; null if it is not one. */
export function parseDateTimeInput(text: string, lang: string): string | null {
  const s = text.trim()
  const at = s.search(/[\s,]/)
  if (at < 0) return null
  const day = parseDayInput(s.slice(0, at), lang)
  const time = parseTime(s.slice(at).replace(/^[\s,]+/, ''))
  if (!day || !time) return null
  return `${day}T${p2(time[0])}:${p2(time[1])}`
}

/** "дд.мм.рррр гг:хх" / "mm/dd/yyyy hh:mm AM/PM": the field's placeholder in the language. */
export function dateTimePlaceholder(lang: string, t: (key: string) => string): string {
  const { order, sep } = dayPattern(lang)
  const day = order.map((p) => t(`common.datePart.${p}`)).join(sep)
  const time = `${t('common.timePart.hour')}:${t('common.timePart.minute')}`
  return `${day} ${time}${uses12Hours(lang) ? ` ${t('common.timePart.period')}` : ''}`
}
