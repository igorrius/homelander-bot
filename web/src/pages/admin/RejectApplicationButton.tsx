import { Stack, Text, Textarea, type ButtonProps } from '@mantine/core'
import { useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { ConfirmButton } from '../../components/ConfirmButton'

/** How long the reason may be, as the server allows. */
export const maxRejectReason = 500

/**
 * Reject an application after a confirmation that takes an optional reason: the bot passes it to the person, so they
 * know what to do (#407).
 */
export function RejectApplicationButton({ name, onReject, children, ...props }: ButtonProps & { name: string; onReject(reason: string): void; children: ReactNode }) {
  const { t } = useTranslation()
  const [reason, setReason] = useState('')
  return (
    <ConfirmButton {...props} onOpenChange={(opened) => opened && setReason('')} onConfirm={() => onReject(reason.trim())}
      message={
        <Stack gap="sm" mb="lg">
          <Text>{t('admin.applications.rejectConfirm', { name })}</Text>
          <Textarea label={t('admin.applications.rejectReason')} description={t('admin.applications.rejectReasonHint')}
            autosize minRows={2} maxRows={6} maxLength={maxRejectReason} value={reason} onChange={(e) => setReason(e.currentTarget.value)} />
        </Stack>
      }>
      {children}
    </ConfirmButton>
  )
}
