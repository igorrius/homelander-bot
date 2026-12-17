import type { TFunction } from 'i18next'
import { ApiError } from '../../../api/client'
import type { FieldDef } from '../../../api/fields'
import type { LocalizedText } from '../../../api/types'

/**
 * The text for a record refused because a unique field value of it is held by another record (a rejected record
 * brought back while its number is on the right one), or null for any other error.
 */
export function takenText(t: TFunction, err: unknown, defs: FieldDef[], label: (t: LocalizedText) => string): string | null {
  if (!(err instanceof ApiError)) return null
  const names = Object.entries(err.fields)
    .filter(([k, why]) => k.startsWith('fields.') && why === 'taken')
    .map(([k]) => defs.find((d) => d.code === k.slice('fields.'.length)))
    .map((d) => (d ? label(d.names) : ''))
    .filter(Boolean)
  return names.length > 0 ? t('admin.property.uniqueTaken', { names: names.join(', ') }) : null
}
