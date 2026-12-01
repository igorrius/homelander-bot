import { Alert, Button, Group, Modal, Stack, Switch, Text, TextInput } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useSaveRecord, type Owner, type PowerOfAttorney, type PropertyDocument } from '../../../api/property'
import { useApiErrors } from '../../../lib/errors'
import { DocumentChecks } from './OwnershipModal'
import { OwnerSelect, UserSelect } from './Pickers'

/**
 * Records a power of attorney from an owner of the premise (or changes one). Changing the owner, the
 * representative, the scope or the start of a checked one sends it back to checking.
 */
export function PoaModal({ opened, onClose, premiseId, poa, owners, documents }: {
  opened: boolean
  onClose(): void
  premiseId: number
  poa?: PowerOfAttorney
  /** The owners of the premise: a power of attorney comes from one of them. */
  owners: Owner[]
  documents: PropertyDocument[]
}) {
  const { t } = useTranslation()
  const save = useSaveRecord<PowerOfAttorney>('poa')
  const [ownerId, setOwnerId] = useState<number | null>(poa?.ownerId ?? (owners.length === 1 ? owners[0].id : null))
  const [isUser, setIsUser] = useState(poa ? poa.repUserId !== null : false)
  const [repUserId, setRepUserId] = useState<number | null>(poa?.repUserId ?? null)
  const [repName, setRepName] = useState(poa?.repName ?? '')
  const [scope, setScope] = useState(poa?.scope ?? '')
  const [from, setFrom] = useState(poa?.validFrom ?? '')
  const [to, setTo] = useState(poa?.validTo ?? '')
  const [docs, setDocs] = useState<number[]>([])
  const { message, fields } = useApiErrors(save.error)
  const repMissing = isUser ? repUserId === null : !repName.trim()
  const blocked = ownerId === null || repMissing || !scope.trim() || !from || (to !== '' && to < from)
  const changesAssertion = poa && poa.state !== 'pending' && (ownerId !== poa.ownerId || scope.trim() !== poa.scope || from !== poa.validFrom ||
    (isUser ? repUserId !== poa.repUserId : repName.trim() !== poa.repName || poa.repUserId !== null))
  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (blocked) return
    const body = {
      ownerId: ownerId!, scope: scope.trim(), validFrom: from, validTo: to === '' ? null : to,
      ...(isUser ? { repUserId: repUserId! } : { repName: repName.trim() }),
      ...(poa ? { id: poa.id } : { premiseId, documentIds: docs }),
    }
    save.mutate(body, {
      onSuccess: () => {
        notifications.show({ message: t('admin.property.saved'), color: 'green' })
        onClose()
      },
    })
  }
  return (
    <Modal opened={opened} onClose={onClose} title={poa ? t('admin.property.edit') : t('admin.property.addPoa')} centered size="lg">
      <form onSubmit={submit} data-testid="poa-modal">
        <Stack>
          <OwnerSelect label={t('admin.property.owner')} value={ownerId} onChange={setOwnerId} limitTo={owners} error={fields.ownerId} />
          <Switch label={t('admin.property.repIsUser')} checked={isUser} onChange={(e) => setIsUser(e.currentTarget.checked)} />
          {isUser ? (
            <UserSelect label={t('admin.property.rep')} value={repUserId} onChange={setRepUserId}
              current={poa?.repUserId ? { id: poa.repUserId, name: poa.repUserName } : null} />
          ) : (
            <TextInput label={t('admin.property.repName')} description={t('admin.property.repNameHint')} required maxLength={200}
              value={repName} onChange={(e) => setRepName(e.currentTarget.value)} error={fields.rep ?? fields.repName} />
          )}
          <TextInput label={t('admin.property.scope')} placeholder={t('admin.property.scopePlaceholder')} required maxLength={500}
            value={scope} onChange={(e) => setScope(e.currentTarget.value)} error={fields.scope} />
          <Group gap="md" align="flex-start" grow preventGrowOverflow={false} wrap="wrap">
            <TextInput type="date" label={t('admin.property.from')} required value={from} onChange={(e) => setFrom(e.currentTarget.value)}
              error={fields.validFrom} miw={170} />
            <TextInput type="date" label={t('admin.property.poaTo')} description={t('admin.property.poaToHint')} value={to} min={from || undefined}
              onChange={(e) => setTo(e.currentTarget.value)} error={fields.validTo} miw={170} />
          </Group>
          {!poa && <DocumentChecks documents={documents} value={docs} onChange={setDocs} />}
          {changesAssertion && <Alert color="yellow" p="xs"><Text size="sm">{t('admin.property.resetWarning')}</Text></Alert>}
          {(message || fields.documentIds) && <Alert color="red">{message ?? fields.documentIds}</Alert>}
          <Group justify="flex-end">
            <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
            <Button type="submit" loading={save.isPending} disabled={blocked}>{t('common.save')}</Button>
          </Group>
        </Stack>
      </form>
    </Modal>
  )
}
