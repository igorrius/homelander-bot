import { Alert, Anchor, Badge, Button, Checkbox, Code, CopyButton, Fieldset, Group, Loader, Modal, MultiSelect, Stack, Table, Text, TextInput, Textarea } from '@mantine/core'
import { IconCheck, IconClipboardText, IconKey, IconPlus } from '@tabler/icons-react'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'
import { pickText } from '../../api/installedModules'
import {
  useCreateServiceAccount, useRevokeServiceAccount, useRotateServiceAccount, useServiceAccounts, useUpdateServiceAccount,
  type ServiceAccount, type ServiceAccountsView, type ServiceHook,
} from '../../api/serviceAccounts'
import { ConfirmButton } from '../../components/ConfirmButton'
import { CopyLinkButton } from '../../components/CopyLinkButton'
import { DateTimeInput } from '../../components/DateTimeInput'
import { EmptyState } from '../../components/EmptyState'
import { PageHeader } from '../../components/PageHeader'
import { fromDateTimeLocal, toDateTimeLocal } from '../../lib/datetimeLocal'
import { errorText, useApiErrors } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'
import { integratorGuide } from '../../lib/integratorGuide'

/** A webhook by its module's name: "Power › meter". */
function hookLabel(h: ServiceHook, lang: string) {
  return `${pickText(h.moduleName, lang) || h.module} › ${h.hook}`
}

function AccountForm({ initial, preset, view, onDone }: { initial?: ServiceAccount; preset?: string[]; view: ServiceAccountsView; onDone(created?: { token: string; scope?: string; account: ServiceAccount }): void }) {
  const { hooks, keys, topics } = view
  const { t, i18n } = useTranslation()
  const create = useCreateServiceAccount()
  const update = useUpdateServiceAccount(initial?.id ?? 0)
  const m = initial ? update : create
  const [name, setName] = useState(initial?.name ?? '')
  const [note, setNote] = useState(initial?.note ?? '')
  const [scopes, setScopes] = useState<string[]>(initial?.scopes ?? preset ?? [])
  const [expires, setExpires] = useState(toDateTimeLocal(initial?.expiresAt))
  const { message, fields } = useApiErrors(m.error)
  // A scope whose module or item is gone stays listed, so saving does not drop it unseen.
  const known = (prefix: string, list: { scope: string }[]) =>
    scopes.filter((s) => s.startsWith(prefix) && !list.some((o) => o.scope === s)).map((s) => ({ value: s, label: s }))
  const hookOptions = [...hooks.map((h) => ({ value: h.scope, label: hookLabel(h, i18n.language) })), ...known('hook:', hooks)]
  const keyOptions = [...keys.map((k) => ({ value: k.scope, label: `${k.key} (${t(`admin.data.visibility.${k.visibility}`, { defaultValue: k.visibility })})` })),
    ...known('read:', keys)]
  const topicOptions = [...topics.map((o) => ({ value: o.scope, label: `${pickText(o.moduleName, i18n.language) || o.module} › ${o.topic}` })),
    ...known('topic:', topics)]
  // Each list sets its own kind of scope and keeps the others.
  const part = (prefix: string) => scopes.filter((s) => s.startsWith(prefix))
  const setPart = (prefix: string) => (v: string[]) => setScopes([...scopes.filter((s) => !s.startsWith(prefix)), ...v])
  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    const body = { name: name.trim(), note: note.trim(), scopes, expiresAt: fromDateTimeLocal(expires) }
    if (initial) update.mutate(body, { onSuccess: () => onDone() })
    else create.mutate(body, { onSuccess: (r) => onDone({ token: r.token, scope: r.account.scopes[0], account: r.account }) })
  }
  return (
    <form onSubmit={onSubmit}>
      <Stack>
        <TextInput label={t('admin.services.name')} description={t('admin.services.nameHint')} value={name} required
          onChange={(e) => setName(e.currentTarget.value)} error={fields.name} data-autofocus />
        <Textarea label={t('admin.services.note')} value={note} onChange={(e) => setNote(e.currentTarget.value)} error={fields.note} autosize minRows={2} />
        <Fieldset legend={t('admin.services.write')} data-testid="services-write">
          {hookOptions.length > 0 ? (
            <Checkbox.Group label={t('admin.services.hooks')} description={t('admin.services.hooksHint')} value={part('hook:')} onChange={setPart('hook:')}>
              <Stack gap={6} mt="xs">
                {hookOptions.map((o) => <Checkbox key={o.value} value={o.value} label={o.label} />)}
              </Stack>
            </Checkbox.Group>
          ) : (
            <Text size="sm" c="dimmed">
              {t('admin.services.noHooks')}{' '}
              <Anchor component={Link} to="/admin/modules" size="sm">{t('admin.modules.title')}</Anchor>
            </Text>
          )}
        </Fieldset>
        <Fieldset legend={t('admin.services.read')}>
          <Stack>
            <MultiSelect label={t('admin.services.keys')} description={t('admin.services.keysHint')} data={keyOptions} value={part('read:')}
              onChange={setPart('read:')} searchable clearable />
            {topicOptions.length > 0 ? (
              <Checkbox.Group label={t('admin.services.topics')} description={t('admin.services.topicsHint')} value={part('topic:')} onChange={setPart('topic:')}>
                <Stack gap={6} mt="xs">
                  {topicOptions.map((o) => <Checkbox key={o.value} value={o.value} label={o.label} />)}
                </Stack>
              </Checkbox.Group>
            ) : (
              <Text size="sm" c="dimmed">{t('admin.services.noTopics')}</Text>
            )}
          </Stack>
        </Fieldset>
        {fields.scopes && <Text size="sm" c="red">{fields.scopes}</Text>}
        <DateTimeInput label={t('admin.services.expires')} description={t('admin.services.expiresHint')} value={expires}
          onChange={(v) => setExpires(v)} error={fields.expiresAt} />
        {message && <Alert color="red">{message}</Alert>}
        <Group justify="flex-end">
          <Button type="submit" loading={m.isPending}>{initial ? t('common.save') : t('admin.services.create')}</Button>
        </Group>
      </Stack>
    </form>
  )
}

