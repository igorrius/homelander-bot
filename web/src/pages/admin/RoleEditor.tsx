import { Accordion, Alert, Anchor, Badge, Box, Button, Checkbox, Grid, Group, List, Loader, Paper, Stack, Table, Tabs, Text, TextInput, Textarea, Title, Tooltip } from '@mantine/core'
import { useMediaQuery } from '@mantine/hooks'
import { notifications } from '@mantine/notifications'
import { IconAlertTriangle, IconSearch, IconTag, IconUserShield } from '@tabler/icons-react'
import { useId, useState, type FormEvent, type ReactNode } from 'react'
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

/** A permission's name and description: a core one's are panel texts (admin.perm.<key>), a module's come from its manifest in the viewer's language. */
function usePermissionText() {
  const { t, i18n } = useTranslation()
  return (p: PermissionDef) => {
    if (p.group !== 'module') return { name: t(`admin.perm.${p.key}.name`), description: t(`admin.perm.${p.key}.description`) }
    return { name: pickText(p.name, i18n.language) || p.key, description: pickText(p.description, i18n.language) || undefined }
  }
}

/** One section of the editor: a catalog group or one module's own permissions, its sensitive ones among them. */
interface Section {
  key: string
  title: string
  perms: PermissionDef[]
}

/** Lower-cased text a search query is matched against: the permission's name and description. */
function matches(text: { name: string; description?: string }, query: string): boolean {
  if (!query) return true
  return `${text.name} ${text.description ?? ''}`.toLocaleLowerCase().includes(query)
}

/**
 * One folded section (spec: role editor, compact sections): its title, how many of its permissions the role has, and a
 * checkbox that ticks or clears every ordinary permission in it the editor may give. Sensitive ones are never ticked in bulk.
 */
function SectionItem({ section, perms, checked, disabled, allowed, onToggle }: {
  section: Section
  perms: PermissionDef[]
  checked(key: string): boolean
  disabled(key: string): boolean
  /** Whether the editor may give the permission at all (what another one implies counts too, so clearing clears it). */
  allowed(key: string): boolean
  onToggle(keys: string[], on: boolean): void
}) {
  const { t } = useTranslation()
  const text = usePermissionText()
  const heading = useId()
  const on = section.perms.filter((p) => checked(p.key)).length
  const bulk = section.perms.filter((p) => !p.risk && allowed(p.key)).map((p) => p.key as string)
  const allOn = bulk.length > 0 && bulk.every(checked)
  const riskyOn = section.perms.filter((p) => p.risk && checked(p.key)).length
  return (
    <Accordion.Item value={section.key}>
      <Group gap={0} wrap="nowrap" pl="md">
        <Checkbox aria-label={t('admin.roles.selectSection', { name: section.title })} checked={allOn}
          indeterminate={!allOn && on > 0} disabled={bulk.length === 0} onChange={() => onToggle(bulk, !allOn)} />
        <Accordion.Control>
          <Group gap="xs" justify="space-between" wrap="nowrap" pr="xs">
            <Text fw={500} id={heading}>{section.title}</Text>
            <Group gap={6} wrap="nowrap">
              {riskyOn > 0 && (
                <Badge color="orange" variant="light" tt="none" leftSection={<IconAlertTriangle size={12} aria-hidden />}>{riskyOn}</Badge>
              )}
              <Text size="sm" c={on > 0 ? 'teal' : 'dimmed'} fw={on > 0 ? 600 : undefined} style={{ whiteSpace: 'nowrap' }}>
                {t('admin.roles.count', { on, total: section.perms.length })}
              </Text>
            </Group>
          </Group>
        </Accordion.Control>
      </Group>
      <Accordion.Panel>
        <Stack gap="sm" role="group" aria-labelledby={heading}>
          {perms.map((p) => {
            const { name, description } = text(p)
            const label = p.risk ? (
              <Group gap={6} component="span">
                <span>{name}</span>
                <Tooltip label={t('admin.roles.riskyWarning')} multiline w={320} withArrow>
                  <Badge color="orange" variant="light" size="sm" leftSection={<IconAlertTriangle size={12} aria-hidden />}>
                    {t('admin.roles.riskyBadge')}
                  </Badge>
                </Tooltip>
              </Group>
            ) : name
            return (
              <Checkbox key={p.key} label={label} aria-label={name} description={description}
                checked={checked(p.key)} disabled={disabled(p.key)} onChange={(e) => onToggle([p.key], e.currentTarget.checked)} />
            )
          })}
        </Stack>
      </Accordion.Panel>
    </Accordion.Item>
  )
}

