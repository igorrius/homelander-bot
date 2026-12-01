import { Alert, Button, Group, Modal, Stack, Text } from '@mantine/core'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { DayInput } from '../../../components/DayInput'
import { useSaveRecord, type Ownership, type PowerOfAttorney } from '../../../api/property'
import { useApiErrors } from '../../../lib/errors'

/**
 * Sets the end of a record: the day an ownership ended (a sale), or the last day of a power of attorney.
 * The record keeps its state; clearing the date reopens it.
 */
export function CloseModal({ opened, onClose, record, kind }: {
  opened: boolean
  onClose(): void
  record: Ownership | PowerOfAttorney
  kind: 'ownership' | 'poa'
}) {
  const { t } = useTranslation()
  const save = useSaveRecord(kind)
  const [to, setTo] = useState(record.validTo ?? '')
  const { message, fields } = useApiErrors(save.error)
  const submit = (e: FormEvent) => {
    e.preventDefault()
    save.mutate({ id: record.id, validTo: to === '' ? null : to }, { onSuccess: onClose })
  }
  return (
    <Modal opened={opened} onClose={onClose} title={t('admin.property.closeTitle')} centered>
      <form onSubmit={submit} data-testid="close-modal">
        <Stack>
          <Text size="sm" c="dimmed">{t('admin.property.closeHint')}</Text>
          <DayInput label={kind === 'ownership' ? t('admin.property.ownershipTo') : t('admin.property.poaTo')}
            description={kind === 'ownership' ? t('admin.property.ownershipToHint') : t('admin.property.poaToHint')}
            value={to} min={record.validFrom} onChange={setTo} error={fields.validTo} data-autofocus />
          {message && <Alert color="red">{message}</Alert>}
          <Group justify="flex-end">
            <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
            <Button type="submit" loading={save.isPending} disabled={to !== '' && to < record.validFrom}>{t('common.save')}</Button>
          </Group>
        </Stack>
      </form>
    </Modal>
  )
}