/**
 * Copies, as Markdown, what whoever connects the system needs: the webhooks'
 * addresses, fields, examples and the OpenAPI address, with the token when
 * it is known (just created) or a placeholder for it.
 */
function GuideButton({ account, view, token, size = 'xs' }: { account: ServiceAccount; view: ServiceAccountsView; token?: string; size?: string }) {
  const { t, i18n } = useTranslation()
  const hooks = view.hooks.filter((h) => account.scopes.includes(h.scope))
  if (hooks.length === 0) return null
  const text = integratorGuide({ t, lang: i18n.language, origin: window.location.origin, account: account.name, hooks,
    hooksPath: view.hooksPath, openapiPath: view.openapiPath, token })
  return (
    <CopyButton value={text}>
      {({ copied, copy }) => (
        <Button size={size} variant="light" color={copied ? 'teal' : undefined} onClick={copy}
          leftSection={copied ? <IconCheck size={16} /> : <IconClipboardText size={16} />}>
          {copied ? t('common.copied') : t('admin.services.copyGuide')}
        </Button>
      )}
    </CopyButton>
  )
}

/** The token, shown once, with how a device calls a webhook. */
function TokenShown({ token, hook, path, account, view, onClose }: {
  token: string; hook?: ServiceHook; path: string; account?: ServiceAccount; view: ServiceAccountsView; onClose(): void
}) {
  const { t } = useTranslation()
  const url = `${window.location.origin}${path}${hook ? `${hook.module}/${hook.hook}` : '<module>/<webhook>'}`
  const example = `curl -X POST ${url} \\\n  -H "Authorization: Bearer ${token}" \\\n  -H "Content-Type: application/json" \\\n  -d '{…}'`
  return (
    <Stack>
      <Alert color="orange">{t('admin.services.tokenOnce')}</Alert>
      <Group gap="xs" wrap="nowrap">
        <Code style={{ wordBreak: 'break-all' }} data-testid="service-token">{token}</Code>
        <CopyLinkButton value={token} label={t('admin.services.copyToken')} />
      </Group>
      <Text size="sm">{t('admin.services.howTo')}</Text>
      <Code block>{example}</Code>
      <Text size="sm" c="dimmed">{t('admin.services.nat')}</Text>
      {account && <Text size="sm">{t('admin.services.guideHint')}</Text>}
      <Group justify="flex-end">
        {account && <GuideButton account={account} view={view} token={token} size="sm" />}
        <Button onClick={onClose}>{t('admin.services.done')}</Button>
      </Group>
    </Stack>
  )
}

function State({ a }: { a: ServiceAccount }) {
  const { t } = useTranslation()
  if (a.revokedAt) return <Badge variant="light" color="gray">{t('admin.services.revoked')}</Badge>
  if (!a.active) return <Badge variant="light" color="red">{t('admin.services.expired')}</Badge>
  return <Badge variant="light" color="teal">{t('admin.services.active')}</Badge>
}

/** What an account may do, in two lines: what it sends data to, what it reads. */
function Grants({ a, view }: { a: ServiceAccount; view: ServiceAccountsView }) {
  const { t, i18n } = useTranslation()
  const lang = i18n.language
  const hookText = (s: string) => {
    const h = view.hooks.find((o) => o.scope === s)
    return h ? hookLabel(h, lang) : s.slice('hook:'.length)
  }
  const writes = a.scopes.filter((s) => s.startsWith('hook:')).map(hookText)
  const reads = a.scopes.filter((s) => s.startsWith('read:') || s.startsWith('topic:')).map((s) => s.slice(s.indexOf(':') + 1))
  return (
    <Stack gap={2}>
      {writes.length > 0 && <Text size="sm"><Text span fw={600}>{t('admin.services.writes')}:</Text> {writes.join(', ')}</Text>}
      {reads.length > 0 && <Text size="sm"><Text span fw={600}>{t('admin.services.reads')}:</Text> {reads.join(', ')}</Text>}
    </Stack>
  )
}