/** What the role can do, section by section, with its sensitive permissions counted, and the save button. */
function Summary({ sections, has, dirty, saving, locked }: {
  sections: Section[]
  has(key: string): boolean
  dirty: boolean
  saving: boolean
  locked: boolean
}) {
  const { t } = useTranslation()
  const text = usePermissionText()
  const parts = sections.map((s) => ({ ...s, perms: s.perms.filter((p) => has(p.key)) })).filter((s) => s.perms.length > 0)
  const risky = parts.flatMap((s) => s.perms).filter((p) => p.risk).length
  return (
    <Paper withBorder p="md">
      <Stack gap="sm">
        <Title order={3} size="h5">{t('admin.roles.summary')}</Title>
        {parts.length === 0 && <Text size="sm" c="dimmed">{t('admin.roles.summaryEmpty')}</Text>}
        {parts.map((s) => (
          <Stack key={s.key} gap={2}>
            <Text size="xs" c="dimmed" tt="uppercase" fw={600}>{s.title}</Text>
            <List size="sm" spacing={2}>
              {s.perms.map((p) => (
                <List.Item key={p.key} icon={p.risk ? <IconAlertTriangle size={14} color="var(--mantine-color-orange-6)" aria-hidden /> : undefined}>
                  {text(p).name}
                </List.Item>
              ))}
            </List>
          </Stack>
        ))}
        {risky > 0 && (
          <Alert color="orange" icon={<IconAlertTriangle size={18} />} p="xs">
            <Text size="sm" fw={500}>{t('admin.roles.riskyCount', { count: risky })}</Text>
            <Text size="xs">{t('admin.roles.riskyWarning')}</Text>
          </Alert>
        )}
        {dirty && <Text size="sm" c="orange">{t('admin.roles.unsaved')}</Text>}
        <Button type="submit" loading={saving} disabled={locked} fullWidth>{t('common.save')}</Button>
      </Stack>
    </Paper>
  )
}

/**
 * A role's name, description and permissions; a new role when role is undefined. holders is the second tab, if any.
 * Residents (automatic) keeps its name and description and offers only modules' ordinary permissions: the server
 * refuses the core's and the sensitive ones for it.
 */
