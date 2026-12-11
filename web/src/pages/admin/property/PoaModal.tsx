import { Alert, Button, Group, Modal, SegmentedControl, Stack, Switch, Text, TextInput } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { DayInput } from '../../../components/DayInput'
import { useSaveRecord, type Owner, type PowerOfAttorney, type PropertyDocument } from '../../../api/property'
import { useMe } from '../../../api/public'
import { useApiErrors } from '../../../lib/errors'
import { AdminAttestation } from './Attestation'
import { othersPapers, useAdminAttestation } from './adminAttestation'
import { DocumentChecks } from './OwnershipModal'
import { OwnerSelect, UserSelect } from './Pickers'

/**
 * Records a power of attorney (or changes one). Its grantor is an owner party on record, or just the name from the
 * paper: the owner needs no ownership record and no account. Changing the owner, the representative, the scope or
 * the start of a checked one sends it back to checking.
 */
export function PoaModal({ opened, onClose, premiseId, poa, owners, documents }: {
  opened: boolean
  onClose(): void
  premiseId: number
  poa?: PowerOfAttorney
  /** The owner parties on the premise's records, to pick the grantor from. */
  owners: Owner[]
  documents: PropertyDocument[]
}) {
  const { t } = useTranslation()
  const save = useSaveRecord<PowerOfAttorney>('poa')
  const [ownerId, setOwnerId] = useState<number | null>(poa?.ownerId ?? (owners.length === 1 ? owners[0].id : null))
  // A new one names its grantor when nobody is on record (or the admin chooses to); a saved one keeps its party.
  const [named, setNamed] = useState(!poa && owners.length === 0)
  const [grantor, setGrantor] = useState('')
  const [isUser, setIsUser] = useState(poa ? poa.repUserId !== null : false)
  const [repUserId, setRepUserId] = useState<number | null>(poa?.repUserId ?? null)
  const [repName, setRepName] = useState(poa?.repName ?? '')
  const [scope, setScope] = useState(poa?.scope ?? '')
  const [from, setFrom] = useState(poa?.validFrom ?? '')
  const [to, setTo] = useState(poa?.validTo ?? '')
  const [docs, setDocs] = useState<number[]>([])
  const [tried, setTried] = useState(false)
  const me = useMe().data?.id
  const attest = useAdminAttestation(opened && !poa,
    docs.some((id) => othersPapers('poa', isUser ? repUserId : null, documents.find((d) => d.id === id)?.uploadedBy?.id, me)), save.error)
  const { message, fields } = useApiErrors(save.error)
  const repMissing = isUser ? repUserId === null : !repName.trim()
  const grantorMissing = named ? !grantor.trim() : ownerId === null
  const blocked = grantorMissing || repMissing || !scope.trim() || !from || (to !== '' && to < from)
  const changesAssertion = poa && poa.state !== 'pending' && (ownerId !== poa.ownerId || scope.trim() !== poa.scope || from !== poa.validFrom ||
    (isUser ? repUserId !== poa.repUserId : repName.trim() !== poa.repName || poa.repUserId !== null))
  const submit = (e: FormEvent) => {
    e.preventDefault()
    setTried(true)
    if (blocked || attest.missing) return
    const body = {
      ...(named ? { grantor: grantor.trim() } : { ownerId: ownerId! }), scope: scope.trim(), validFrom: from, validTo: to === '' ? null : to,
      ...(isUser ? { repUserId: repUserId! } : { repName: repName.trim() }),
      ...(poa ? { id: poa.id } : { premiseId, documentIds: docs, attestationDocumentId: attest.documentId }),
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
          {!poa && owners.length > 0 && (
            <SegmentedControl fullWidth value={named ? 'name' : 'record'} onChange={(v) => setNamed(v === 'name')} data-testid="grantor-mode"
              data={[{ value: 'record', label: t('admin.property.grantorFromRegister') }, { value: 'name', label: t('admin.property.grantorByName') }]} />
          )}
          {named ? (
            <TextInput label={t('admin.property.grantor')} description={t('admin.property.grantorHint')} required maxLength={200}
              value={grantor} onChange={(e) => setGrantor(e.currentTarget.value)} error={fields.grantor} data-testid="poa-grantor" />
          ) : (
            <OwnerSelect label={t('admin.property.owner')} value={ownerId} onChange={setOwnerId} limitTo={owners} error={fields.ownerId} />
          )}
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
            <DayInput label={t('admin.property.from')} required value={from} onChange={setFrom} error={fields.validFrom} miw={170} />
            <DayInput label={t('admin.property.poaTo')} description={t('admin.property.poaToHint')} value={to} min={from || undefined}
              onChange={setTo} error={fields.validTo} miw={170} />
          </Group>
          {!poa && <DocumentChecks documents={documents} value={docs} onChange={setDocs} />}
          <AdminAttestation state={attest} error={save.error} tried={tried} />
          <Text size="xs" c="dimmed">{t('admin.property.poaRightsHint')}</Text>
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
