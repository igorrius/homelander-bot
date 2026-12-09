import { Alert, Button, Group, Radio, Stack, Textarea, TextInput } from '@mantine/core'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { callReasons, useCallOwner, type CallReason } from '../../api/vehicles'
import { useApiErrors } from '../../lib/errors'

/** "Call the owner": the plate, why, and a note; onDone after the call went out. */
export function CallOwnerForm({ onDone }: { onDone(): void }) {
  const { t } = useTranslation()
  const call = useCallOwner()
  const [plate, setPlate] = useState('')
  const [reason, setReason] = useState<CallReason>('blocking')
  const [note, setNote] = useState('')
  const { message, fields } = useApiErrors(call.error)
  const refused = call.error?.fields.plate
  const plateError = refused === 'not_registered' || refused === 'own_car' ? t(`vehicles.call.${refused}`) : fields.plate
  const submit = (e: FormEvent) => {
    e.preventDefault()
    call.mutate({ plate: plate.trim(), reason, note: note.trim() }, { onSuccess: onDone })
  }
  return (
    <form onSubmit={submit}>
      <Stack>
        <TextInput label={t('vehicles.plate')} description={t('vehicles.plateHint')} value={plate} required data-autofocus
          maxLength={32} onChange={(e) => setPlate(e.currentTarget.value)} error={plateError} data-testid="call-plate" />
        <Radio.Group label={t('vehicles.call.reason')} value={reason} onChange={(v) => setReason(v as CallReason)} error={fields.reason}>
          <Stack gap={6} mt={6}>
            {callReasons.map((r) => <Radio key={r} value={r} label={t(`vehicles.call.reasons.${r}`)} data-testid={`call-reason-${r}`} />)}
          </Stack>
        </Radio.Group>
        <Textarea label={t('vehicles.call.note')} description={t('vehicles.call.noteHint')} value={note} maxLength={200} autosize minRows={2}
          required={reason === 'other'} onChange={(e) => setNote(e.currentTarget.value)} error={fields.note} data-testid="call-note" />
        <Alert color="gray" p="xs">{t('vehicles.call.notAnonymous')}</Alert>
        {message && <Alert color="red">{message}</Alert>}
        <Group justify="flex-end">
          <Button type="submit" loading={call.isPending} data-testid="call-submit">{t('vehicles.call.send')}</Button>
        </Group>
      </Stack>
    </form>
  )
}
