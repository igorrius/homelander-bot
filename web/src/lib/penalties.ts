import { useTranslation } from 'react-i18next'
import type { Penalty } from '../api/penalties'
import { formatDateTime } from './format'

/** Where the person's page is: their user card when registered, else the person page. */
export function personPath(p: Penalty['person']): string {
  return p.userId ? `/admin/users/${p.userId}?tab=penalties` : `/admin/modules/penalties/people/${p.messenger}/${p.externalId}`
}

export function personName(p: Penalty['person']): string {
  return p.name || (p.username ? `@${p.username}` : p.externalId)
}

/** Until when a penalty runs, as one line. */
export function useUntil() {
  const { t, i18n } = useTranslation()
  return (p: Penalty) => {
    if (p.kind !== 'mute' && p.kind !== 'no_media' && p.kind !== 'ban') return '—'
    return p.endsAt ? formatDateTime(p.endsAt, i18n.language) : t('admin.penalties.forever')
  }
}
