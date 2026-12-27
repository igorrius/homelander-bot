import { Badge, Text } from '@mantine/core'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { GuestPass, GuestPassStatus } from '../../api/guestPasses'
import { formatDateTime } from '../../lib/format'

const colors: Record<GuestPassStatus, string> = { open: 'blue', accepted: 'green', ended: 'gray' }

export function GuestPassBadge({ pass }: { pass: GuestPass }) {
  const { t } = useTranslation()
  return <Badge variant="light" color={colors[pass.status]} style={{ flexShrink: 0 }}>{t(`guests.status.${pass.status}`)}</Badge>
}

/** When the pass works; for an ended one, when and why it stopped. */
export function GuestPassTime({ pass }: { pass: GuestPass }) {
  const { t, i18n } = useTranslation()
  const [now] = useState(() => Date.now())
  const at = (iso: string) => formatDateTime(iso, i18n.language)
  if (pass.status === 'ended') {
    return (
      <Text size="sm" c="dimmed">
        {t('guests.endedAt', { at: at(pass.endedAt ?? pass.endsAt) })}{pass.endReason && ` (${t(`guests.reason.${pass.endReason}`)})`}
      </Text>
    )
  }
  if (new Date(pass.startsAt).getTime() > now) return <Text size="sm">{t('guests.fromUntil', { from: at(pass.startsAt), until: at(pass.endsAt) })}</Text>
  return <Text size="sm">{t('guests.until', { at: at(pass.endsAt) })}</Text>
}
