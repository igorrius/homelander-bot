import { Alert, Anchor, Button, Checkbox, Group, Loader, Paper, Stack, Table, Tabs, Text, TextInput, Textarea, Title } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { IconAlertTriangle, IconTag, IconUserShield } from '@tabler/icons-react'
import { useId, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useParams } from 'react-router'
import { useLabels } from '../../api/chats'
import { pickText } from '../../api/installedModules'
import { useMe } from '../../api/public'
import { useCreateRole, usePermissionCatalog, useRoleHolders, useRoles, useUpdateRole } from '../../api/roles'
import type { PermissionDef, Role } from '../../api/types'
import { BackLink } from '../../components/BackLink'
import { PageHeader } from '../../components/PageHeader'
import { PageLink } from '../../components/PageLink'
import { errorText, fieldErrors, useApiErrors } from '../../lib/errors'
import { can, effective, roleName } from '../../lib/permissions'
import { StatusBadge } from './StatusBadge'

/** The catalog's groups, in the order the editor shows them. */
const groups = ['people', 'communication', 'work', 'system'] as const

/**
 * A permission's name and description: a core one's are panel texts (admin.perm.<key>), a module's come from its
 * manifest in the viewer's language. Among the sensitive ones a module's permission is prefixed with its module's name.
 */
function usePermissionText() {
  const { t, i18n } = useTranslation()
  return (p: PermissionDef, withModule = false) => {
    if (p.group !== 'module') return { name: t(`admin.perm.${p.key}.name`), description: t(`admin.perm.${p.key}.description`) }
    const name = pickText(p.name, i18n.language) || p.key
    return {
      name: withModule ? t('admin.roles.modulePermission', { module: pickText(p.moduleName, i18n.language) || p.module, name }) : name,
      description: pickText(p.description, i18n.language) || undefined,
    }
  }
}

/** One block of permissions under a heading: a catalog group, a module, or the sensitive permissions apart. */
function PermissionBlock({ title, perms, checked, disabled, onToggle, warning }: {
  title: string
  perms: PermissionDef[]
  checked(key: string): boolean
  disabled(key: string): boolean
  onToggle(key: string, on: boolean): void
  warning?: string
}) {
  const text = usePermissionText()
  const heading = useId()
  const body = (
    <Stack gap="sm" role="group" aria-labelledby={heading}>
      <Group gap={6}>
        {warning && <IconAlertTriangle size={18} color="var(--mantine-color-orange-6)" aria-hidden />}
        <Title order={3} size="h5" id={heading}>{title}</Title>
      </Group>
      {warning && <Text size="sm" c="dimmed">{warning}</Text>}
      {perms.map((p) => {
        const { name, description } = text(p, !!warning)
        return (
          <Checkbox key={p.key} label={name} description={description}
            checked={checked(p.key)} disabled={disabled(p.key)} onChange={(e) => onToggle(p.key, e.currentTarget.checked)} />
        )
      })}
    </Stack>
  )
  return warning ? <Paper withBorder p="md" style={{ borderColor: 'var(--mantine-color-orange-4)' }}>{body}</Paper> : body
}

/** A role's name, description and permissions; a new role when role is undefined. */
function RoleForm({ role, catalog }: { role?: Role; catalog: PermissionDef[] }) {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const me = useMe().data
  const create = useCreateRole()
  const update = useUpdateRole(role?.id ?? 0)
  const m = role ? update : create
  const [name, setName] = useState(role?.name ?? '')
  const [description, setDescription] = useState(role?.description ?? '')
  // The permissions the role grants; what they imply is ticked and greyed out, never sent.
  const [granted, setGranted] = useState(() => new Set(role?.permissions ?? []))
  const implies = new Map(catalog.map((d) => [d.key as string, d.implies]))
  const impliedByOthers = effective([...granted].flatMap((k) => implies.get(k) ?? []), catalog)
  const all = effective(granted, catalog)
  // The server lets an editor change only a role whose rights they hold, and add only permissions they hold.
  const locked = !!role && ![...effective(role.permissions, catalog)].every((p) => can(me, p as PermissionDef['key']))
  // Every installed module's own permissions, a block per module in catalog order (by module code).
  const modules = [...new Set(catalog.filter((d) => d.group === 'module').map((d) => d.module ?? ''))]
  const { fields } = useApiErrors(m.error)
  const toggle = (key: string, on: boolean) =>
    setGranted((old) => {
      const next = new Set(old)
      if (on) next.add(key)
      else next.delete(key)
      return next
    })
  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    const permissions = catalog.map((d) => d.key as string).filter((k) => granted.has(k) && !impliedByOthers.has(k))
    m.mutate({ name: name.trim(), description: description.trim(), permissions }, {
      onSuccess: (saved) => {
        notifications.show({ message: t('common.saved'), color: 'green' })
        if (!role) navigate(`/admin/roles/${saved.id}`, { replace: true })
      },
      onError: (err) => {
        const f = fieldErrors(t, err)
        if (!f.name && !f.description) notifications.show({ message: f.permissions ?? errorText(t, err), color: 'red' })
      },
    })
  }
  const block = (key: string, title: string, perms: PermissionDef[], warning?: string) => (
    <PermissionBlock key={key} title={title} perms={perms} warning={warning} checked={(k) => all.has(k)}
      disabled={(k) => locked || impliedByOthers.has(k) || !can(me, k as PermissionDef['key'])} onToggle={toggle} />
  )
  return (
    <form onSubmit={onSubmit}>
      <Stack>
        {locked && <Alert color="gray">{t('admin.roles.locked')}</Alert>}
        <TextInput label={t('admin.roles.name')} value={name} onChange={(e) => setName(e.currentTarget.value)} error={fields.name}
          disabled={locked} />
        <Textarea label={t('admin.roles.descriptionField')} value={description} onChange={(e) => setDescription(e.currentTarget.value)}
          error={fields.description} disabled={locked} autosize minRows={2} />
        {groups.map((g) => block(g, t(`admin.roles.groups.${g}`), catalog.filter((d) => d.group === g && !d.risk)))}
        {modules.map((code) => {
          const perms = catalog.filter((d) => d.group === 'module' && d.module === code)
          const plain = perms.filter((d) => !d.risk)
          return plain.length > 0 && block(`module:${code}`, pickText(perms[0].moduleName, i18n.language) || code, plain)
        })}
        {block('risky', t('admin.roles.risky'), catalog.filter((d) => d.risk), t('admin.roles.riskyWarning'))}
        <Group justify="flex-end">
          <Button type="submit" loading={m.isPending} disabled={locked}>{t('common.save')}</Button>
        </Group>
      </Stack>
    </form>
  )
}

