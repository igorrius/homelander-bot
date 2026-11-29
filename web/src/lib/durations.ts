import type { TFunction } from 'i18next'

/** A duration as the bot and the API read it: 30m, 2h, 7d; at least 5 minutes. */
export const durationPattern = /^(\d+)([mhd])$/i

/** Whether a typed duration is one the server accepts (forever aside). */
export function validDuration(s: string): boolean {
  const m = durationPattern.exec(s.trim())
  if (!m) return false
  const minutes = Number(m[1]) * { m: 1, h: 60, d: 1440 }[m[2].toLowerCase() as 'm' | 'h' | 'd']
  return minutes >= 5
}

/** A duration for people: "1 год", "7 д", or the text as typed when it is not one. */
export function durationLabel(t: TFunction, s: string): string {
  if (s === 'forever') return t('admin.penalties.forever')
  const m = durationPattern.exec(s)
  return m ? t(`admin.penalties.duration.unit.${m[2].toLowerCase()}`, { n: Number(m[1]) }) : s
}
