import { Badge, Button, CloseButton, FileButton, Group, Loader, Stack, Text } from '@mantine/core'
import { IconFile, IconPaperclip, IconPhoto } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { errorText } from '../lib/errors'
import { acceptFor, type PickedFile } from '../lib/files'

export interface FilesPickerProps<T extends PickedFile> {
  files: T[]
  onChange(f: T[]): void
  /** Uploads one file; the answer is what the picker then shows and sends. */
  upload(file: File): Promise<T>
  max?: number
  accept?: string
  label?: string
  hint?: string
  error?: string
  disabled?: boolean
}

/** Files chosen and uploaded at once (photos or PDF); their ids go with the form. */
export function FilesPicker<T extends PickedFile>({ files, onChange, upload, max = 10, accept = acceptFor(), label, hint, error, disabled }: FilesPickerProps<T>) {
  const { t } = useTranslation()
  const [busy, setBusy] = useState(false)
  const [failure, setFailure] = useState<string | null>(null)
  const add = async (picked: File[]) => {
    setBusy(true)
    setFailure(null)
    const out = [...files]
    try {
      for (const f of picked.slice(0, max - files.length)) out.push(await upload(f))
    } catch (err) {
      setFailure(errorText(t, err))
    } finally {
      setBusy(false)
      onChange(out)
    }
  }
  return (
    <Stack gap={6}>
      <Group gap="xs">
        <FileButton multiple={max > 1} accept={accept} onChange={(f) => void add(Array.isArray(f) ? f : f ? [f] : [])} disabled={disabled || busy || files.length >= max}>
          {(props) => <Button {...props} size="xs" variant="light" leftSection={busy ? <Loader size={12} /> : <IconPaperclip size={14} />}>
            {label ?? t('requests.attach')}</Button>}
        </FileButton>
        {hint && <Text size="xs" c="dimmed">{hint}</Text>}
      </Group>
      {files.length > 0 && (
        <Group gap="xs">
          {files.map((f) => (
            <Badge key={f.id} variant="default" tt="none" leftSection={f.contentType.startsWith('image/') ? <IconPhoto size={12} /> : <IconFile size={12} />}
              rightSection={<CloseButton size="xs" aria-label={t('common.delete')} onClick={() => onChange(files.filter((x) => x.id !== f.id))} />}>
              {f.name}
            </Badge>
          ))}
        </Group>
      )}
      {(failure ?? error) && <Text size="sm" c="red">{failure ?? error}</Text>}
    </Stack>
  )
}
