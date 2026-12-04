import { Alert, Badge, Button, Checkbox, Code, Group, Loader, Modal, Stack, Table, Text, TextInput, Textarea } from '@mantine/core'
import { IconKey, IconPlus } from '@tabler/icons-react'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { pickText } from '../../api/installedModules'
import {
  useCreateServiceAccount, useRevokeServiceAccount, useServiceAccounts, useUpdateServiceAccount,
  type ServiceAccount, type ServiceHook,
} from '../../api/serviceAccounts'
import { BackLink } from '../../components/BackLink'
import { ConfirmButton } from '../../components/ConfirmButton'
import { CopyLinkButton } from '../../components/CopyLinkButton'
import { DateTimeInput } from '../../components/DateTimeInput'
import { EmptyState } from '../../components/EmptyState'
import { PageHeader } from '../../components/PageHeader'
import { fromDateTimeLocal, toDateTimeLocal } from '../../lib/datetimeLocal'
import { errorText, useApiErrors } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'

/** A webhook by its module's name: "Power › meter". */
function hookLabel(h: ServiceHook, lang: string) {
  return `${pickText(h.moduleName, lang) || h.module} › ${h.hook}`
}

function AccountForm({ initial, hooks, onDone }: { initial?: ServiceAccount; hooks: ServiceHook[]; onDone(created?: { token: string; scope?: string }): void }) {
  const { t, i18n } = useTranslation()
  const create = useCreateServiceAccount()
  const update = useUpdateServiceAccount(initial?.id ?? 0)
  const m = initial ? update : create
  const [name, setName] = useState(initial?.name ?? '')
  const [note, setNote] = useState(initial?.note ?? '')
  const [scopes, setScopes] = useState<string[]>(initial?.scopes ?? [])
  const [expires, setExpires] = useState(toDateTimeLocal(initial?.expiresAt))
  const { message, fields } = useApiErrors(m.error)
  // A scope whose module is gone stays listed, so saving does not drop it unseen.
  const options = [...hooks.map((h) => ({ value: h.scope, label: hookLabel(h, i18n.language) })),
    ...scopes.filter((s) => !hooks.some((h) => h.scope === s)).map((s) => ({ value: s, label: s }))]
  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    const body = { name: name.trim(), note: note.trim(), scopes, expiresAt: fromDateTimeLocal(expires) }
    if (initial) update.mutate(body, { onSuccess: () => onDone() })
    else create.mutate(body, { onSuccess: (r) => onDone({ token: r.token, scope: r.account.scopes[0] }) })
  }
  return (
    <form onSubmit={onSubmit}>
      <Stack>
        <TextInput label={t('admin.services.name')} description={t('admin.services.nameHint')} value={name} required
          onChange={(e) => setName(e.currentTarget.value)} error={fields.name} data-autofocus />
        <Textarea label={t('admin.services.note')} value={note} onChange={(e) => setNote(e.currentTarget.value)} error={fields.note} autosize minRows={2} />
        <Checkbox.Group label={t('admin.services.hooks')} description={t('admin.services.hooksHint')} value={scopes} onChange={setScopes}
          error={fields.scopes}>
          <Stack gap={6} mt="xs">
            {options.map((o) => <Checkbox key={o.value} value={o.value} label={o.label} />)}
          </Stack>
        </Checkbox.Group>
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

/** The token, shown once, with how a device calls a webhook. */
function TokenShown({ token, hook, path, onClose }: { token: string; hook?: ServiceHook; path: string; onClose(): void }) {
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
      <Group justify="flex-end">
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

/** Service accounts: outside systems in the building that call module webhooks. */
export function ServiceAccountsPage() {
  const { t, i18n } = useTranslation()
  const q = useServiceAccounts()
  const revoke = useRevokeServiceAccount()
  const [editing, setEditing] = useState<ServiceAccount | 'new' | null>(null)
  const [token, setToken] = useState<{ token: string; scope?: string } | null>(null)
  const lang = i18n.language
  const hookOf = (scope: string) => q.data?.hooks.find((h) => h.scope === scope)
  const scopeText = (scope: string) => {
    const h = hookOf(scope)
    return h ? hookLabel(h, lang) : scope
  }
  return (
    <Stack>
      <BackLink to="/admin/modules">{t('admin.modules.title')}</BackLink>
      <PageHeader icon={IconKey} title={t('admin.services.title')} description={t('admin.services.description')}
        actions={<Button leftSection={<IconPlus size={16} />} onClick={() => setEditing('new')} disabled={!q.data?.hooks.length}>
          {t('admin.services.add')}</Button>} />
      {revoke.error && <Alert color="red">{errorText(t, revoke.error)}</Alert>}
      {q.isPending ? (
        <Loader />
      ) : q.isError ? (
        <Alert color="red">{errorText(t, q.error)}</Alert>
      ) : (
        <>
          {q.data.hooks.length === 0 && <Alert color="blue">{t('admin.services.noHooks')}</Alert>}
          {q.data.accounts.length === 0 ? (
            <EmptyState icon={IconKey} title={t('admin.services.empty')} />
          ) : (
            <Table.ScrollContainer minWidth={720}>
              <Table verticalSpacing="sm">
                <Table.Thead>
                  <Table.Tr>
                    <Table.Th>{t('admin.services.name')}</Table.Th>
                    <Table.Th>{t('admin.services.hooks')}</Table.Th>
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
                      <Table.Td><Text size="sm">{a.scopes.map(scopeText).join(', ')}</Text></Table.Td>
                      <Table.Td><Code>{a.tokenPrefix}…</Code></Table.Td>
                      <Table.Td><Text size="sm">{a.lastUsedAt ? formatDateTime(a.lastUsedAt, lang) : t('admin.services.never')}</Text></Table.Td>
                      <Table.Td>
                        {!a.revokedAt && (
                          <Group gap="xs" justify="flex-end" wrap="nowrap">
                            <Button size="xs" variant="default" onClick={() => setEditing(a)}>{t('common.edit')}</Button>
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
          <Modal opened={editing !== null} onClose={() => setEditing(null)}
            title={editing === 'new' ? t('admin.services.add') : t('admin.services.editTitle')} size="lg">
            {editing !== null && (
              <AccountForm initial={editing === 'new' ? undefined : editing} hooks={q.data.hooks} onDone={(created) => {
                setEditing(null)
                if (created) setToken(created)
              }} />
            )}
          </Modal>
          <Modal opened={token !== null} onClose={() => setToken(null)} title={t('admin.services.tokenTitle')} size="lg"
            closeOnClickOutside={false}>
            {token && <TokenShown token={token.token} hook={token.scope ? hookOf(token.scope) : undefined}
              path={q.data.hooksPath} onClose={() => setToken(null)} />}
          </Modal>
        </>
      )}
    </Stack>
  )
}
