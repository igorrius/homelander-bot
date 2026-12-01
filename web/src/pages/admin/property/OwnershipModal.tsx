import { Alert, Button, Checkbox, Group, Modal, NumberInput, SegmentedControl, Stack, Text, TextInput, Textarea } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useSaveRecord, type Owner, type OwnerKind, type Ownership, type PropertyDocument } from '../../../api/property'
import { useApiErrors } from '../../../lib/errors'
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

/** Two whole numbers, "num / den", with the share's limits. */
export function ShareInput({ num, den, onNum, onDen, error }: { num: number | string; den: number | string; onNum(v: number | string): void; onDen(v: number | string): void; error?: string }) {
  const { t } = useTranslation()
  return (
    <div>
      <Text size="sm" fw={500} mb={4}>{t('admin.property.share')}</Text>
      <Group gap="xs" wrap="nowrap" align="center">
        <NumberInput aria-label={`${t('admin.property.share')} 1`} value={num} onChange={onNum} min={1} max={10000} allowDecimal={false}
          allowNegative={false} hideControls w={90} error={!!error} />
        <Text size="lg" c="dimmed">/</Text>
        <NumberInput aria-label={`${t('admin.property.share')} 2`} value={den} onChange={onDen} min={1} max={10000} allowDecimal={false}
          allowNegative={false} hideControls w={90} error={!!error} />
      </Group>
      {error && <Text size="xs" c="red" mt={4}>{error}</Text>}
    </div>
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
  const { message, fields } = useApiErrors(save.error)
  const shareBad = num === '' || den === '' || Number(num) < 1 || Number(num) > Number(den)
  const changesAssertion = ownership && ownership.state !== 'pending' &&
    (ownerId !== ownership.ownerId || Number(num) !== ownership.shareNum || Number(den) !== ownership.shareDen || from !== ownership.validFrom)
  const blocked = shareBad || !from || (mode === 'existing' ? ownerId === null : !name.trim())
  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (blocked) return
    const body = {
      shareNum: Number(num), shareDen: Number(den), validFrom: from,
      ...(mode === 'existing' ? { ownerId: ownerId! } : { newOwner: { kind, name: name.trim(), notes: notes.trim() } }),
      ...(ownership ? { id: ownership.id } : { premiseId, documentIds: docs }),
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
            <TextInput type="date" label={t('admin.property.from')} required value={from} miw={170}
              onChange={(e) => setFrom(e.currentTarget.value)} error={fields.validFrom} />
          </Group>
          {!ownership && <DocumentChecks documents={documents} value={docs} onChange={setDocs} />}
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
