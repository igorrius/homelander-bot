import { Alert, Badge, Button, Card, FileButton, Group, Progress, Stack, Table, Text, TextInput, Title } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { IconDownload, IconLanguage, IconUpload } from '@tabler/icons-react'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useAddLanguage, useDeleteLanguage, useImportLanguage, useLanguagePacks, type LanguageInfo } from '../../api/admin'
import { apiBlob } from '../../api/client'
import { ConfirmButton } from '../../components/ConfirmButton'
import { saveBlob } from '../../lib/csvLines'
import { useApiErrors } from '../../lib/errors'

function percent(l: LanguageInfo): number {
  const total = l.bot.total + l.web.total
  return total === 0 ? 100 : Math.floor(((l.bot.done + l.web.done) * 100) / total)
}

/** One language pack: how far it is translated, its file, deleting it. */
function PackRow({ l, enabled }: { l: LanguageInfo; enabled: boolean }) {
  const { t } = useTranslation()
  const upload = useImportLanguage()
  const del = useDeleteLanguage()
  const { message, fields } = useApiErrors(upload.error ?? del.error)
  const problems = upload.error?.details?.problems
  return (
    <Table.Tr>
      <Table.Td>
        <Text size="sm" fw={500}>{l.name}</Text>
        <Text size="xs" c="dimmed">{l.code}</Text>
      </Table.Td>
      <Table.Td w={180}>
        <Group gap="xs" wrap="nowrap">
          <Progress value={percent(l)} w={90} color={l.complete ? 'green' : 'blue'} aria-label={t('admin.languages.progress')} />
          <Text size="xs">{percent(l)}%</Text>
        </Group>
        {l.complete && <Badge size="xs" color="green" variant="light" mt={4}>{t('admin.languages.complete')}</Badge>}
      </Table.Td>
      <Table.Td>
        <Group gap="xs" justify="flex-end">
          <Button size="compact-xs" variant="default" leftSection={<IconDownload size={14} />}
            onClick={() => void apiBlob(`/admin/languages/${l.code}/file`).then((b) => saveBlob(b, `homelander-${l.code}.json`))}>
            {t('admin.languages.download')}
          </Button>
          <FileButton accept="application/json,.json" onChange={(f) => f && upload.mutate({ code: l.code, file: f }, {
            onSuccess: () => notifications.show({ message: t('admin.languages.uploaded'), color: 'green' }),
          })}>
            {(props) => <Button {...props} size="compact-xs" variant="default" leftSection={<IconUpload size={14} />} loading={upload.isPending}>{t('admin.languages.upload')}</Button>}
          </FileButton>
          <ConfirmButton size="compact-xs" variant="subtle" color="red" disabled={enabled} message={t('admin.languages.deleteConfirm', { name: l.name })}
            onConfirm={() => del.mutate(l.code)} loading={del.isPending}>
            {t('admin.languages.delete')}
          </ConfirmButton>
        </Group>
        {(message || fields.file || fields.code) && (
          <Alert color="red" mt="xs" p="xs">
            <Text size="xs">{fields.file ?? fields.code ?? message}</Text>
            {problems && <Text size="xs" style={{ whiteSpace: 'pre-line' }} ff="monospace">{problems}</Text>}
          </Alert>
        )}
      </Table.Td>
    </Table.Tr>
  )
}

/** Languages added without a release: translated by an AI agent over MCP, or from a file. */
export function LanguagePacksCard({ enabled }: { enabled: string[] }) {
  const { t } = useTranslation()
  const packs = useLanguagePacks()
  const add = useAddLanguage()
  const [code, setCode] = useState('')
  const [name, setName] = useState('')
  const { message, fields } = useApiErrors(add.error)
  const list = (packs.data ?? []).filter((l) => !l.builtin)
  const onAdd = (e: FormEvent) => {
    e.preventDefault()
    add.mutate({ code: code.trim(), name: name.trim() }, {
      onSuccess: () => {
        setCode('')
        setName('')
      },
    })
  }
  return (
    <Card withBorder radius="md">
      <Stack>
        <div>
          <Group gap="xs"><IconLanguage size={18} /><Title order={3} size="h5">{t('admin.languages.title')}</Title></Group>
          <Text size="sm" c="dimmed">{t('admin.languages.hint')}</Text>
        </div>
        {list.length > 0 && (
          <Table>
            <Table.Tbody>
              {list.map((l) => <PackRow key={l.code} l={l} enabled={enabled.includes(l.code)} />)}
            </Table.Tbody>
          </Table>
        )}
        <form onSubmit={onAdd}>
          <Group align="flex-end" gap="xs">
            <TextInput label={t('admin.languages.code')} placeholder="pl" value={code} onChange={(e) => setCode(e.currentTarget.value)} error={fields.code} w={100} />
            <TextInput label={t('admin.languages.name')} placeholder="polski" value={name} onChange={(e) => setName(e.currentTarget.value)} error={fields.name} w={180} />
            <Button type="submit" variant="default" loading={add.isPending} disabled={!code.trim()}>{t('admin.languages.add')}</Button>
          </Group>
        </form>
        {message && <Alert color="red">{message}</Alert>}
      </Stack>
    </Card>
  )
}
