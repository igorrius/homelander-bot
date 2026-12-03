import { ActionIcon, Anchor, Badge, Button, CloseButton, FileButton, Group, Image, Stack, Text, Tooltip } from '@mantine/core'
import { IconFileTypePdf, IconPaperclip, IconTrash } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { fileAccept, maxFileSize, type ProjectFile } from '../../api/projects'

const isImage = (contentType: string) => contentType.startsWith('image/')

/** Receipts or closing photos: images as small previews, PDFs as named chips; each opens in a new tab. */
export function FileList({ files, onDelete, deleting }: { files: ProjectFile[]; onDelete?(f: ProjectFile): void; deleting?: number | null }) {
  const { t } = useTranslation()
  if (files.length === 0) return null
  return (
    <Group gap="xs" data-testid="file-list">
      {files.map((f) => (
        <Group key={f.id} gap={2} wrap="nowrap" style={{ maxWidth: '100%' }}>
          {isImage(f.contentType) ? (
            <Anchor href={f.url} target="_blank" rel="noopener" aria-label={f.name} title={f.name}>
              <Image src={f.url} h={64} w={84} radius="sm" fit="cover" alt={f.name} />
            </Anchor>
          ) : (
            <Anchor href={f.url} target="_blank" rel="noopener" size="sm" title={f.name}>
              <Badge variant="light" color="gray" tt="none" size="lg" leftSection={<IconFileTypePdf size={14} />} maw={220}>{f.name}</Badge>
            </Anchor>
          )}
          {onDelete && (
            <Tooltip label={t('manage.files.delete')}>
              <ActionIcon variant="subtle" color="red" size="sm" onClick={() => onDelete(f)} loading={deleting === f.id} aria-label={t('manage.files.delete')}>
                <IconTrash size={14} />
              </ActionIcon>
            </Tooltip>
          )}
        </Group>
      ))}
    </Group>
  )
}

/**
 * New files to send: a picker for PDF / JPEG / PNG / WebP and the chosen ones with a remove button. Files over 10 MB
 * are flagged here already; `room` is how many new files fit in all.
 */
export function FilePicker({ files, onChange, room, label, error }: { files: File[]; onChange(f: File[]): void; room: number; label: string; error?: string | null }) {
  const { t } = useTranslation()
  const tooBig = files.filter((f) => f.size > maxFileSize)
  return (
    <Stack gap={6}>
      <Group gap="sm">
        <FileButton multiple accept={fileAccept} onChange={(picked) => onChange([...files, ...picked].slice(0, Math.max(room, 0)))}>
          {(props) => (
            <Button {...props} variant="default" leftSection={<IconPaperclip size={16} />} disabled={files.length >= room} data-testid="file-pick">{label}</Button>
          )}
        </FileButton>
        <Text size="xs" c="dimmed">{t('manage.files.hint', { n: Math.max(room - files.length, 0) })}</Text>
      </Group>
      {files.map((f, i) => (
        <Group key={`${f.name}-${i}`} gap={6} wrap="nowrap">
          <Text size="sm" truncate style={{ minWidth: 0 }} c={f.size > maxFileSize ? 'red' : undefined}>{f.name}</Text>
          <CloseButton size="sm" onClick={() => onChange(files.filter((_, j) => j !== i))} aria-label={t('manage.files.remove')} />
        </Group>
      ))}
      {tooBig.length > 0 && <Text size="sm" c="red">{t('manage.files.err.size')}</Text>}
      {error && <Text size="sm" c="red">{error}</Text>}
    </Stack>
  )
}