/**
 * Service accounts: systems and services with their own token. They send data
 * to modules through webhooks and read the data and events an admin chose.
 * ?new=<scope> opens the form with that scope ticked (from a module's page).
 */
export function ServiceAccountsPage() {
  const { t, i18n } = useTranslation()
  const q = useServiceAccounts()
  const revoke = useRevokeServiceAccount()
  const rotate = useRotateServiceAccount()
  const [params, setParams] = useSearchParams()
  const preset = params.get('new')
  const [chosen, setEditing] = useState<ServiceAccount | 'new' | null>(null)
  const editing = chosen ?? (preset !== null ? 'new' : null)
  const close = () => {
    setEditing(null)
    if (preset !== null) setParams({}, { replace: true })
  }
  const [token, setToken] = useState<{ token: string; scope?: string; account: ServiceAccount } | null>(null)
  const lang = i18n.language
  const hookOf = (scope: string) => q.data?.hooks.find((h) => h.scope === scope)
  return (
    <Stack>
      <PageHeader icon={IconKey} title={t('admin.services.title')} description={t('admin.services.description')}
        actions={<Button leftSection={<IconPlus size={16} />} onClick={() => setEditing('new')}>
          {t('admin.services.add')}</Button>} />
      {revoke.error && <Alert color="red">{errorText(t, revoke.error)}</Alert>}
      {rotate.error && <Alert color="red">{errorText(t, rotate.error)}</Alert>}
      {q.isPending ? (
        <Loader />
      ) : q.isError ? (
        <Alert color="red">{errorText(t, q.error)}</Alert>
      ) : (
        <>
          {q.data.accounts.length === 0 ? (
            <EmptyState icon={IconKey} title={t('admin.services.empty')} />
          ) : (
            <Table.ScrollContainer minWidth={720}>
              <Table verticalSpacing="sm">
                <Table.Thead>
                  <Table.Tr>
                    <Table.Th>{t('admin.services.name')}</Table.Th>
                    <Table.Th>{t('admin.services.grants')}</Table.Th>
                    <Table.Th>{t('admin.services.token')}</Table.Th>
                    <Table.Th>{t('admin.services.lastUsed')}</Table.Th>
                    <Table.Th />
                  </Table.Tr>
                </Table.Thead>
                <Table.Tbody>
                  {q.data.accounts.map((a) => (
                    <Table.Tr key={a.id} c={a.revokedAt ? 'dimmed' : undefined}>
                      <Table.Td>
                        <Group gap="xs"><Text fw={600}>{a.name}</Text><State a={a} /></Group>
                        {a.note && <Text size="sm" c="dimmed">{a.note}</Text>}
                        <Text size="xs" c="dimmed">
                          {a.createdBy ? t('admin.services.createdBy', { date: formatDateTime(a.createdAt, lang), name: a.createdBy.name })
                            : formatDateTime(a.createdAt, lang)}
                          {a.expiresAt && ` · ${t('admin.services.until', { date: formatDateTime(a.expiresAt, lang) })}`}
                        </Text>
                      </Table.Td>
                      <Table.Td><Grants a={a} view={q.data} /></Table.Td>
                      <Table.Td><Code>{a.tokenPrefix}…</Code></Table.Td>
                      <Table.Td><Text size="sm">{a.lastUsedAt ? formatDateTime(a.lastUsedAt, lang) : t('admin.services.never')}</Text></Table.Td>
                      <Table.Td>
                        {!a.revokedAt && (
                          <Group gap="xs" justify="flex-end" wrap="nowrap">
                            {a.active && <GuideButton account={a} view={q.data} />}
                            <Button size="xs" variant="default" onClick={() => setEditing(a)}>{t('common.edit')}</Button>
                            <ConfirmButton size="xs" variant="default" message={t('admin.services.rotateConfirm', { name: a.name })}
                              onConfirm={() => rotate.mutate(a.id, { onSuccess: (r) => setToken({ token: r.token, scope: r.account.scopes[0], account: r.account }) })}>
                              {t('admin.services.rotate')}</ConfirmButton>
                            <ConfirmButton size="xs" color="red" variant="light" message={t('admin.services.revokeConfirm', { name: a.name })}
                              onConfirm={() => revoke.mutate(a.id)}>{t('admin.services.revoke')}</ConfirmButton>
                          </Group>
                        )}
                      </Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
          )}
          <Modal opened={editing !== null} onClose={close}
            title={editing === 'new' ? t('admin.services.add') : t('admin.services.editTitle')} size="lg">
            {editing !== null && (
              <AccountForm initial={editing === 'new' ? undefined : editing} preset={preset ? [preset] : undefined} view={q.data} onDone={(created) => {
                close()
                if (created) setToken(created)
              }} />
            )}
          </Modal>
          <Modal opened={token !== null} onClose={() => setToken(null)} title={t('admin.services.tokenTitle')} size="lg"
            closeOnClickOutside={false}>
            {token && <TokenShown token={token.token} hook={token.scope ? hookOf(token.scope) : undefined}
              path={q.data.hooksPath} account={token.account} view={q.data} onClose={() => setToken(null)} />}
          </Modal>
        </>
      )}
    </Stack>
  )
}