function RoleForm({ role, catalog, holders }: { role?: Role; catalog: PermissionDef[]; holders?: ReactNode }) {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const me = useMe().data
  const text = usePermissionText()
  const narrow = useMediaQuery('(max-width: 62em)', false, { getInitialValueInEffect: false })
  const create = useCreateRole()
  const update = useUpdateRole(role?.id ?? 0)
  const m = role ? update : create
  const automatic = !!role?.automatic
  const [name, setName] = useState(role?.name ?? '')
  const [description, setDescription] = useState(role?.description ?? '')
  const [query, setQuery] = useState('')
  const [open, setOpen] = useState<string[]>([])
  // The permissions the role grants; what they imply is ticked and greyed out, never sent.
  const [granted, setGranted] = useState(() => new Set(role?.permissions ?? []))
  const implies = new Map(catalog.map((d) => [d.key as string, d.implies]))
  const impliedByOthers = effective([...granted].flatMap((k) => implies.get(k) ?? []), catalog)
  const all = effective(granted, catalog)
  // The server lets an editor change only a role whose rights they hold, and add only permissions they hold.
  const locked = !!role && ![...effective(role.permissions, catalog)].every((p) => can(me, p as PermissionDef['key']))
  const sent = (set: Set<string>) => {
    const implied = effective([...set].flatMap((k) => implies.get(k) ?? []), catalog)
    return catalog.map((d) => d.key as string).filter((k) => set.has(k) && !implied.has(k))
  }
  const dirty = name.trim() !== (role?.name ?? '') || description.trim() !== (role?.description ?? '') ||
    sent(granted).join() !== sent(new Set(role?.permissions ?? [])).join()
  // The four core groups, then every installed module's own permissions, a section per module in catalog order. For
  // Residents only the modules' ordinary permissions.
  const offeredModule = catalog.filter((d) => d.group === 'module' && !(automatic && d.risk))
  const hiddenRisky = automatic && catalog.some((d) => d.group === 'module' && d.risk)
  const modules = [...new Set(offeredModule.map((d) => d.module ?? ''))]
  const sections: Section[] = [
    ...(automatic ? [] : groups.map((g) => ({ key: g, title: t(`admin.roles.groups.${g}`), perms: catalog.filter((d) => d.group === g) }))),
    ...modules.map((code) => {
      const perms = offeredModule.filter((d) => d.module === code)
      return { key: `module:${code}`, title: pickText(perms[0].moduleName, i18n.language) || code, perms }
    }),
  ].filter((s) => s.perms.length > 0)
  const q = query.trim().toLocaleLowerCase()
  const shown = sections.map((s) => ({ section: s, perms: s.perms.filter((p) => matches(text(p), q)) })).filter((s) => s.perms.length > 0)
  const { fields } = useApiErrors(m.error)
  const toggle = (keys: string[], on: boolean) =>
    setGranted((old) => {
      const next = new Set(old)
      for (const k of keys) {
        if (on) next.add(k)
        else next.delete(k)
      }
      return next
    })
  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    // Residents' name and description are fixed: sent as stored, the server keeps them anyway.
    const texts = automatic && role ? { name: role.name, description: role.description } : { name: name.trim(), description: description.trim() }
    m.mutate({ ...texts, permissions: sent(granted) }, {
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
  const permissions = automatic && sections.length === 0 ? (
    <Text c="dimmed">{t(hiddenRisky ? 'admin.roles.residents.noRisky' : 'admin.roles.residents.empty')}</Text>
  ) : (
    <Grid gap="lg" align="flex-start">
      <Grid.Col span={{ base: 12, md: 8 }}>
        <Stack gap="sm">
          {hiddenRisky && <Text size="sm" c="dimmed">{t('admin.roles.residents.noRisky')}</Text>}
          <TextInput leftSection={<IconSearch size={16} aria-hidden />} placeholder={t('admin.roles.search')}
            aria-label={t('admin.roles.search')} value={query} onChange={(e) => setQuery(e.currentTarget.value)} />
          {shown.length === 0 && <Text c="dimmed">{t('admin.roles.noMatch')}</Text>}
          {/* While searching, every section with a match is open; otherwise the ones the editor opened. */}
          <Accordion multiple variant="contained" chevronPosition="right" value={q ? shown.map((s) => s.section.key) : open}
            onChange={(v) => { if (!q) setOpen(v) }}>
            {shown.map(({ section, perms }) => (
              <SectionItem key={section.key} section={section} perms={perms} checked={(k) => all.has(k)}
                disabled={(k) => locked || impliedByOthers.has(k) || !can(me, k as PermissionDef['key'])}
                allowed={(k) => !locked && can(me, k as PermissionDef['key'])} onToggle={toggle} />
            ))}
          </Accordion>
        </Stack>
      </Grid.Col>
      <Grid.Col span={{ base: 12, md: 4 }}>
        <Box style={narrow ? undefined : { position: 'sticky', top: 'var(--mantine-spacing-md)' }}>
          <Summary sections={sections} has={(k) => all.has(k)} dirty={dirty} saving={m.isPending} locked={locked} />
        </Box>
      </Grid.Col>
    </Grid>
  )
  return (
    <form onSubmit={onSubmit}>
      <Stack>
        {automatic && <Alert color="blue">{t('admin.roles.residents.hint')}</Alert>}
        {locked && <Alert color="gray">{t('admin.roles.locked')}</Alert>}
        {!automatic && (
          <Group grow align="flex-start" wrap="wrap">
            <TextInput label={t('admin.roles.name')} value={name} onChange={(e) => setName(e.currentTarget.value)} error={fields.name}
              disabled={locked} miw={220} />
            <Textarea label={t('admin.roles.descriptionField')} value={description} onChange={(e) => setDescription(e.currentTarget.value)}
              error={fields.description} disabled={locked} autosize minRows={1} miw={220} />
          </Group>
        )}
        {holders ? (
          <Tabs defaultValue="permissions" keepMounted={false}>
            <Tabs.List mb="md">
              <Tabs.Tab value="permissions">{t('admin.roles.tabs.permissions')}</Tabs.Tab>
              <Tabs.Tab value="holders">{t('admin.roles.tabs.holders')}</Tabs.Tab>
            </Tabs.List>
            <Tabs.Panel value="permissions">{permissions}</Tabs.Panel>
            <Tabs.Panel value="holders">{holders}</Tabs.Panel>
          </Tabs>
        ) : permissions}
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

/** Who holds Residents: every resident, counted, never listed (they may be hundreds). */
function ResidentsHolders({ count }: { count: number }) {
  const { t } = useTranslation()
  return <Text>{t('admin.roles.residents.holders', { count })}</Text>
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
  // Who holds the role is a list of people: only for a viewer who may see people. Residents only counts them, as the
  // list of roles does for every staff member.
  const mayView = can(me, 'people.view')
  const holders = role.automatic ? <ResidentsHolders count={role.holders} /> : <RoleHolders id={role.id} />
  return (
    <Stack>
      {back}
      <PageHeader icon={IconUserShield} title={roleName(t, role)} />
      <RoleLabel role={role} />
      {role.system && !role.automatic ? (
        <Tabs defaultValue="permissions" keepMounted={false}>
          <Tabs.List mb="md">
            <Tabs.Tab value="permissions">{t('admin.roles.tabs.permissions')}</Tabs.Tab>
            {mayView && <Tabs.Tab value="holders">{t('admin.roles.tabs.holders')}</Tabs.Tab>}
          </Tabs.List>
          <Tabs.Panel value="permissions"><Text>{t('admin.roles.system')}</Text></Tabs.Panel>
          {mayView && <Tabs.Panel value="holders">{holders}</Tabs.Panel>}
        </Tabs>
      ) : <RoleForm key={role.id} role={role} catalog={catalog.data} holders={mayView || role.automatic ? holders : undefined} />}
    </Stack>
  )
}
