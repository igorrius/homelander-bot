import { Alert, Button, Group, Modal, SegmentedControl, Stack, TextInput, Textarea } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'
import { useCreateOwner, useUpdateOwner, type Owner, type OwnerKind } from '../../../api/property'
import { useApiErrors } from '../../../lib/errors'

/**
 * Changes an owner party's kind, name and notes (their records keep their state), or, with no owner, creates one —
 * someone who owns a premise but is not a user — and opens their card.
 */
export function OwnerModal({ owner, onClose }: { owner?: Owner; onClose(): void }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const update = useUpdateOwner()
  const create = useCreateOwner()
  const [kind, setKind] = useState<OwnerKind>(owner?.kind ?? 'person')
  const [name, setName] = useState(owner?.name ?? '')
  const [notes, setNotes] = useState(owner?.notes ?? '')
  const pending = owner ? update : create
  const { message, fields } = useApiErrors(pending.error)
  const submit = (e: FormEvent) => {
    e.preventDefault()
    const body = { kind, name: name.trim(), notes: notes.trim() }
    if (owner) {
      update.mutate({ id: owner.id, ...body }, { onSuccess: onClose })
      return
    }
    create.mutate(body, {
      onSuccess: (card) => {
        notifications.show({ message: t('admin.property.ownerCreated'), color: 'green' })
        onClose()
        navigate(`/admin/property/owners/${card.owner.id}`)
      },
    })
  }
  return (
    <Modal opened onClose={onClose} title={owner ? t('admin.property.edit') : t('admin.property.ownerNew')} centered>
      <form onSubmit={submit} data-testid="owner-modal">
        <Stack>
          <SegmentedControl value={kind} onChange={(v) => setKind(v as OwnerKind)}
            data={[{ value: 'person', label: t('admin.property.ownerKind.person') }, { value: 'organisation', label: t('admin.property.ownerKind.organisation') }]} />
          <TextInput label={t('admin.property.ownerName')} description={t(kind === 'person' ? 'admin.property.ownerNamePerson' : 'admin.property.ownerNameOrganisation')}
            required maxLength={200} value={name} onChange={(e) => setName(e.currentTarget.value)} error={fields.name} data-autofocus />
          <Textarea label={t('admin.property.notes')} description={t('admin.property.notesHint')} maxLength={1000} autosize minRows={2}
            value={notes} onChange={(e) => setNotes(e.currentTarget.value)} error={fields.notes} />
          {message && <Alert color="red">{message}</Alert>}
          <Group justify="flex-end">
            <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
            <Button type="submit" loading={pending.isPending} disabled={!name.trim()}>{owner ? t('common.save') : t('common.add')}</Button>
          </Group>
        </Stack>
      </form>
    </Modal>
  )
}
