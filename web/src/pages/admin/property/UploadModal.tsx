import { Alert, Button, Checkbox, FileInput, Group, Modal, Select, Stack, Text } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { IconUpload } from '@tabler/icons-react'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { ApiError } from '../../../api/client'
import { documentKinds, recordLabel, useSetDocumentLinks, useUploadDocument, type DocumentKind, type Owner, type Ownership, type PowerOfAttorney,
  type PropertyDocument } from '../../../api/property'
import { useMe } from '../../../api/public'
import { useApiErrors } from '../../../lib/errors'
import { AdminAttestation } from './Attestation'
import { othersPapers, useAdminAttestation } from './adminAttestation'

const maxSize = 10 * 1024 * 1024
const accept = 'application/pdf,image/jpeg,image/png,image/webp'

/** Checkboxes of the premise's ownerships and powers of attorney. */
function RecordChecks({ ownerships, poas, owners, o, p, onO, onP }: {
  ownerships: Ownership[]; poas: PowerOfAttorney[]; owners: Owner[]
  o: number[]; p: number[]; onO(v: number[]): void; onP(v: number[]): void
}) {
  const { t } = useTranslation()
  if (ownerships.length + poas.length === 0) return null
  return (
    <Stack gap={6}>
      <Text size="sm" fw={500}>{t('admin.property.linkTo')}</Text>
      {ownerships.length > 0 && (
        <Checkbox.Group value={o.map(String)} onChange={(v) => onO(v.map(Number))} aria-label={t('admin.property.ownersSection')}>
          <Stack gap={6}>
            {ownerships.map((r) => <Checkbox key={r.id} value={String(r.id)} label={recordLabel(r, owners)} />)}
          </Stack>
        </Checkbox.Group>
      )}
      {poas.length > 0 && (
        <Checkbox.Group value={p.map(String)} onChange={(v) => onP(v.map(Number))} aria-label={t('admin.property.poas')}>
          <Stack gap={6}>
            {poas.map((r) => <Checkbox key={r.id} value={String(r.id)} label={`${t('admin.property.kind.poa')}: ${recordLabel(r, owners)}`} />)}
          </Stack>
        </Checkbox.Group>
      )}
    </Stack>
  )
}

/** Whether the records o and p (of ownerships and poas) are someone else's for admin me, for papers given by uploader. */
function recordsOfOthers(o: number[], p: number[], ownerships: Ownership[], poas: PowerOfAttorney[], owners: Owner[],
  uploader: number | null | undefined, me: number | null | undefined): boolean {
  return o.some((id) => {
    const r = ownerships.find((x) => x.id === id)
    return othersPapers('ownership', owners.find((w) => w.id === r?.ownerId)?.userId, uploader, me)
  }) || p.some((id) => othersPapers('poa', poas.find((x) => x.id === id)?.repUserId, uploader, me))
}

/**
 * Uploads a scan of the premise (PDF, JPEG, PNG or WebP, up to 10 MB) and attaches it to records. Papers of
 * someone else (any but the admin's own ownership) need the admin's attestation.
 */
