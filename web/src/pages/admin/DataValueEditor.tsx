import { Alert, Box, Button, FileInput, Group, Image, Input, NumberInput, Stack, Switch, Text, Textarea, TextInput } from '@mantine/core'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { acceptPhotos, pictureTypes } from '../../lib/files'
import { adminAssetUrl, usePatchDataItem, useUploadDataImage } from '../../api/data'
import type { DataItem, LocalizedText } from '../../api/types'
import { LocalizedTextInputs } from '../../components/LocalizedTextInputs'
import { useApiErrors } from '../../lib/errors'
import { DataValueView } from './DataValueView'

function initialDraft(item: DataItem): unknown {
  const v = item.value ?? null
  switch (item.valueType) {
    case 'text':
    case 'url':
    case 'phone':
      return typeof v === 'string' ? v : ''
    case 'json':
      return v === null ? '' : JSON.stringify(v, null, 2)
    case 'number':
      return typeof v === 'number' ? v : ''
    case 'bool':
      return v === true
    case 'localized_text':
      return (v ?? {}) as LocalizedText
    default:
      return v
  }
}

/** Editor of one value item; images are saved as soon as they are uploaded. readOnly only shows the value. */
export function DataValueEditor({ item, readOnly }: { item: DataItem; readOnly?: boolean }) {
  const { t } = useTranslation()
  if (readOnly) {
    return (
      <Input.Wrapper label={t('admin.data.value')}>
        <Box mt={4}>
          <DataValueView type={item.valueType} value={item.value} />
        </Box>
      </Input.Wrapper>
    )
  }
  return <ValueForm item={item} />
}

function ValueForm({ item }: { item: DataItem }) {
  const { t } = useTranslation()
  const patch = usePatchDataItem(item.key)
  const upload = useUploadDataImage()
  const [draft, setDraft] = useState<unknown>(() => initialDraft(item))
  const [jsonError, setJsonError] = useState(false)
  const { message, fields } = useApiErrors(patch.error ?? upload.error)
  const label = t('admin.data.value')
  const vt = item.valueType

  const save = () => {
    let value: unknown = draft
    if (vt === 'json') {
      const text = String(draft).trim()
      if (text === '') value = null
      else {
        try {
          value = JSON.parse(text)
        } catch {
          setJsonError(true)
          return
        }
      }
    } else if (vt === 'text') value = draft === '' ? null : draft
    else if (vt === 'url' || vt === 'phone') value = String(draft).trim() === '' ? null : String(draft).trim()
    else if (vt === 'number') value = draft === '' ? null : Number(draft)
    setJsonError(false)
    patch.mutate({ valueType: vt, value })
  }

  if (vt === 'image') {
    const id = typeof item.value === 'number' ? item.value : null
    return (
      <Stack>
        {id ? <Image src={adminAssetUrl(id)} alt={item.key} mah={240} w="auto" fit="contain" radius="sm" /> : <Text c="dimmed">{t('admin.data.noImage')}</Text>}
        <Group align="flex-end">
          <FileInput label={t('admin.data.uploadImage')} accept={acceptPhotos(pictureTypes)} value={null} error={fields.file ?? fields.value}
            onChange={(f) => f && upload.mutate(f, { onSuccess: (a) => patch.mutate({ valueType: 'image', value: a.id }) })} />
          {id && (
            <Button variant="default" loading={patch.isPending} onClick={() => patch.mutate({ valueType: 'image', value: null })}>
              {t('admin.data.clearImage')}
            </Button>
          )}
        </Group>
        {message && <Alert color="red">{message}</Alert>}
      </Stack>
    )
  }

  return (
    <Stack>
      {vt === 'text' && <Textarea label={label} value={String(draft)} onChange={(e) => setDraft(e.currentTarget.value)} autosize minRows={2} error={fields.value} />}
      {(vt === 'url' || vt === 'phone') && (
        <TextInput label={label} type={vt === 'url' ? 'url' : 'tel'} value={String(draft)} onChange={(e) => setDraft(e.currentTarget.value)}
          placeholder={vt === 'url' ? 'https://' : '+380 …'} error={fields.value} />
      )}
      {vt === 'json' && (
        <Textarea label={label} value={String(draft)} onChange={(e) => setDraft(e.currentTarget.value)} autosize minRows={4} ff="monospace"
          error={jsonError ? t('admin.data.invalidJson') : fields.value} />
      )}
      {vt === 'number' && <NumberInput label={label} value={draft as number | ''} onChange={(v) => setDraft(v === '' ? '' : Number(v))} error={fields.value} />}
      {vt === 'bool' && <Switch label={label} checked={draft === true} onChange={(e) => setDraft(e.currentTarget.checked)} />}
      {vt === 'localized_text' && (
        <LocalizedTextInputs label={label} value={draft as LocalizedText} onChange={setDraft} error={fields.value} multiline />
      )}
      {message && <Alert color="red">{message}</Alert>}
      <Group justify="flex-end">
        <Button onClick={save} loading={patch.isPending}>{t('admin.data.saveValue')}</Button>
      </Group>
    </Stack>
  )
}
