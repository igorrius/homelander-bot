import { Alert, Button, Checkbox, Group, Modal, SegmentedControl, Stack, Text, TextInput, Textarea } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { DayInput } from '../../../components/DayInput'
import { ShareInput } from '../../../components/ShareInput'
import { useSaveRecord, type Owner, type OwnerKind, type Ownership, type PropertyDocument } from '../../../api/property'
import { useMe } from '../../../api/public'
import { useOwnershipFields } from '../../../api/fields'
import { useApiErrors } from '../../../lib/errors'
import { useLocalized } from '../../../lib/localized'
import { takenText } from './takenText'
import { AdminAttestation } from './Attestation'
import { othersPapers, useAdminAttestation } from './adminAttestation'
import { formatSize } from '../../../lib/format'
import { OwnerSelect } from './Pickers'

/** The documents of the premise to tick (live ones only). */
export function DocumentChecks({ documents, value, onChange }: { documents: PropertyDocument[]; value: number[]; onChange(v: number[]): void }) {
  const { t } = useTranslation()
  const live = documents.filter((d) => !d.deleted)
  if (live.length === 0) return <Text size="sm" c="dimmed">{t('admin.property.noDocumentsToLink')}</Text>
  return (
    <Checkbox.Group label={t('admin.property.linkDocuments')} value={value.map(String)} onChange={(v) => onChange(v.map(Number))}>
      <Stack gap={6} mt={4}>
        {live.map((d) => (
          <Checkbox key={d.id} value={String(d.id)}
            label={<Text size="sm" style={{ overflowWrap: 'anywhere' }}>{`${t(`admin.property.documentKind.${d.kind}`)} · ${d.fileName} · ${formatSize(d.size)}`}</Text>} />
        ))}
      </Stack>
    </Checkbox.Group>
  )
}

/**
 * Records a share of a premise (or changes one). A new record starts "to check"; changing the owner, share
 * or start of a checked record sends it back to checking, which the dialog says before saving.
 */
export function OwnershipModal({ opened, onClose, premiseId, ownership, owners, documents }: {
  opened: boolean
  onClose(): void
  premiseId: number
  /** The record to change; none to add one. */
  ownership?: Ownership
  /** The premise's known owners, listed first. */
  owners: Owner[]
  documents: PropertyDocument[]
}) {
  const { t } = useTranslation()
  const save = useSaveRecord<Ownership>('ownership')
  const [mode, setMode] = useState<'existing' | 'new'>(ownership ? 'existing' : 'new')
  const [ownerId, setOwnerId] = useState<number | null>(ownership?.ownerId ?? null)
  const [kind, setKind] = useState<OwnerKind>('person')
  const [name, setName] = useState('')
  const [notes, setNotes] = useState('')
  const [num, setNum] = useState<number | string>(ownership?.shareNum ?? 1)
  const [den, setDen] = useState<number | string>(ownership?.shareDen ?? 1)
  const [from, setFrom] = useState(ownership?.validFrom ?? '')
  const [docs, setDocs] = useState<number[]>([])
  const [tried, setTried] = useState(false)
  const me = useMe().data?.id
  const person = mode === 'existing' ? owners.find((o) => o.id === ownerId)?.userId : null
  const attest = useAdminAttestation(opened && !ownership,
    docs.some((id) => othersPapers('ownership', person, documents.find((d) => d.id === id)?.uploadedBy?.id, me)), save.error)
  const { message, fields } = useApiErrors(save.error)
  const defs = useOwnershipFields()
  const label = useLocalized()
  const taken = takenText(t, save.error, defs, label)
  const shareBad = num === '' || den === '' || Number(num) < 1 || Number(num) > Number(den)
  const changesAssertion = ownership && ownership.state !== 'pending' &&
    (ownerId !== ownership.ownerId || Number(num) !== ownership.shareNum || Number(den) !== ownership.shareDen || from !== ownership.validFrom)
  const blocked = shareBad || !from || (mode === 'existing' ? ownerId === null : !name.trim())
  const submit = (e: FormEvent) => {
    e.preventDefault()
    setTried(true)
    if (blocked || attest.missing) return
    const body = {
      shareNum: Number(num), shareDen: Number(den), validFrom: from,
      ...(mode === 'existing' ? { ownerId: ownerId! } : { newOwner: { kind, name: name.trim(), notes: notes.trim() } }),
      ...(ownership ? { id: ownership.id } : { premiseId, documentIds: docs, attestationDocumentId: attest.documentId }),
    }
    save.mutate(body, {
      onSuccess: () => {
        notifications.show({ message: t('admin.property.saved'), color: 'green' })
        onClose()
      },
    })
  }
  const ownerError = fields.ownerId ?? fields.name
  return (
    <Modal opened={opened} onClose={onClose} title={ownership ? t('admin.property.edit') : t('admin.property.addOwner')} centered size="lg">
      <form onSubmit={submit} data-testid="ownership-modal">
        <Stack>
          {!ownership && (
            <SegmentedControl fullWidth value={mode} onChange={(v) => setMode(v as 'existing' | 'new')}
              data={[{ value: 'new', label: t('admin.property.ownerNew') }, { value: 'existing', label: t('admin.property.ownerExisting') }]} />
          )}
          {mode === 'existing' ? (
            <OwnerSelect label={t('admin.property.owner')} value={ownerId} onChange={setOwnerId} known={owners} error={ownerError} />
          ) : (
            <>
              <SegmentedControl value={kind} onChange={(v) => setKind(v as OwnerKind)}
                data={[{ value: 'person', label: t('admin.property.ownerKind.person') }, { value: 'organisation', label: t('admin.property.ownerKind.organisation') }]} />
              <TextInput label={t('admin.property.ownerName')} required maxLength={200} value={name} onChange={(e) => setName(e.currentTarget.value)}
                placeholder={kind === 'person' ? t('admin.property.ownerNamePerson') : t('admin.property.ownerNameOrganisation')} error={ownerError} />
              <Textarea label={t('admin.property.notes')} description={t('admin.property.notesHint')} value={notes} maxLength={1000}
                onChange={(e) => setNotes(e.currentTarget.value)} autosize minRows={1} />
            </>
          )}
          <Group gap="md" align="flex-start" wrap="wrap">
            <ShareInput num={num} den={den} onNum={setNum} onDen={setDen} error={fields.share} />
            <DayInput label={t('admin.property.from')} required value={from} miw={170} onChange={setFrom} error={fields.validFrom} />
          </Group>
          {!ownership && <DocumentChecks documents={documents} value={docs} onChange={setDocs} />}
          <AdminAttestation state={attest} error={save.error} tried={tried} />
          {changesAssertion && <Alert color="yellow" p="xs"><Text size="sm">{t('admin.property.resetWarning')}</Text></Alert>}
          {(taken || message || fields.documentIds) && <Alert color="red">{taken ?? message ?? fields.documentIds}</Alert>}
          <Group justify="flex-end">
            <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
            <Button type="submit" loading={save.isPending} disabled={blocked}>{t('common.save')}</Button>
          </Group>
        </Stack>
      </form>
    </Modal>
  )
}