export function UploadModal({ opened, onClose, premiseId, ownerships, poas, owners, preset }: {
  opened: boolean
  onClose(): void
  premiseId: number
  ownerships: Ownership[]
  poas: PowerOfAttorney[]
  owners: Owner[]
  /** Records ticked from the start. */
  preset?: { ownershipIds?: number[]; poaIds?: number[] }
}) {
  const { t } = useTranslation()
  const upload = useUploadDocument(premiseId)
  const [file, setFile] = useState<File | null>(null)
  const [kind, setKind] = useState<DocumentKind>('extract')
  const [o, setO] = useState<number[]>(preset?.ownershipIds ?? [])
  const [p, setP] = useState<number[]>(preset?.poaIds ?? [])
  const me = useMe().data?.id
  const [tried, setTried] = useState(false)
  const attest = useAdminAttestation(opened, o.length + p.length === 0 || recordsOfOthers(o, p, ownerships, poas, owners, me, me), upload.error)
  const { message, fields } = useApiErrors(upload.error)
  const tooBig = file !== null && file.size > maxSize
  const serverFile = upload.error instanceof ApiError ? upload.error.fields.file : undefined
  const fileError = tooBig || serverFile === 'size' ? t('admin.property.fileSize') : serverFile === 'type' ? t('admin.property.fileType') : undefined
  const submit = (e: FormEvent) => {
    e.preventDefault()
    setTried(true)
    if (!file || tooBig || attest.missing) return
    upload.mutate({ file, kind, ownershipIds: o, poaIds: p, attestationDocumentId: attest.documentId }, {
      onSuccess: () => {
        notifications.show({ message: t('admin.property.saved'), color: 'green' })
        onClose()
      },
    })
  }
  const otherError = message ?? Object.entries(fields).filter(([f]) => f !== 'file' && f !== 'attestation').map(([, v]) => v)[0]
  return (
    <Modal opened={opened} onClose={onClose} title={t('admin.property.uploadTitle')} centered>
      <form onSubmit={submit} data-testid="upload-modal">
        <Stack>
          <FileInput label={t('admin.property.file')} description={t('admin.property.fileHint')} accept={accept} required clearable
            value={file} onChange={setFile} leftSection={<IconUpload size={16} />} error={fileError} />
          <Select label={t('admin.property.documentKindLabel')} allowDeselect={false} value={kind} onChange={(v) => setKind((v as DocumentKind) ?? 'other')}
            data={documentKinds.map((k) => ({ value: k, label: t(`admin.property.documentKind.${k}`) }))} comboboxProps={{ withinPortal: true }} />
          <RecordChecks ownerships={ownerships} poas={poas} owners={owners} o={o} p={p} onO={setO} onP={setP} />
          <AdminAttestation state={attest} error={upload.error} tried={tried} />
          {otherError && <Alert color="red">{otherError}</Alert>}
          <Group justify="flex-end">
            <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
            <Button type="submit" loading={upload.isPending} disabled={!file || tooBig}>{t('admin.property.upload')}</Button>
          </Group>
        </Stack>
      </form>
    </Modal>
  )
}

/** Changes which records a document backs. Detaching the only document of a verified record is refused. */
export function LinksModal({ opened, onClose, document: d, ownerships, poas, owners }: {
  opened: boolean
  onClose(): void
  document: PropertyDocument
  ownerships: Ownership[]
  poas: PowerOfAttorney[]
  owners: Owner[]
}) {
  const { t } = useTranslation()
  const links = useSetDocumentLinks()
  const [o, setO] = useState<number[]>(d.ownershipIds)
  const [p, setP] = useState<number[]>(d.poaIds)
  const [tried, setTried] = useState(false)
  const me = useMe().data?.id
  // Only newly attached records count: the papers were handed over for the others already.
  const addO = o.filter((id) => !d.ownershipIds.includes(id))
  const addP = p.filter((id) => !d.poaIds.includes(id))
  const attest = useAdminAttestation(opened, recordsOfOthers(addO, addP, ownerships, poas, owners, d.uploadedBy?.id, me), links.error)
  const { message, fields } = useApiErrors(links.error)
  const submit = (e: FormEvent) => {
    e.preventDefault()
    setTried(true)
    if (attest.missing) return
    links.mutate({ id: d.id, ownershipIds: o, poaIds: p, attestationDocumentId: attest.documentId }, { onSuccess: onClose })
  }
  const error = message ?? Object.entries(fields).filter(([f]) => f !== 'attestation').map(([, v]) => v)[0]
  return (
    <Modal opened={opened} onClose={onClose} title={t('admin.property.attach')} centered>
      <form onSubmit={submit} data-testid="links-modal">
        <Stack>
          <Text size="sm" style={{ overflowWrap: 'anywhere' }}>{`${t(`admin.property.documentKind.${d.kind}`)} · ${d.fileName}`}</Text>
          <RecordChecks ownerships={ownerships} poas={poas} owners={owners} o={o} p={p} onO={setO} onP={setP} />
          <AdminAttestation state={attest} error={links.error} tried={tried} />
          {error && <Alert color="red">{error}</Alert>}
          <Group justify="flex-end">
            <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
            <Button type="submit" loading={links.isPending}>{t('common.save')}</Button>
          </Group>
        </Stack>
      </form>
    </Modal>
  )
}
