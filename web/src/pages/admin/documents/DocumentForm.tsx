import { Alert, Autocomplete, Button, Card, FileButton, Group, Input, Modal, SegmentedControl, SimpleGrid, Stack, Text, Textarea, TextInput } from '@mantine/core'
import { IconAlertTriangle, IconUpload } from '@tabler/icons-react'
import { useMutation } from '@tanstack/react-query'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { ApiError } from '../../../api/client'
import { maxDocumentSize, uploadDocumentFile, useSaveDocument, type AdminDocument, type DocumentInput, type DocumentSection, type UploadedDocument } from '../../../api/documents'
import { visibilities, type Visibility } from '../../../api/types'
import { DayInput } from '../../../components/DayInput'
import { DocumentIcon } from '../../../components/documents/DocumentIcon'
import { errorText, fieldErrors } from '../../../lib/errors'
import { formatSize } from '../../../lib/format'

const accept = '.pdf,.jpg,.jpeg,.png,.webp,.docx,.xlsx'

/** "budget_2027.pdf" → "budget 2027": a name to start from. */
const nameOf = (file: string) => file.replace(/\.[^.]+$/, '').replace(/_+/g, ' ').trim()

/** Adds a document, or changes one: its file or link, name, section, date and who sees it. */
export function DocumentForm({ doc, sections, onClose }: { doc?: AdminDocument; sections: DocumentSection[]; onClose(): void }) {
  const { t } = useTranslation()
  const now = doc?.editions.find((e) => e.current)
  const oldUrl = now?.kind === 'link' ? now.open : ''
  const oldSection = sections.find((s) => s.id === doc?.sectionId)?.name ?? ''
  const [source, setSource] = useState<'file' | 'url'>(oldUrl ? 'url' : 'file')
  const [file, setFile] = useState<UploadedDocument | null>(null)
  const [tooBig, setTooBig] = useState(false)
  const [url, setUrl] = useState(oldUrl)
  const [title, setTitle] = useState(doc?.title ?? '')
  const [section, setSection] = useState(oldSection)
  const [description, setDescription] = useState(doc?.description ?? '')
  const [date, setDate] = useState(doc?.date ?? '')
  const [badDate, setBadDate] = useState(false)
  const [who, setWho] = useState<Visibility>(doc?.visibility ?? 'residents')
  const whoId = useId()
  const save = useSaveDocument()
  const upload = useMutation<UploadedDocument, ApiError, File>({
    mutationFn: uploadDocumentFile,
    onSuccess: (f) => {
      setFile(f)
      setTitle((v) => v || nameOf(f.fileName))
    },
  })
  const pick = (f: File | null) => {
    if (!f) return
    save.reset()
    upload.reset()
    setTooBig(f.size > maxDocumentSize)
    if (f.size <= maxDocumentSize) upload.mutate(f)
  }

  const fields = fieldErrors(t, save.error)
  const fileReason = tooBig ? 'size' : (upload.error?.fields.file ?? save.error?.fields.file)
  const fileError = fileReason ? t(`admin.documents.fileError.${fileReason}`, { defaultValue: t('validation.invalid') }) : upload.error ? errorText(t, upload.error) : undefined
  const shown = file ?? (now && now.kind !== 'link' ? { fileName: now.fileName ?? '', size: now.size ?? 0, kind: now.kind } : null)

  const submit = () => {
    const input: DocumentInput = { title: title.trim(), section: section.trim(), description: description.trim(), date, visibility: who }
    if (source === 'file' && file) input.fileId = file.fileId
    if (source === 'url' && url.trim() !== oldUrl) input.url = url.trim()
    save.mutate({ id: doc?.id, input }, { onSuccess: onClose })
  }

  return (
    <Modal opened onClose={onClose} title={t(doc ? 'admin.documents.edit' : 'admin.documents.add')} size="lg">
      <form onSubmit={(e) => { e.preventDefault(); submit() }}>
        <Stack>
          <SegmentedControl fullWidth aria-label={t('admin.documents.form.source')} value={source} onChange={(v) => setSource(v as 'file' | 'url')}
            data={[{ value: 'file', label: t('admin.documents.form.file') }, { value: 'url', label: t('admin.documents.form.url') }]} />
          {source === 'file' ? (
            <Input.Wrapper label={t('admin.documents.form.file')} description={t('admin.documents.form.fileHint')} error={fileError} required={!doc}>
              <Card withBorder p="sm" my={4}>
                <Group wrap="nowrap" gap="sm" justify="space-between">
                  {shown && (
                    <Group wrap="nowrap" gap="sm" style={{ flex: 1, minWidth: 0 }}>
                      <DocumentIcon kind={shown.kind} />
                      <Stack gap={0} style={{ minWidth: 0 }}>
                        <Text size="sm" fw={500} truncate>{shown.fileName}</Text>
                        <Text size="xs" c="dimmed">{formatSize(shown.size)}</Text>
                      </Stack>
                    </Group>
                  )}
                  <FileButton accept={accept} onChange={pick} inputProps={{ 'aria-label': t('admin.documents.form.choose') }}>
                    {(props) => (
                      <Button {...props} size="xs" variant="default" leftSection={<IconUpload size={14} />} loading={upload.isPending} style={{ flexShrink: 0 }}>
                        {t(shown ? 'admin.documents.form.replace' : 'admin.documents.form.choose')}
                      </Button>
                    )}
                  </FileButton>
                </Group>
              </Card>
            </Input.Wrapper>
          ) : (
            <TextInput label={t('admin.documents.form.urlLabel')} description={t('admin.documents.form.urlHint')} type="url" inputMode="url" placeholder="https://"
              value={url} onChange={(e) => setUrl(e.currentTarget.value)} required error={fields.url ?? fileError} />
          )}
          {doc && <Text size="xs" c="dimmed">{t('admin.documents.form.replaceHint')}</Text>}
          <TextInput label={t('admin.documents.form.name')} value={title} onChange={(e) => setTitle(e.currentTarget.value)} required maxLength={200} error={fields.title} />
          <SimpleGrid cols={{ base: 1, xs: 2 }}>
            <Autocomplete label={t('admin.documents.form.section')} placeholder={t('admin.documents.form.sectionHint')} data={[...new Set(sections.map((s) => s.name))]}
              value={section} onChange={setSection} error={fields.section} />
            <DayInput label={t('admin.documents.form.date')} value={date} onChange={(v, bad) => { setDate(v); setBadDate(bad) }} error={fields.date} />
          </SimpleGrid>
          <Textarea label={t('admin.documents.form.about')} description={t('admin.documents.form.aboutHint')} autosize minRows={2} maxLength={1000}
            value={description} onChange={(e) => setDescription(e.currentTarget.value)} error={fields.description} />
          <Input.Wrapper label={t('admin.documents.form.who')} description={t(`admin.documents.form.whoText.${who}`)} labelProps={{ id: whoId }} error={fields.visibility}
            inputWrapperOrder={['label', 'input', 'description', 'error']}>
            <SegmentedControl fullWidth my={4} aria-labelledby={whoId} value={who} onChange={(v) => setWho(v as Visibility)}
              data={visibilities.map((v) => ({ value: v, label: t(`admin.data.visibility.${v}`) }))} />
          </Input.Wrapper>
          {who === 'public' && <Alert color="yellow" icon={<IconAlertTriangle size={18} />}>{t('admin.documents.form.publicWarning')}</Alert>}
          {save.error && Object.keys(fields).length === 0 && <Alert color="red">{errorText(t, save.error)}</Alert>}
          <Group justify="flex-end">
            <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
            <Button type="submit" loading={save.isPending} disabled={upload.isPending || badDate || (source === 'file' && !shown)}>{t(doc ? 'common.save' : 'common.add')}</Button>
          </Group>
        </Stack>
      </form>
    </Modal>
  )
}
