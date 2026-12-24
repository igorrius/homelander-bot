import type { TFunction } from 'i18next'

/** Why a vote in a general meeting can't be given now; a code this version doesn't know gets the generic text. */
export const voteRefusal = (t: TFunction, code: string): string =>
  t(`cabinet.meetings.no.${code}`, { defaultValue: '' }) || t('cabinet.meetings.no.unknown')
