import type { TFunction } from 'i18next'
import type { ProcessEdge, ProcessField, ProcessInfo, RequestDue } from '../api/requests'

export const units = { m: 1, h: 60, d: 1440 } as const
export type Unit = keyof typeof units

/** The largest unit that gives a whole number: 90 → 90 min, 120 → 2 h, 4320 → 3 d (never days on working hours). */
export function splitMinutes(min: number, days = true): { n: number; unit: Unit } {
  const a = Math.abs(min)
  if (a > 0 && days && a % units.d === 0) return { n: a / units.d, unit: 'd' }
  if (a > 0 && a % units.h === 0) return { n: a / units.h, unit: 'h' }
  return { n: a, unit: 'm' }
}

/** Exact time in words: "3 d", "1 h 30 min". */
export function durationText(t: TFunction, min: number, days = true): string {
  let left = Math.abs(Math.round(min))
  const parts: string[] = []
  for (const u of ['d', 'h', 'm'] as const) {
    if (u === 'd' && !days) continue
    const n = Math.floor(left / units[u])
    left -= n * units[u]
    if (n > 0) parts.push(t(`requests.deadlines.unitsShort.${u}`, { n }))
  }
  return parts.join(' ') || t('requests.deadlines.unitsShort.m', { n: 0 })
}

/** Rough time in words, one unit: "3 d", "5 h", "12 min". */
export function roughText(t: TFunction, min: number): string {
  const a = Math.abs(min)
  const u: Unit = a >= 2 * units.d ? 'd' : a >= units.h ? 'h' : 'm'
  return t(`requests.deadlines.unitsShort.${u}`, { n: Math.max(1, Math.floor(a / units[u])) })
}

export function minutesTo(at: string, now = Date.now()): number {
  return (new Date(at).getTime() - now) / 60_000
}

/** How a deadline reads on a badge, and its colour. */
export function dueText(t: TFunction, d: RequestDue, now = Date.now()): { text: string; color: string } {
  if (!d.at) return { text: t('requests.due.paused'), color: 'gray' }
  const left = minutesTo(d.at, now)
  if (left <= 0) return { text: t('requests.due.overdue', { time: roughText(t, left) }), color: 'red' }
  return { text: t('requests.due.left', { time: roughText(t, left) }), color: left <= 120 ? 'orange' : 'gray' }
}

/** The ordinary edges (not votes) a deadline on a step may take. */
export function edgesFrom(p: ProcessInfo | undefined, state: string): ProcessEdge[] {
  return (p?.published?.edges ?? []).filter((e) => (e.from === state || e.from === '*') && !e.approvals && e.to !== state)
}

/** The text an edge asks for that a deadline fills (the same choice as the server's textField). */
export function edgeText(e: ProcessEdge | undefined): ProcessField | undefined {
  const texts = (e?.require ?? []).filter((f) => f.type === 'text' || f.type === 'textarea')
  return texts.find((f) => f.required) ?? texts[0]
}

/** Whether a deadline can take the edge: it gives one text and nothing else. */
export function autoCan(e: ProcessEdge): boolean {
  const own = edgeText(e)
  return (e.require ?? []).every((f) => !f.required || f.key === own?.key)
}