/** Everyone who holds the role, each linking to their card. */
function RoleHolders({ id }: { id: number }) {
  const { t } = useTranslation()
  const holders = useRoleHolders(id)
  if (holders.isPending) return <Loader />
  if (holders.isError) return <Alert color="red">{errorText(t, holders.error)}</Alert>
  if (holders.data.length === 0) return <Text c="dimmed">{t('admin.roles.noHolders')}</Text>
  return (
    <Table>
      <Table.Tbody>
        {holders.data.map((h) => (
          <Table.Tr key={h.id}>
            <Table.Td><Anchor component={Link} to={`/admin/users/${h.id}`}>{h.name}</Anchor></Table.Td>
            <Table.Td>{h.status !== 'active' && <StatusBadge status={h.status} />}</Table.Td>
          </Table.Tr>
        ))}
      </Table.Tbody>
    </Table>
  )
}

/** The label the system keeps on the role's holders (spec §3.1), linking to the labels. */
function RoleLabel({ role }: { role: Role }) {
  const { t } = useTranslation()
  const labels = useLabels(role.labelId != null)
  if (role.labelId == null) return null
  const name = labels.data?.find((l) => l.id === role.labelId)?.name ?? roleName(t, role)
  return (
    <Stack gap={2}>
      <Group gap={6}>
        <IconTag size={16} aria-hidden />
        <Text size="sm">{t('admin.roles.label')}:</Text>
        <PageLink to="/admin/chats/labels" size="sm" fw={500}>{name}</PageLink>
      </Group>
      <Text size="xs" c="dimmed">{t('admin.roles.labelHint')}</Text>
    </Stack>
  )
}

/** A role's page (/admin/roles/:id) or a new role (/admin/roles/new). */
export function RoleEditor() {
  const { t } = useTranslation()
  const param = useParams().id
  const id = param === undefined ? null : Number(param)
  const me = useMe().data
  const roles = useRoles()
  const catalog = usePermissionCatalog()
  const role = id === null ? undefined : roles.data?.find((r) => r.id === id)
  const back = <BackLink to="/admin/roles">{t('admin.roles.title')}</BackLink>
  if (roles.isPending || catalog.isPending) return <Loader />
  if (roles.isError || catalog.isError) return <Alert color="red">{errorText(t, roles.error ?? catalog.error)}</Alert>
  if (id === null) {
    return (
      <Stack>
        {back}
        <PageHeader icon={IconUserShield} title={t('admin.roles.add')} />
        <RoleForm catalog={catalog.data} />
      </Stack>
    )
  }
  if (!role) return <Stack>{back}<Alert color="red">{t('errors.not_found')}</Alert></Stack>
  return (
    <Stack>
      {back}
      <PageHeader icon={IconUserShield} title={roleName(t, role)} />
      <RoleLabel role={role} />
      <Tabs defaultValue="permissions" keepMounted={false}>
        <Tabs.List mb="md">
          <Tabs.Tab value="permissions">{t('admin.roles.tabs.permissions')}</Tabs.Tab>
          {can(me, 'people.view') && <Tabs.Tab value="holders">{t('admin.roles.tabs.holders')}</Tabs.Tab>}
        </Tabs.List>
        <Tabs.Panel value="permissions">
          {role.system ? <Text>{t('admin.roles.system')}</Text> : <RoleForm key={role.id} role={role} catalog={catalog.data} />}
        </Tabs.Panel>
        {can(me, 'people.view') && (
          <Tabs.Panel value="holders">
            <RoleHolders id={role.id} />
          </Tabs.Panel>
        )}
      </Tabs>
    </Stack>
  )
}
