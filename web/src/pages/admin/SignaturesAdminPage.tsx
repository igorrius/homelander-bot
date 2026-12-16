import { Alert, Button, Card, FileInput, Loader, Modal, MultiSelect, Stack, Table, Text, Textarea, TextInput, Tooltip } from '@mantine/core'
import { useDebouncedValue } from '@mantine/hooks'
import { IconFileTypePdf, IconPlus, IconSignature } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'
import { useUsers } from '../../api/admin'
import { useCreateSignDoc, useSignDocs } from '../../api/signatures'
import { CountBadge } from '../../components/CountBadge'
import { EmptyState } from '../../components/EmptyState'
import { LabelMultiSelect } from '../../components/LabelPicker'
import { PageHeader } from '../../components/PageHeader'
import { PageLink } from '../../components/PageLink'
import { SignDocStateBadge } from '../../components/signatures/parts'
import { errorText, useApiErrors } from '../../lib/errors'
import { formatDateTime, fullName } from '../../lib/format'
import { ModuleGate } from './ModuleOff'

/** People picked by searching their name or phone; the chosen ones stay listed. */
export function PeopleMultiSelect({ value, onChange, label, description, error }: {
  value: { id: number; name: string }[]
  onChange(v: { id: number; name: string }[]): void
  label: string
  description?: string
  error?: string
}) {
  const { t } = useTranslation()
  const [search, setSearch] = useState('')
  const [q] = useDebouncedValue(search, 250)
  const users = useUsers({ q, pageSize: 10, status: 'active' })
  const found = (users.data?.items ?? []).map((u) => ({ id: u.id, name: fullName(u), phone: u.phone }))
  const data = [...value.map((v) => ({ value: String(v.id), label: v.name })),
    ...found.filter((u) => !value.some((v) => v.id === u.id)).map((u) => ({ value: String(u.id), label: `${u.name} · ${u.phone}` }))]
  return (
    <MultiSelect label={label} description={description} error={error} searchable hidePickedOptions data={data} searchValue={search}
      onSearchChange={setSearch} value={value.map((v) => String(v.id))} filter={({ options }) => options}
      placeholder={t('signatures.create.searchPeople')} nothingFoundMessage={t('signatures.create.noPeople')}
      onChange={(ids) => onChange(ids.map((id) => value.find((v) => String(v.id) === id)
        ?? { id: Number(id), name: found.find((u) => String(u.id) === id)?.name ?? id }))}
      comboboxProps={{ withinPortal: true }} data-testid="signers-people" />
  )
}

/** The form for a new document: the PDF, its title and note, and who must sign it. */
function CreateForm({ onDone, onCancel }: { onDone(id: number): void; onCancel(): void }) {
  const { t } = useTranslation()
  const create = useCreateSignDoc()
  const { message, fields: errors } = useApiErrors(create.error)
  const [title, setTitle] = useState('')
  const [note, setNote] = useState('')
  const [file, setFile] = useState<File | null>(null)
  const [people, setPeople] = useState<{ id: number; name: string }[]>([])
  const [labels, setLabels] = useState<number[]>([])
  const submit = () => {
    if (!file) return
    create.mutate({ title, note, file, userIds: people.map((p) => p.id), labelIds: labels }, { onSuccess: (v) => onDone(v.id) })
  }
  return (
    <Stack>
      <FileInput label={t('signatures.create.file')} description={t('signatures.create.fileHint')} accept="application/pdf"
        leftSection={<IconFileTypePdf size={16} />} value={file} onChange={setFile} required error={errors.file} clearable
        data-testid="sign-file" />
      <TextInput label={t('signatures.create.title')} value={title} onChange={(e) => setTitle(e.currentTarget.value)} required
        error={errors.title} maxLength={200} data-testid="sign-title" />
      <Textarea label={t('signatures.create.note')} description={t('signatures.create.noteHint')} value={note} autosize minRows={2}
        onChange={(e) => setNote(e.currentTarget.value)} error={errors.note} maxLength={2000} />
      <PeopleMultiSelect label={t('signatures.create.people')} value={people} onChange={setPeople} error={errors.userIds ?? errors.signers} />
      <LabelMultiSelect label={t('signatures.create.labels')} description={t('signatures.create.labelsHint')} value={labels}
        onChange={setLabels} error={errors.labelIds} />
      {message && <Alert color="red">{message}</Alert>}
      <Text size="sm" c="dimmed">{t('signatures.create.frozen')}</Text>
      <Button.Group>
        <Button onClick={submit} loading={create.isPending} disabled={!file || !title.trim() || (people.length === 0 && labels.length === 0)}
          data-testid="sign-create">{t('signatures.create.submit')}</Button>
        <Button variant="default" onClick={onCancel}>{t('common.cancel')}</Button>
      </Button.Group>
    </Stack>
  )
}

/** Documents for signature in the panel: the list, newest first, and the form for a new one. */
export function SignaturesAdminPage() {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const docs = useSignDocs()
  const [creating, setCreating] = useState(false)
  return (
    <Stack>
      <PageHeader icon={IconSignature} title={t('signatures.admin.title')} description={t('signatures.admin.description')}
        actions={<Button leftSection={<IconPlus size={16} />} onClick={() => setCreating(true)} data-testid="sign-new">{t('signatures.admin.new')}</Button>} />
      <ModuleGate code="signatures">
        {docs.isPending && <Loader />}
        {docs.isError && <Alert color="red">{errorText(t, docs.error)}</Alert>}
        {docs.data?.length === 0 && <EmptyState icon={IconSignature} title={t('signatures.admin.empty')} hint={t('signatures.admin.emptyHint')} />}
        {docs.data && docs.data.length > 0 && (
          <Card withBorder p={0}>
            <Table.ScrollContainer minWidth={640}>
              <Table striped highlightOnHover>
                <Table.Thead>
                  <Table.Tr>
                    <Table.Th>{t('signatures.admin.document')}</Table.Th>
                    <Table.Th>{t('signatures.admin.state')}</Table.Th>
                    <Table.Th>{t('signatures.admin.progress')}</Table.Th>
                    <Table.Th>{t('signatures.admin.created')}</Table.Th>
                  </Table.Tr>
                </Table.Thead>
                <Table.Tbody>
                  {docs.data.map((d) => (
                    <Table.Tr key={d.id} data-testid={`sign-doc-${d.id}`}>
                      <Table.Td>
                        <PageLink to={`/admin/signatures/${d.id}`} fw={500}>{d.title}</PageLink>
                        {d.confirm > 0 && <Tooltip label={t('signatures.admin.toConfirm', { count: d.confirm })}><CountBadge n={d.confirm} ml={6} color="orange" /></Tooltip>}
                      </Table.Td>
                      <Table.Td><SignDocStateBadge state={d.state} /></Table.Td>
                      <Table.Td><Text size="sm">{t('signatures.admin.signedOf', { signed: d.signed, total: d.signers })}</Text></Table.Td>
                      <Table.Td><Text size="sm" style={{ whiteSpace: 'nowrap' }}>{formatDateTime(d.createdAt, i18n.language)}</Text></Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
          </Card>
        )}
      </ModuleGate>
      <Modal opened={creating} onClose={() => setCreating(false)} title={t('signatures.create.heading')} size="lg">
        {creating && <CreateForm onCancel={() => setCreating(false)} onDone={(id) => { setCreating(false); void navigate(`/admin/signatures/${id}`) }} />}
      </Modal>
    </Stack>
  )
}
