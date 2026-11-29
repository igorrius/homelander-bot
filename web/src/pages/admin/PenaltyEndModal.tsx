import { Alert, Button, Group, Modal, Stack, Text, TextInput } from '@mantine/core'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useChangePenaltyEnd, usePenaltySettings } from '../../api/penalties'
import { errorText } from '../../lib/errors'
import { validDuration } from '../../lib/durations'
import { DurationPicker } from './DurationPicker'

/** Gives an active penalty a new end, counted from now. */
export function PenaltyEndModal({ id, opened, onClose }: { id: number; opened: boolean; onClose: () => void }) {
  const { t } = useTranslation()
  const settings = usePenaltySettings()
  const change = useChangePenaltyEnd()
  const [duration, setDuration] = useState('')
  const [reason, setReason] = useState('')
  const ok = duration === 'forever' || validDuration(duration)
  const close = () => {
    change.reset()
    setDuration('')
    setReason('')
    onClose()
  }
  return (
    <Modal opened={opened} onClose={close} title={t('admin.penalties.end.title')} centered>
      <Stack>
        <Text size="sm" c="dimmed">{t('admin.penalties.end.hint')}</Text>
        <DurationPicker label={t('admin.penalties.end.duration')} quick={settings.data?.quickDurations ?? ['1h', '1d', '7d']}
          value={duration} onChange={setDuration} />
        <TextInput label={t('admin.penalties.end.reason')} description={t('admin.penalties.end.reasonHint')} value={reason}
          onChange={(e) => setReason(e.currentTarget.value)} maxLength={300} />
        {change.isError && <Alert color="red" p="xs">{errorText(t, change.error)}</Alert>}
        <Group justify="flex-end" gap="sm">
          <Button variant="default" onClick={close}>{t('admin.penalties.end.cancel')}</Button>
          <Button disabled={!ok} loading={change.isPending}
            onClick={() => change.mutate({ id, duration, reason: reason.trim() }, { onSuccess: close })}>
            {t('admin.penalties.end.save')}
          </Button>
        </Group>
      </Stack>
    </Modal>
  )
}
