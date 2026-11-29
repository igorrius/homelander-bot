import { useTranslation } from 'react-i18next'
import type { MyPenalty } from '../api/myPenalties'
import type { Penalty } from '../api/penalties'
import { formatDateTime } from './format'

/** Where the person's page is: their user card when registered, else the person page. */
export function personPath(p: Penalty['person']): string {
  return p.userId ? `/admin/users/${p.userId}?tab=penalties` : `/admin/modules/penalties/people/${p.messenger}/${p.externalId}`
}

export function personName(p: Penalty['person']): string {
  return p.name || (p.username ? `@${p.username}` : p.externalId)
}

/**
 * When a penalty ends now: the latest end of the chats where it still holds
 * (an admin may have changed it), else its end as issued; null = forever.
 */
export function currentEnd(p: Penalty): string | null {
  const live = p.chats.filter((c) => c.state === 'active' || c.state === 'pending')
  if (live.length === 0) return p.endsAt
  if (live.some((c) => c.endsAt === null)) return null
  return live.map((c) => c.endsAt as string).reduce((a, b) => (Date.parse(b) > Date.parse(a) ? b : a))
}

/** Until when a penalty runs, as one line. */
export function useUntil() {
  const { t, i18n } = useTranslation()
  return (p: Penalty) => {
    if (p.kind !== 'mute' && p.kind !== 'no_media' && p.kind !== 'ban') return '—'
    const end = currentEnd(p)
    return end ? formatDateTime(end, i18n.language) : t('admin.penalties.forever')
  }
}

const cardDays = 90

/**
 * Whether the cabinet home shows the penalties card: a penalty of the last
 * 90 days, one still in force, or an appeal waiting for a decision.
 */
export function showPenaltiesCard(items: MyPenalty[], now: Date): boolean {
  const since = now.getTime() - cardDays * 24 * 3600 * 1000
  return items.some((p) => p.state === 'active' || p.appeal?.state === 'open' || Date.parse(p.startsAt) >= since)
}

/** When the person's penalty ends now; null = forever or not timed. */
export function myEnd(p: MyPenalty): string | null {
  const live = p.chats.filter((c) => c.state === 'active')
  if (live.length === 0) return p.endsAt
  if (live.some((c) => c.endsAt === null)) return null
  return live.map((c) => c.endsAt as string).reduce((a, b) => (Date.parse(b) > Date.parse(a) ? b : a))
}

export const lastingKind = (k: Penalty['kind']) => k === 'mute' || k === 'no_media' || k === 'ban'

/** One line about how a penalty stands. */
export function usePenaltyStatus() {
  const { t, i18n } = useTranslation()
  return (p: MyPenalty): { label: string; color: string } => {
    if (p.annulled) return { label: t('cabinet.penalties.annulled'), color: 'grape' }
    if (p.state !== 'active') return { label: t('cabinet.penalties.over'), color: 'gray' }
    if (!lastingKind(p.kind)) return { label: t('cabinet.penalties.given'), color: 'gray' }
    const end = myEnd(p)
    return { label: end ? t('cabinet.penalties.until', { date: formatDateTime(end, i18n.language) }) : t('cabinet.penalties.untilActive'), color: 'red' }
  }
}
