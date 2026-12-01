import { Alert, Button, Group, Modal, Stack, Text, Textarea } from '@mantine/core'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useApiErrors } from '../../../lib/errors'

/**
 * Asks for a reason before rejecting or deleting: the reason goes with the action into the record and the
 * audit log. `onConfirm` runs the action; the dialog closes when it succeeds.
 */
export function ReasonModal({ opened, title, hint, action, color = 'red', error, busy, onClose, onConfirm }: {
  opened: boolean
  title: string
  hint: string
  /** The confirming button's text. */
  action: string
  color?: string
  error: unknown
  busy: boolean
  onClose(): void
  onConfirm(reason: string): void
}) {
  const { t } = useTranslation()
  const [reason, setReason] = useState('')
  const { message, fields } = useApiErrors(error)
  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (reason.trim()) onConfirm(reason.trim())
  }
  return (
    <Modal opened={opened} onClose={onClose} title={title} centered>
      <form onSubmit={submit} data-testid="reason-modal">
        <Stack>
          <Text size="sm" c="dimmed">{hint}</Text>
          <Textarea label={t('admin.property.reason')} value={reason} onChange={(e) => setReason(e.currentTarget.value)} autosize
            minRows={2} maxLength={500} required data-autofocus error={fields.reason} />
          {(message || Object.keys(fields).some((f) => f !== 'reason')) && (
            <Alert color="red">{message ?? Object.entries(fields).filter(([f]) => f !== 'reason').map(([, v]) => v).join('; ')}</Alert>
          )}
          <Group justify="flex-end">
            <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
            <Button type="submit" color={color} loading={busy} disabled={!reason.trim()}>{action}</Button>
          </Group>
        </Stack>
      </form>
    </Modal>
  )
}
