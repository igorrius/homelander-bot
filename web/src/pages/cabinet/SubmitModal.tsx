import { ActionIcon, Alert, Button, FileButton, Group, Input, Modal, SegmentedControl, Select, Stack, Text, TextInput, Textarea } from '@mantine/core'
import { useMediaQuery } from '@mantine/hooks'
import { notifications } from '@mantine/notifications'
import { IconInfoCircle, IconPaperclip, IconPlus, IconX } from '@tabler/icons-react'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { ApiError } from '../../api/client'
import { useSubmitProperty, type SubmissionKind } from '../../api/myProperty'
import type { DocumentKind } from '../../api/property'
import { DayInput } from '../../components/DayInput'
import { ShareInput } from '../../components/ShareInput'
import { useApiErrors } from '../../lib/errors'
import { formatSize } from '../../lib/format'

const maxFiles = 5
const maxSize = 10 * 1024 * 1024
const accept = 'application/pdf,image/jpeg,image/png,image/webp'
const allowed = accept.split(',')
const ownerKinds: DocumentKind[] = ['extract', 'contract', 'inheritance', 'other']

/** Today as "YYYY-MM-DD" in the browser's time zone. */
function today(): string {
  const d = new Date()
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

/** The problem of one chosen file, or null. The server checks the bytes again. */
function fileProblem(f: File): 'type' | 'size' | null {
  if (f.size > maxSize) return 'size'
  if (f.type && !allowed.includes(f.type)) return 'type'
  return null
}

/**
 * A resident sends the papers of their premise: as an owner (share, since when, what document) or as the
 * representative in a power of attorney (from whom, what for, valid from / until), with 1–5 scans or photos.
 */
export function SubmitModal({ opened, onClose, premiseId, title }: { opened: boolean; onClose(): void; premiseId: number; title: string }) {
  const { t } = useTranslation()
  const phone = useMediaQuery('(max-width: 48em)')
  const submit = useSubmitProperty()
  const [kind, setKind] = useState<SubmissionKind>('ownership')
  const [num, setNum] = useState<number | string>(1)
  const [den, setDen] = useState<number | string>(1)
  const [since, setSince] = useState('')
  const [docKind, setDocKind] = useState<DocumentKind>('extract')
  const [grantor, setGrantor] = useState('')
  const [scope, setScope] = useState(() => t('cabinet.property.form.scopeDefault'))
  const [from, setFrom] = useState(today)
  const [to, setTo] = useState('')
  const [files, setFiles] = useState<File[]>([])
  const [tried, setTried] = useState(false)
  const { message, fields } = useApiErrors(submit.error)
  const serverFiles = submit.error instanceof ApiError ? submit.error.fields.files : undefined

  const addFiles = (picked: File[]) => setFiles((have) => [...have, ...picked].slice(0, maxFiles + 1))
  const shareBad = num === '' || den === '' || Number(num) < 1 || Number(num) > Number(den)
  const filesError = files.length === 0 ? (tried ? t('cabinet.property.form.noFiles') : undefined)
    : files.length > maxFiles ? t('cabinet.property.form.tooMany')
    : files.some((f) => fileProblem(f) === 'size') || serverFiles === 'size' ? t('cabinet.property.form.fileSize')
    : files.some((f) => fileProblem(f) === 'type') || serverFiles === 'type' ? t('cabinet.property.form.fileType')
    : serverFiles ? fields.files : undefined
  const filesBad = files.length === 0 || files.length > maxFiles || files.some((f) => fileProblem(f) !== null)
  const fieldsBad = kind === 'ownership' ? shareBad || !since : !grantor.trim() || !scope.trim() || !from

  const send = (e: FormEvent) => {
    e.preventDefault()
    setTried(true)
    if (filesBad || fieldsBad) return
    const body = kind === 'ownership'
      ? { premiseId, kind, shareNum: Number(num), shareDen: Number(den), validFrom: since, documentKind: docKind, files }
      : { premiseId, kind, grantor: grantor.trim(), scope: scope.trim(), validFrom: from, validTo: to || undefined, files }
    submit.mutate(body, {
      onSuccess: () => {
        notifications.show({ message: t('cabinet.property.form.sent'), color: 'green' })
        setFiles([])
        setTried(false)
        onClose()
      },
    })
  }
  const pendingError = fields.submission ?? fields.premiseId
  const otherError = message ?? pendingError
  return (
    <Modal opened={opened} onClose={onClose} fullScreen={phone} centered size="lg"
      title={<Stack gap={0}><Text fw={600}>{t('cabinet.property.form.title')}</Text><Text size="sm" c="dimmed">{title}</Text></Stack>}>
      <form onSubmit={send} data-testid="submit-modal" noValidate>
        <Stack>
          <SegmentedControl fullWidth value={kind} onChange={(v) => setKind(v as SubmissionKind)} data-testid="submit-kind"
            data={[{ value: 'ownership', label: t('cabinet.property.form.kindOwner') }, { value: 'poa', label: t('cabinet.property.form.kindPoa') }]} />
          {kind === 'ownership' ? (
            <>
              <Group gap="md" align="flex-start" wrap="wrap">
                <ShareInput label={t('cabinet.property.form.share')} num={num} den={den} onNum={setNum} onDen={setDen}
                  error={fields.share ?? (tried && shareBad ? t('cabinet.property.form.shareBad') : undefined)} />
                <DayInput label={t('cabinet.property.form.ownerSince')} required value={since} miw={170} onChange={setSince}
                  error={fields.validFrom ?? (tried && !since ? t('validation.required') : undefined)} />
              </Group>
              <Text size="xs" c="dimmed" mt={-8}>{t('cabinet.property.form.shareHint')}</Text>
              <Select label={t('cabinet.property.form.documentKind')} allowDeselect={false} value={docKind} onChange={(v) => setDocKind((v as DocumentKind) ?? 'extract')}
                data={ownerKinds.map((k) => ({ value: k, label: t(`admin.property.documentKind.${k}`) }))} comboboxProps={{ withinPortal: true }} />
            </>
          ) : (
            <>
              <TextInput label={t('cabinet.property.form.grantor')} description={t('cabinet.property.form.grantorHint')} required maxLength={200}
                value={grantor} onChange={(e) => setGrantor(e.currentTarget.value)}
                error={fields.grantor ?? (tried && !grantor.trim() ? t('validation.required') : undefined)} />
              <Textarea label={t('cabinet.property.form.scope')} required maxLength={500} autosize minRows={1} value={scope}
                onChange={(e) => setScope(e.currentTarget.value)} error={fields.scope ?? (tried && !scope.trim() ? t('validation.required') : undefined)} />
              <Group gap="md" align="flex-start" wrap="wrap">
                <DayInput label={t('cabinet.property.form.poaFrom')} required value={from} miw={170} onChange={setFrom} error={fields.validFrom} />
                <DayInput label={t('cabinet.property.form.poaTo')} description={t('cabinet.property.form.poaToHint')} value={to} miw={170} min={from || undefined}
                  onChange={setTo} error={fields.validTo} />
              </Group>
            </>
          )}
          <Input.Wrapper label={t('cabinet.property.form.files')} description={t('cabinet.property.form.filesHint')} required error={filesError}>
            <Stack gap={6} mt={6} data-testid="submit-files">
              {files.map((f, i) => (
                <Group key={`${f.name}-${i}`} gap={6} wrap="nowrap" miw={0}>
                  <IconPaperclip size={14} style={{ flexShrink: 0 }} aria-hidden />
                  <Text size="sm" truncate="end" miw={0} c={fileProblem(f) || i >= maxFiles ? 'red' : undefined}>{f.name}</Text>
                  <Text size="xs" c="dimmed" style={{ flexShrink: 0 }}>{formatSize(f.size)}</Text>
                  <ActionIcon variant="subtle" color="gray" size="sm" ml="auto" style={{ flexShrink: 0 }} aria-label={t('cabinet.property.form.remove', { name: f.name })}
                    onClick={() => setFiles((have) => have.filter((_, j) => j !== i))}>
                    <IconX size={14} />
                  </ActionIcon>
                </Group>
              ))}
              {files.length < maxFiles && (
                <FileButton onChange={addFiles} accept={accept} multiple>
                  {(props) => (
                    <Button {...props} variant="default" leftSection={<IconPlus size={16} />} w={{ base: '100%', xs: 'auto' }} data-testid="add-files">
                      {t('cabinet.property.form.addFiles')}
                    </Button>
                  )}
                </FileButton>
              )}
            </Stack>
          </Input.Wrapper>
          <Alert variant="light" color="teal" icon={<IconInfoCircle size={18} />} p="xs">
            <Text size="sm">{t('cabinet.property.form.note')}</Text>
          </Alert>
          {otherError && <Alert color="red">{otherError}</Alert>}
          <Group justify="flex-end">
            <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
            <Button type="submit" loading={submit.isPending} data-testid="submit-send">{t('cabinet.property.form.send')}</Button>
          </Group>
        </Stack>
      </form>
    </Modal>
  )
}
