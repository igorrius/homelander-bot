import { Alert, Badge, Button, Card, Code, Group, Loader, Modal, Stack, Text, TextInput, Title } from '@mantine/core'
import { IconKey, IconPlus } from '@tabler/icons-react'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useCreateMyToken, useMyTokens, useRevokeMyToken, type MyToken } from '../../api/myTokens'
import { ConfirmButton } from '../../components/ConfirmButton'
import { CopyLinkButton } from '../../components/CopyLinkButton'
import { DateTimeInput } from '../../components/DateTimeInput'
import { fromDateTimeLocal } from '../../lib/datetimeLocal'
import { errorText, useApiErrors } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'

function NewToken({ onDone }: { onDone(token: string): void }) {
  const { t } = useTranslation()
  const create = useCreateMyToken()
  const [name, setName] = useState('')
  const [expires, setExpires] = useState('')
  const { message, fields } = useApiErrors(create.error)
  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    create.mutate({ name: name.trim(), expiresAt: fromDateTimeLocal(expires) }, { onSuccess: (r) => onDone(r.token) })
  }
  return (
    <form onSubmit={onSubmit}>
      <Stack>
        <TextInput label={t('myTokens.name')} description={t('myTokens.nameHint')} value={name} required data-autofocus
          onChange={(e) => setName(e.currentTarget.value)} error={fields.name} />
        <DateTimeInput label={t('myTokens.expires')} description={t('myTokens.expiresHint')} value={expires}
          onChange={(v) => setExpires(v)} error={fields.expiresAt} />
        {message && <Alert color="red">{message}</Alert>}
        <Group justify="flex-end">
          <Button type="submit" loading={create.isPending}>{t('myTokens.create')}</Button>
        </Group>
      </Stack>
    </form>
  )
}

function TokenCard({ tk }: { tk: MyToken }) {
  const { t, i18n } = useTranslation()
  const revoke = useRevokeMyToken()
  const lang = i18n.language
  const state = tk.revokedAt ? ['gray', 'revoked'] : tk.active ? ['teal', 'active'] : ['red', 'expired']
  return (
    <Card withBorder data-testid={`token-${tk.id}`}>
      <Group justify="space-between" wrap="nowrap" align="flex-start">
        <Stack gap={2} style={{ minWidth: 0 }}>
          <Group gap="xs"><Text fw={600}>{tk.name}</Text><Badge variant="light" color={state[0]}>{t(`myTokens.${state[1]}`)}</Badge></Group>
          <Text size="sm" c="dimmed"><Code>{tk.tokenPrefix}…</Code> · {t('myTokens.created', { date: formatDateTime(tk.createdAt, lang) })}
            {tk.expiresAt && ` · ${t('myTokens.until', { date: formatDateTime(tk.expiresAt, lang) })}`}</Text>
          <Text size="xs" c="dimmed">{tk.lastUsedAt ? t('myTokens.lastUsed', { date: formatDateTime(tk.lastUsedAt, lang) }) : t('myTokens.never')}</Text>
          {revoke.error && <Text size="sm" c="red">{errorText(t, revoke.error)}</Text>}
        </Stack>
        {!tk.revokedAt && (
          <ConfirmButton size="xs" color="red" variant="light" message={t('myTokens.revokeConfirm', { name: tk.name })}
            onConfirm={() => revoke.mutate(tk.id)}>{t('myTokens.revoke')}</ConfirmButton>
        )}
      </Group>
    </Card>
  )
}

/** Personal tokens: the resident's own systems (Home Assistant) read the house's data with them. */
export function MyTokensPage() {
  const { t } = useTranslation()
  const q = useMyTokens()
  const [adding, setAdding] = useState(false)
  const [token, setToken] = useState<string | null>(null)
  if (q.isPending) return <Loader />
  if (q.isError) return <Alert color="red">{errorText(t, q.error)}</Alert>
  const base = `${window.location.origin}${q.data.extPath}`
  return (
    <Stack gap="lg">
      <Group justify="space-between">
        <Group gap="sm">
          <IconKey size={26} stroke={1.6} color="var(--mantine-color-teal-filled)" />
          <Title order={1} size="h2">{t('myTokens.title')}</Title>
        </Group>
        {q.data.canCreate && <Button leftSection={<IconPlus size={16} />} onClick={() => setAdding(true)}>{t('myTokens.add')}</Button>}
      </Group>
      <Text c="dimmed">{t('myTokens.intro')}</Text>
      {!q.data.canCreate && <Alert color="blue">{t('myTokens.residentsOnly')}</Alert>}
      {q.data.items.length === 0 ? (
        <Text>{t('myTokens.empty')}</Text>
      ) : (
        <Stack gap="sm">{q.data.items.map((tk) => <TokenCard key={tk.id} tk={tk} />)}</Stack>
      )}
      <Card withBorder>
        <Stack gap="xs">
          <Title order={2} size="h4">{t('myTokens.howTitle')}</Title>
          <Text size="sm">{t('myTokens.how')}</Text>
          <Code block>{`GET ${base}data\nGET ${base}data/<key>\nGET ${base}events?topics=<topic>\nAuthorization: Bearer <token>`}</Code>
        </Stack>
      </Card>
      <Modal opened={adding} onClose={() => setAdding(false)} title={t('myTokens.add')}>
        {adding && <NewToken onDone={(tok) => { setAdding(false); setToken(tok) }} />}
      </Modal>
      <Modal opened={token !== null} onClose={() => setToken(null)} title={t('myTokens.tokenTitle')} closeOnClickOutside={false} size="lg">
        {token && (
          <Stack>
            <Alert color="orange">{t('myTokens.tokenOnce')}</Alert>
            <Group gap="xs" wrap="nowrap">
              <Code style={{ wordBreak: 'break-all' }} data-testid="my-token">{token}</Code>
              <CopyLinkButton value={token} label={t('myTokens.copy')} />
            </Group>
            <Group justify="flex-end"><Button onClick={() => setToken(null)}>{t('myTokens.done')}</Button></Group>
          </Stack>
        )}
      </Modal>
    </Stack>
  )
}
