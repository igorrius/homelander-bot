import { Alert, Button, Group, Modal, Stack, Text, Textarea } from '@mantine/core'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { maxClosingFiles, useCloseStage, useDeleteClosingFile, type Project, type ProjectStage, type StageClosing } from '../../api/projects'
import { errorText, useApiErrors } from '../../lib/errors'
import { filesOk, useFileError } from '../../lib/projectFiles'
import { FileList, FilePicker } from './ProjectFiles'

/** A Done stage's closing record: the note, who closed it and when, the photos and acts. */
export function ClosingView({ closing, onDelete, deleting }: { closing: StageClosing; onDelete?(id: number): void; deleting?: number | null }) {
  const { t, i18n } = useTranslation()
  const when = closing.closedAt ? new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium' }).format(new Date(closing.closedAt)) : ''
  const by = [closing.closedBy, when].filter(Boolean).join(', ')
  return (
    <Stack gap={4} data-testid="closing">
      {closing.note && <Text size="sm" style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>{closing.note}</Text>}
      {by && <Text size="xs" c="dimmed">{t('projects.closing.by', { by })}</Text>}
      <FileList files={closing.files} onDelete={onDelete ? (f) => onDelete(f.id) : undefined} deleting={deleting} />
    </Stack>
  )
}

/**
 * Closing a stage (§7): it becomes Done, with an optional note and up to ten photos or acts. On a Done stage the same
 * dialog changes the note, adds photos and deletes them.
 */
export function CloseStageModal({ p, stage, onClose }: { p: Project; stage: ProjectStage; onClose(): void }) {
  const { t } = useTranslation()
  const close = useCloseStage(p.id)
  const del = useDeleteClosingFile(p.id)
  const done = stage.status === 'done'
  const existing = stage.closing?.files ?? []
  const [note, setNote] = useState(stage.closing?.note ?? '')
  const [files, setFiles] = useState<File[]>([])
  const { message, fields } = useApiErrors(close.error)
  const fileError = useFileError(close.error)
  // The stage as the project now has it, so deleted photos disappear at once.
  const current = p.stages.find((s) => s.id === stage.id)?.closing?.files ?? existing
  return (
    <Modal opened onClose={onClose} title={t(done ? 'manage.closing.editTitle' : 'manage.closing.title', { name: stage.title })} centered size="lg">
      <Stack gap="sm" data-testid="close-stage-modal">
        <Text size="sm" c="dimmed">{t(done ? 'manage.closing.editHint' : 'manage.closing.hint')}</Text>
        <Textarea label={t('manage.closing.note')} value={note} onChange={(e) => setNote(e.currentTarget.value)} autosize minRows={3} maxLength={2000}
          error={fields.note} data-autofocus />
        {current.length > 0 && (
          <Stack gap={4}>
            <Text size="sm" fw={500}>{t('manage.closing.photos')}</Text>
            <FileList files={current} onDelete={(f) => del.mutate(f.id)} deleting={del.isPending ? del.variables : null} />
            {del.error && <Text size="sm" c="red">{errorText(t, del.error)}</Text>}
          </Stack>
        )}
        <FilePicker files={files} onChange={setFiles} room={maxClosingFiles - current.length} label={t('manage.closing.addPhotos')} error={fileError} />
        {message && <Alert color="red">{message}</Alert>}
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
          <Button onClick={() => close.mutate({ stageId: stage.id, note, files }, { onSuccess: onClose })} loading={close.isPending} disabled={!filesOk(files)}
            color={done ? undefined : 'teal'} data-testid="close-stage-save">
            {t(done ? 'common.save' : 'manage.closing.close')}
          </Button>
        </Group>
      </Stack>
    </Modal>
  )
}
