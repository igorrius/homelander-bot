import type { TFunction } from 'i18next'
import type { ApiError } from '../api/client'
import type { ActionResult } from '../api/moduleActions'

export type ActionOutcome = { color: string; text: string }

/** What a call came to, in words: the module's answer or the core's reason. */
export function actionOutcome(t: TFunction, label: string, res?: ActionResult, err?: ApiError | null): ActionOutcome | null {
  if (err) {
    if (err.code === 'action_forbidden') return { color: 'gray', text: t('cabinet.actions.noAccess') }
    if (err.code === 'action_unavailable') return { color: 'gray', text: t('cabinet.actions.gone') }
    return { color: 'red', text: t('cabinet.actions.failed', { action: label }) }
  }
  if (!res) return null
  switch (res.error) {
    case 'cooldown':
      return { color: 'yellow', text: t('cabinet.actions.cooldown', { action: label, count: res.wait ?? 0 }) }
    case 'limited':
      return { color: 'yellow', text: t('cabinet.actions.limited') }
    case 'failed':
    case 'timeout':
      return { color: 'red', text: t('cabinet.actions.failed', { action: label }) }
  }
  const text = res.text || t('cabinet.actions.done')
  return res.ok ? { color: 'teal', text: `${label}: ${text}` } : { color: 'orange', text: `${label}: ${text}` }
}
