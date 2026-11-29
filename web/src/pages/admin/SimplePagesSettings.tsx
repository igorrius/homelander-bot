import { Alert, Button, Card, Divider, Group, Loader, Select, Stack, Text, Title } from '@mantine/core'
import { IconGavel } from '@tabler/icons-react'
import { Fragment, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useChats } from '../../api/chats'
import { usePagesSettings, useSavePagesSettings, useSimplePages } from '../../api/simplePages'
import type { PagesSettings } from '../../api/types'
import { BackLink } from '../../components/BackLink'
import { PageHeader } from '../../components/PageHeader'
import { topicTitle } from '../../lib/chats'
import { errorText, useApiErrors } from '../../lib/errors'
import { ModuleGate } from './ModuleOff'

const key = (chatId: number, topicId: number | null) => `${chatId}:${topicId ?? ''}`

function Form({ saved }: { saved: PagesSettings }) {
  const { t } = useTranslation()
  const pages = useSimplePages()
  const chats = useChats()
  const save = useSavePagesSettings()
  const [def, setDef] = useState<string | null>(saved.defaultRulesPageId === null ? null : String(saved.defaultRulesPageId))
  const [over, setOver] = useState<Record<string, string>>(() =>
    Object.fromEntries(saved.rulesOverrides.map((o) => [key(o.chatId, o.topicId), String(o.pageId)])))
  const { message, fields } = useApiErrors(save.error)
  const error = pages.error ?? chats.error
  if (error) return <Alert color="red">{errorText(t, error)}</Alert>
  if (!pages.data || !chats.data) return <Loader />
  const options = pages.data.map((p) => ({ value: String(p.id), label: `${p.title || p.slug} (/p/${p.slug})` }))
  const withDefault = [{ value: '', label: t('admin.simplePages.rules.useDefault') }, ...options]
  const accepted = chats.data.filter((c) => c.state === 'accepted' && c.kind !== 'channel')
  const row = (chatId: number, topicId: number | null, label: string, nested = false) => (
    <Group key={key(chatId, topicId)} justify="space-between" gap="sm" wrap="wrap" pl={nested ? 'lg' : 0}
      data-testid={`override-${chatId}${topicId === null ? '' : `-${topicId}`}`}>
      <Text size="sm" fw={nested ? 400 : 500} style={{ flex: '1 1 200px', minWidth: 0 }}>
        {label}
      </Text>
      <Select aria-label={label} data={withDefault} value={over[key(chatId, topicId)] ?? ''} allowDeselect={false} w={300} maw="100%"
        onChange={(v) => {
          save.reset()
          setOver((o) => ({ ...o, [key(chatId, topicId)]: v ?? '' }))
        }} />
    </Group>
  )
  const submit = () => {
    const rulesOverrides = Object.entries(over).filter(([, v]) => v !== '').map(([k, v]) => {
      const [chat, topic] = k.split(':')
      return { chatId: Number(chat), topicId: topic ? Number(topic) : null, pageId: Number(v) }
    })
    save.mutate({ defaultRulesPageId: def ? Number(def) : null, rulesOverrides })
  }
  return (
    <Stack maw={720}>
      <Card withBorder padding="md">
        <Select label={t('admin.simplePages.rules.default')} description={t('admin.simplePages.rules.defaultHint')}
          placeholder={t('admin.simplePages.rules.none')} data={options} value={def} clearable
          onChange={(v) => {
            save.reset()
            setDef(v)
          }} error={fields.defaultRulesPageId} />
      </Card>
      <Card withBorder padding="md">
        <Stack gap="sm">
          <div>
            <Title order={3} size="h5">{t('admin.simplePages.rules.overrides')}</Title>
            <Text size="sm" c="dimmed">{t('admin.simplePages.rules.overridesHint')}</Text>
          </div>
          {accepted.length === 0 && <Text c="dimmed" size="sm">{t('admin.simplePages.rules.noChats')}</Text>}
          {accepted.map((c, i) => (
            <Fragment key={c.id}>
              {i > 0 && <Divider />}
              {row(c.id, null, c.title)}
              {c.isForum && c.topics.filter((tp) => !tp.gone).map((tp) => row(c.id, tp.id, topicTitle(t, tp), true))}
            </Fragment>
          ))}
        </Stack>
      </Card>
      {message && <Alert color="red">{message}</Alert>}
      {save.isSuccess && <Text size="sm" c="teal">{t('common.saved')}</Text>}
      <Group justify="flex-end">
        <Button loading={save.isPending} onClick={submit}>{t('common.save')}</Button>
      </Group>
    </Stack>
  )
}

function Content() {
  const { t } = useTranslation()
  const settings = usePagesSettings()
  if (settings.isPending) return <Loader />
  if (settings.isError) return <Alert color="red">{errorText(t, settings.error)}</Alert>
  return <Form saved={settings.data} />
}

/** Which simple page the bot answers /rules with, by default and per chat or topic. */
export function SimplePagesSettings() {
  const { t } = useTranslation()
  return (
    <Stack>
      <BackLink to="/admin/modules/pages">{t('admin.simplePages.title')}</BackLink>
      <PageHeader icon={IconGavel} title={t('admin.simplePages.rules.title')} description={t('admin.simplePages.rules.description')} />
      <ModuleGate code="pages">
        <Content />
      </ModuleGate>
    </Stack>
  )
}
