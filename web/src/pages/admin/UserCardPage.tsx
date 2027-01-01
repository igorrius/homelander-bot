import { ActionIcon, Alert, Anchor, Badge, Box, Breadcrumbs, Button, Card, Checkbox, Code, Grid, Group, List, Loader, NavLink, Select, Stack, Table, Text, Textarea, TextInput, Title, Tooltip } from '@mantine/core'
import { useMediaQuery } from '@mantine/hooks'
import { IconCar, IconPaw, IconChevronRight, IconGavel, IconHistory, IconHome, IconId, IconLock, IconMessages, IconPencil, IconShieldLock, IconTrash, type Icon } from '@tabler/icons-react'
import { notifications } from '@mantine/notifications'
import { Fragment, useEffect, useState, type FormEvent, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useLocation, useParams, useSearchParams } from 'react-router'
import { useMe } from '../../api/public'
import {
  useAddResidency, useDeleteResidency, usePatchUser, useRevokeGrant, useSetGrantScopes, useStatuses, useUnlinkChannel, useUpdateResidency, useUserCard,
  type UserPatch,
} from '../../api/admin'
import { useRoles } from '../../api/roles'
import type { AdminUser, Residency, UserCard } from '../../api/types'
import { BackLink } from '../../components/BackLink'
import { CountBadge } from '../../components/CountBadge'
import { ConfirmButton } from '../../components/ConfirmButton'
import { errorText, useApiErrors } from '../../lib/errors'
import { formatDateTime, fullName } from '../../lib/format'
import { useLanguageName, useLanguages } from '../../lib/languages'
import { useLocalized } from '../../lib/localized'
import { adminRoleKey, can, coversRoles, holdsRole } from '../../lib/permissions'
import { useLabels } from '../../api/chats'
import { AuditTable } from './AuditTable'
import { PenaltyPager } from './PenaltyPager'
import { IssueButton } from './PenaltyPersonPage'
import { PenaltyTable } from './PenaltyTable'
import { VehicleList } from './VehiclesAdminPage'
import { PetList } from './PetsAdminPage'
import { useAdminPets } from '../../api/pets'
import { useAdminVehicles } from '../../api/vehicles'
import { useModuleEnabled } from '../../api/modules'
import { useUserPenalties } from '../../api/penalties'
import { usePersonNote, useSetPersonNote } from '../../api/personNotes'
import { LabelBadges } from './LabelBadges'
import { LabelsModal } from './LabelsModal'
import { ResidencyEditor } from './ResidencyEditor'
import { premiseLabel, premisePlace } from '../../lib/premises'
import { Copy, UserControls, UserSummary } from './UserSummary'
import { UserConsents } from './UserConsents'
import { pickText } from '../../api/installedModules'
import { type MyPage, useRecordPages } from '../../api/modulePages'
import { RecordSection } from '../../components/modulePage/RecordSections'
import { pageIcon } from '../../components/modulePage/pageKit'

function useSaved() {
  const { t } = useTranslation()
  return () => notifications.show({ message: t('common.saved'), color: 'green' })
}

function Details({ user, readOnly }: { user: AdminUser; readOnly: boolean }) {
  const { t } = useTranslation()
  const patch = usePatchUser(user.id)
  const saved = useSaved()
  const [firstName, setFirstName] = useState(user.firstName)
  const [lastName, setLastName] = useState(user.lastName)
  const [phone, setPhone] = useState(user.phone)
  const [locale, setLocale] = useState(user.locale)
  const enabled = useLanguages()
  const languageName = useLanguageName()
  // A language the community turned off still shows while it is the person's.
  const languages = enabled.includes(user.locale as never) || !user.locale ? enabled : [...enabled, user.locale]
  const { message, fields } = useApiErrors(patch.error)
  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    const body: UserPatch = {}
    if (firstName.trim() !== user.firstName) body.firstName = firstName.trim()
    if (lastName.trim() !== user.lastName) body.lastName = lastName.trim()
    if (phone.trim() !== user.phone) body.phone = phone.trim()
    if (locale !== user.locale) body.locale = locale
    if (Object.keys(body).length > 0) patch.mutate(body, { onSuccess: saved })
  }
  return (
    <Card withBorder>
      <form onSubmit={onSubmit}>
        <Stack>
          <Title order={3} size="h4">{t('admin.user.details')}</Title>
          <Group grow align="flex-start">
            <TextInput label={t('register.firstName')} value={firstName} onChange={(e) => setFirstName(e.currentTarget.value)} error={fields.firstName}
              readOnly={readOnly} />
            <TextInput label={t('register.lastName')} value={lastName} onChange={(e) => setLastName(e.currentTarget.value)} error={fields.lastName}
              readOnly={readOnly} />
          </Group>
          <Group grow align="flex-start">
            {/* A masked phone (no people.contacts) is shown as it came and sent back only when changed. */}
            <TextInput label={t('register.phone')} type="tel" value={phone} onChange={(e) => setPhone(e.currentTarget.value)} error={fields.phone}
              readOnly={readOnly} description={user.hasTelegram && !readOnly ? t('admin.user.phoneLocked') : undefined} />
            <Select label={t('admin.user.locale')} value={locale} onChange={(v) => v && setLocale(v)} allowDeselect={false}
              data={languages.map((l) => ({ value: l, label: languageName(l) }))} error={fields.locale} readOnly={readOnly} />
          </Group>
          {message && <Alert color="red">{message}</Alert>}
          {!readOnly && (
            <Group>
              <Button type="submit" loading={patch.isPending}>
                {t('admin.user.saveDetails')}
              </Button>
            </Group>
          )}
        </Stack>
      </form>
    </Card>
  )
}

/** Staff note about the person (people.notes): free text the person never sees, found by the people search. */
const noteMax = 4000

function StaffNote({ userId }: { userId: number }) {
  const { t, i18n } = useTranslation()
  const note = usePersonNote(userId, true)
  const save = useSetPersonNote(userId)
  const saved = useSaved()
  const [body, setBody] = useState<string | null>(null)
  if (note.isPending) return <Loader size="sm" />
  if (note.isError) return <Alert color="red">{errorText(t, note.error)}</Alert>
  const value = body ?? note.data.body
  const changed = value.trim() !== note.data.body
  const tooLong = value.trim().length > noteMax
  const { updatedAt, updatedBy } = note.data
  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    if (changed && !tooLong) save.mutate(value, { onSuccess: () => { setBody(null); saved() } })
  }
  return (
    <Card withBorder>
      <form onSubmit={onSubmit}>
        <Stack gap="sm">
          <Group gap="xs">
            <IconLock size={18} aria-hidden />
            <Title order={3} size="h4">{t('admin.user.note.title')}</Title>
          </Group>
          <Textarea aria-label={t('admin.user.note.title')} placeholder={t('admin.user.note.placeholder')} autosize minRows={3} maxRows={12}
            value={value} onChange={(e) => setBody(e.currentTarget.value)}
            error={tooLong ? t('admin.user.note.tooLong', { max: noteMax }) : undefined} />
          <Text size="xs" c="dimmed">{t('admin.user.note.hint')}</Text>
          {updatedAt && (
            <Text size="xs" c="dimmed">
              {t('admin.user.note.changed', { at: formatDateTime(updatedAt, i18n.language), name: updatedBy?.name || '—' })}
            </Text>
          )}
          {save.error && <Alert color="red">{errorText(t, save.error)}</Alert>}
          <Group>
            <Button type="submit" loading={save.isPending} disabled={!changed || tooLong}>{t('admin.user.note.save')}</Button>
          </Group>
        </Stack>
      </form>
    </Card>
  )
}

function Labels({ card, readOnly }: { card: UserCard; readOnly: boolean }) {
  const { t } = useTranslation()
  const labels = useLabels()
  const [editing, setEditing] = useState(false)
  return (
    <Card withBorder>
      <Stack gap="sm">
        <Group justify="space-between">
          <Title order={3} size="h4">{t('admin.user.labels')}</Title>
          {!readOnly && <Button size="xs" variant="default" onClick={() => setEditing(true)}>{t('admin.user.editLabels')}</Button>}
        </Group>
        <LabelBadges ids={card.labelIds} labels={labels.data ?? []} empty={t('admin.user.noLabels')} />
        <Text size="xs" c="dimmed">{t('admin.user.labelsHint')}</Text>
      </Stack>
      {editing && (
        <LabelsModal target={{ type: 'user', id: card.user.id }} current={card.labelIds} title={t('admin.user.editLabels')}
          onClose={() => setEditing(false)} />
      )}
    </Card>
  )
}

function Channels({ card, readOnly }: { card: UserCard; readOnly: boolean }) {
  const { t, i18n } = useTranslation()
  const unlink = useUnlinkChannel(card.user.id)
  const saved = useSaved()
  return (
    <Card withBorder>
      <Stack>
        <Title order={3} size="h4">{t('admin.user.channels')}</Title>
        {card.channels.length === 0 ? (
          <Text c="dimmed">{t('admin.user.noChannels')}</Text>
        ) : (
          card.channels.map((c) => (
            <Group key={c.id} justify="space-between">
              <Group gap="xs">
                <Badge variant="light">{t(`admin.user.channelType.${c.type}`, { defaultValue: c.type })}</Badge>
                {c.username && <Text>{`@${c.username}`}</Text>}
                <Text size="sm" c="dimmed">
                  {formatDateTime(c.linkedAt, i18n.language)}
                </Text>
              </Group>
              {!readOnly && card.user.source !== 'bootstrap' && (
                <ConfirmButton size="xs" color="red" variant="light" loading={unlink.isPending} message={t('admin.user.unlinkHint')}
                  onConfirm={() => unlink.mutate(c.id, { onSuccess: saved })}>
                  {t('admin.user.unlink')}
                </ConfirmButton>
              )}
            </Group>
          ))
        )}
        {unlink.error && <Alert color="red">{errorText(t, unlink.error)}</Alert>}
      </Stack>
    </Card>
  )
}

/** AI agents the user connected through MCP, each revocable. */
function Agents({ card }: { card: UserCard }) {
  const { t, i18n } = useTranslation()
  const revoke = useRevokeGrant(card.user.id)
  const setScopes = useSetGrantScopes(card.user.id)
  const saved = useSaved()
  const grants = card.mcpGrants ?? []
  return (
    <Card withBorder>
      <Stack>
        <Title order={3} size="h4">{t('admin.user.agents.title')}</Title>
        {grants.length === 0 ? (
          <Text c="dimmed">{t('admin.user.agents.none')}</Text>
        ) : (
          grants.map((g) => (
            <Group key={g.id} justify="space-between" wrap="nowrap">
              <Stack gap={4}>
                <Text fw={500}>{g.clientName}</Text>
                <Text size="sm" c="dimmed">
                  {t('admin.user.agents.connected', { at: formatDateTime(g.createdAt, i18n.language) })}
                  {' · '}
                  {g.lastUsedAt ? t('admin.user.agents.lastUsed', { at: formatDateTime(g.lastUsedAt, i18n.language) }) : t('admin.user.agents.neverUsed')}
                </Text>
                {/* Only what the agent has is shown: unticking narrows at once; widening needs a new consent. */}
                {(g.scopes ?? []).map((s) => (
                  <Checkbox key={s} size="xs" label={t(`oauth.scope.${s}`)} checked disabled={s === 'read' || setScopes.isPending}
                    onChange={() => setScopes.mutate({ grantId: g.id, scopes: g.scopes.filter((x) => x !== s) }, { onSuccess: saved })} />
                ))}
                {(g.scopes ?? []).length > 1 && <Text size="xs" c="dimmed">{t('admin.user.agents.scopesHint')}</Text>}
              </Stack>
              <ConfirmButton size="xs" color="red" variant="light" loading={revoke.isPending}
                message={t('admin.user.agents.revokeConfirm', { client: g.clientName })} onConfirm={() => revoke.mutate(g.id, { onSuccess: saved })}>
                {t('admin.user.agents.revoke')}
              </ConfirmButton>
            </Group>
          ))
        )}
        {revoke.error && <Alert color="red">{errorText(t, revoke.error)}</Alert>}
        {setScopes.error && <Alert color="red">{errorText(t, setScopes.error)}</Alert>}
      </Stack>
    </Card>
  )
}

/** One line of code or a URL with a copy button. */
function CopyLine({ value, label }: { value: string; label: string }) {
  return (
    <Group gap={4} wrap="nowrap">
      <Code style={{ overflowWrap: 'anywhere' }}>{value}</Code>
      <Copy value={value} label={label} />
    </Group>
  )
}

/** On the admin's own card: how to connect Claude (or Claude Code) to this server's MCP endpoint. */
function ConnectAgent({ user }: { user: AdminUser }) {
  const { t } = useTranslation()
  const url = `${window.location.origin}/mcp`
  return (
    <Card withBorder>
      <Stack gap="sm">
        <Title order={3} size="h4">{t('admin.user.connect.title')}</Title>
        {!user.isMcp && <Alert color="yellow">{t('admin.user.connect.turnOnFirst')}</Alert>}
        <Text size="sm">{t('admin.user.connect.url')}</Text>
        <CopyLine value={url} label={t('admin.user.connect.copyUrl')} />
        <Text size="sm" fw={600}>{t('admin.user.connect.claudeTitle')}</Text>
        <List type="ordered" size="sm" spacing={4}>
          <List.Item>{t('admin.user.connect.step1')}</List.Item>
          <List.Item>{t('admin.user.connect.step2')}</List.Item>
          <List.Item>{t('admin.user.connect.step3')}</List.Item>
        </List>
        <Text size="sm" fw={600}>{t('admin.user.connect.chatgptTitle')}</Text>
        <List type="ordered" size="sm" spacing={4}>
          <List.Item>{t('admin.user.connect.chatgpt1')}</List.Item>
          <List.Item>{t('admin.user.connect.chatgpt2')}</List.Item>
          <List.Item>{t('admin.user.connect.chatgpt3')}</List.Item>
        </List>
        <Text size="sm" fw={600}>{t('admin.user.connect.codeTitle')}</Text>
        <CopyLine value={`claude mcp add --transport http homelander ${url}`} label={t('admin.user.connect.copyCommand')} />
        <Anchor href="https://github.com/igorrius/homelander-bot/blob/main/docs/mcp.md" target="_blank" rel="noopener noreferrer" size="sm">
          {t('admin.user.connect.docs')}
        </Anchor>
      </Stack>
    </Card>
  )
}

function Residencies({ card, readOnly }: { card: UserCard; readOnly: boolean }) {
  const { t } = useTranslation()
  const text = useLocalized()
  const statuses = useStatuses()
  const add = useAddResidency(card.user.id)
  const update = useUpdateResidency()
  const remove = useDeleteResidency()
  const saved = useSaved()
  const [editing, setEditing] = useState<number | 'new' | null>(null)
  const lists = { statuses: statuses.data ?? [] }
  const done = () => {
    setEditing(null)
    saved()
  }
  const row = (r: Residency) =>
    editing === r.id ? (
      <Table.Tr key={r.id}>
        <Table.Td colSpan={4}>
          <ResidencyEditor {...lists} initial={{ premiseId: r.premiseId, statusId: r.statusId, premise: { id: r.premiseId, houseId: r.houseId, houseName: r.houseName, number: r.number, type: r.type } }} busy={update.isPending} error={update.error}
            onSave={(v) => update.mutate({ id: r.id, ...v }, { onSuccess: done })} onCancel={() => setEditing(null)} />
        </Table.Td>
      </Table.Tr>
    ) : (
      <Table.Tr key={r.id}>
        <Table.Td>{r.houseName || t('premise.common')}</Table.Td>
        <Table.Td>
          <Anchor component={Link} to={`/admin/premises/${r.premiseId}`}>{premiseLabel(t, r)}</Anchor>
        </Table.Td>
        <Table.Td>
          {text(r.statusNames)}
          {r.proxyStatusNames && (
            <Tooltip label={t('premise.proxyHint')} withArrow>
              <Badge ml="xs" variant="light" color="grape" size="sm" radius="sm" data-testid={`proxy-status-${r.id}`}>
                {t('premise.proxyStatus', { status: text(r.proxyStatusNames) })}
              </Badge>
            </Tooltip>
          )}
        </Table.Td>
        <Table.Td>
          {!readOnly && <Group gap="xs" justify="flex-end" wrap="nowrap">
            <ActionIcon variant="subtle" aria-label={t('admin.user.editResidency')} onClick={() => {
              update.reset()
              setEditing(r.id)
            }}>
              <IconPencil size={16} />
            </ActionIcon>
            <ConfirmButton size="xs" variant="subtle" color="red" aria-label={t('admin.user.removeResidency')} title={t('admin.user.removeResidency')}
              message={t('admin.user.removeResidencyConfirm', { place: premisePlace(t, r) })} onConfirm={() => remove.mutate(r.id, { onSuccess: saved })}>
              <IconTrash size={16} />
            </ConfirmButton>
          </Group>}
        </Table.Td>
      </Table.Tr>
    )
  return (
    <Card withBorder>
      <Stack>
        <Group justify="space-between">
          <Title order={3} size="h4">{t('admin.user.residencies')}</Title>
          {!readOnly && editing !== 'new' && (
            <Button size="xs" variant="light" onClick={() => {
              add.reset()
              setEditing('new')
            }}>
              {t('admin.user.addResidency')}
            </Button>
          )}
        </Group>
        <Table.ScrollContainer minWidth={440}>
        <Table aria-label={t('admin.user.residencies')}>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>{t('admin.premises.house')}</Table.Th>
              <Table.Th>{t('admin.user.premise')}</Table.Th>
              <Table.Th>{t('admin.user.residencyStatus')}</Table.Th>
              <Table.Th />
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>{card.residencies.map(row)}</Table.Tbody>
        </Table>
        </Table.ScrollContainer>
        {card.residencies.length === 0 && editing !== 'new' && <Text c="dimmed">{t('admin.user.noResidencies')}</Text>}
        {editing === 'new' && (
          <ResidencyEditor {...lists} busy={add.isPending} error={add.error} onSave={(v) => add.mutate(v, { onSuccess: done })} onCancel={() => setEditing(null)} />
        )}
        {remove.error && <Alert color="red">{errorText(t, remove.error)}</Alert>}
      </Stack>
    </Card>
  )
}

/** The sections of the card, in the order of the menu: the person's own data first, then what modules add. */
const sections = ['details', 'apartments', 'channels', 'consents', 'history', 'vehicles', 'pets', 'penalties'] as const
type CoreSection = (typeof sections)[number]
/** A section is one of the card's own, or a module page drawn on person cards ("m:<module>:<page>"). */
type Section = CoreSection | `m:${string}`
const moduleSections: readonly Section[] = ['vehicles', 'pets', 'penalties']
const isModuleSection = (s: Section) => moduleSections.includes(s) || s.startsWith('m:')
const pageSection = (p: MyPage): Section => `m:${p.module}:${p.name}`

const sectionIcons: Record<CoreSection, typeof IconId> = {
  details: IconId,
  apartments: IconHome,
  channels: IconMessages,
  consents: IconShieldLock,
  history: IconHistory,
  vehicles: IconCar,
  pets: IconPaw,
  penalties: IconGavel,
}

type NavItem = { key: Section; count?: number; label?: string; icon?: Icon }

/**
 * The card's sections as a vertical menu: it holds any number of them (modules keep adding more), every count stays
 * in sight, and nothing scrolls sideways. Each item is a link, so a section opens in a new tab and keeps its address.
 */
function SectionNav({ items, active, hrefFor, drill }: { items: NavItem[]; active: Section | null; hrefFor: (s: Section) => string; drill: boolean }) {
  const { t } = useTranslation()
  const groups = [
    { label: null, items: items.filter((it) => !isModuleSection(it.key)) },
    { label: t('admin.user.sectionGroups.modules'), items: items.filter((it) => isModuleSection(it.key)) },
  ].filter((g) => g.items.length > 0)
  return (
    <Card p="xs" component="nav" aria-label={t('admin.user.sectionsNav')}>
      <Stack gap="sm">
        {groups.map((g, i) => (
          <Stack key={g.label ?? i} gap={2}>
            {g.label && (
              <Text size="xs" fw={600} c="dimmed" tt="uppercase" px="sm" pt={4} pb={4}>
                {g.label}
              </Text>
            )}
            {g.items.map((it) => {
              const Icon = it.icon ?? sectionIcons[it.key as CoreSection]
              return (
                <NavLink
                  key={it.key}
                  component={Link}
                  to={hrefFor(it.key)}
                  // Side by side, switching sections replaces the address; on a phone, Back returns to the menu.
                  replace={!drill}
                  label={it.label ?? t(`admin.user.tabs.${it.key}`)}
                  leftSection={<Icon size={18} stroke={1.6} />}
                  rightSection={(it.count !== undefined || drill) && (
                    <Group gap={6} wrap="nowrap">
                      {it.count !== undefined && <Count n={it.count} />}
                      {drill && <IconChevronRight size={16} stroke={1.6} aria-hidden />}
                    </Group>
                  )}
                  active={it.key === active}
                  aria-current={it.key === active ? 'page' : undefined}
                />
              )
            })}
          </Stack>
        ))}
      </Stack>
    </Card>
  )
}

function Count({ n }: { n: number }) {
  return (
    <CountBadge size="xs" variant="light" n={n} />
  )
}

export function UserCardPage() {
  const { t, i18n } = useTranslation()
  const id = Number(useParams().id)
  const card = useUserCard(id)
  const me = useMe()
  const roles = useRoles()
  // Each section and button follows the route it calls (the server's access table).
  const penaltiesOn = useModuleEnabled('penalties') === true && can(me.data, 'penalties.manage')
  const vehiclesOn = useModuleEnabled('vehicles') === true && can(me.data, 'vehicles.manage')
  const consentsOn = can(me.data, 'privacy.manage')
  const notesOn = can(me.data, 'people.notes')
  const [penaltyPage, setPenaltyPage] = useState(1)
  const penalties = useUserPenalties(id, penaltiesOn, penaltyPage)
  // Only the count, for the menu; the section loads its own list.
  const vehicles = useAdminVehicles({ userId: id, limit: 1 }, vehiclesOn)
  const petsOn = useModuleEnabled('pets') === true && can(me.data, 'pets.manage')
  const pets = useAdminPets({ userId: id, limit: 1 }, petsOn)
  // Wide screens show the menu and the open section side by side; phones show the menu, then a section on its own.
  const wide = useMediaQuery('(min-width: 62em)', true, { getInitialValueInEffect: false })
  const [params] = useSearchParams()
  const { pathname } = useLocation()
  const raw = params.get('tab')
  // Module pages that add a section to person cards (staff only; the server checks the module permission).
  const modulePages = useRecordPages('person')
  const on = (s: Section) => (s === 'vehicles' ? vehiclesOn : s === 'pets' ? petsOn : s === 'penalties' ? penaltiesOn : s === 'consents' ? consentsOn : true)
  const known = (r: string) => (sections as readonly string[]).includes(r) ? on(r as Section) : modulePages.some((p) => pageSection(p) === r)
  const chosen: Section | null = raw && known(raw) ? (raw as Section) : null
  // A phone with no section chosen (or an unknown one) shows the menu; a wide screen opens the details.
  const tab: Section | null = chosen ?? (wide || raw ? 'details' : null)
  const hrefFor = (s: Section) => {
    const next = new URLSearchParams(params)
    next.set('tab', s)
    return `${pathname}?${next.toString()}`
  }
  const menuHref = (() => {
    const next = new URLSearchParams(params)
    next.delete('tab')
    const q = next.toString()
    return q ? `${pathname}?${q}` : pathname
  })()
  // On a phone a section opens at its top, not where the menu was scrolled to.
  useEffect(() => {
    if (!wide) window.scrollTo?.({ top: 0 })
  }, [wide, tab])
  if (card.isPending) return <Loader />
  if (card.isError) return <Alert color="red">{errorText(t, card.error)}</Alert>
  const { user } = card.data
  // Changing the person needs people.manage and rights that cover every permission of their roles.
  const readOnly = !can(me.data, 'people.manage') || !coversRoles(me.data, user, roles.data)
  const administrator = holdsRole(user, adminRoleKey)
  const tg = card.data.channels.find((c) => c.type === 'telegram')
  const detailsKey = [user.firstName, user.lastName, user.phone, user.locale].join('|')
  const navItems: NavItem[] = [
    { key: 'details' },
    { key: 'apartments', count: card.data.residencies.length },
    { key: 'channels', count: card.data.channels.length },
    ...(consentsOn ? [{ key: 'consents' as const }] : []),
    { key: 'history' },
    ...(vehiclesOn ? [{ key: 'vehicles' as const, count: vehicles.data?.total }] : []),
    ...(petsOn ? [{ key: 'pets' as const, count: pets.data?.total }] : []),
    ...(penaltiesOn ? [{ key: 'penalties' as const, count: penalties.data?.total }] : []),
    ...modulePages.map((p) => ({ key: pageSection(p), label: pickText(p.title, i18n.language) || p.name, icon: pageIcon(p.icon, p.iconNodes) })),
  ]
  const sectionTitle = (s: Section) => navItems.find((it) => it.key === s)?.label ?? t(`admin.user.tabs.${s}`)
  const showMenu = wide || tab === null
  const panel = (s: Section, children: ReactNode) => (
    <Box component="section" aria-label={sectionTitle(s)} hidden={tab !== s}>
      {children}
    </Box>
  )
  // key: sections keep form and error state; never show them on another user's card.
  // Every section stays mounted while hidden, so unsaved edits survive a look at another one.
  return (
    <Stack key={id}>
      <Breadcrumbs>
        <Anchor component={Link} to="/admin/users" size="sm">
          {t('admin.nav.users')}
        </Anchor>
        <Text size="sm" c="dimmed">
          {fullName(user)}
        </Text>
      </Breadcrumbs>
      <Grid gap="md" align="flex-start">
        <Grid.Col span={{ base: 12, md: 4 }} display={showMenu ? undefined : 'none'}>
          <Stack gap="md">
            <UserSummary card={card.data} />
            <SectionNav items={navItems} active={wide ? tab : null} hrefFor={hrefFor} drill={!wide} />
            <UserControls card={card.data} />
          </Stack>
        </Grid.Col>
        <Grid.Col span={{ base: 12, md: 8 }} display={tab === null ? 'none' : undefined}>
          <Stack gap="md">
            {!wide && tab && (
              // On a phone the menu is out of sight, so the section says what it is and how to get back.
              <Stack gap={6}>
                <BackLink to={menuHref}>{t('admin.user.allSections')}</BackLink>
                <Title order={2} size="h3">{sectionTitle(tab)}</Title>
              </Stack>
            )}
            {panel('details', (
              <Stack>
                <Details key={detailsKey} user={user} readOnly={readOnly} />
                {notesOn && <StaffNote userId={user.id} />}
                <Labels card={card.data} readOnly={readOnly} />
              </Stack>
            ))}
            {panel('apartments', <Residencies card={card.data} readOnly={readOnly} />)}
            {panel('channels', (
              <Stack>
                <Channels card={card.data} readOnly={readOnly} />
                {can(me.data, 'integrations.manage') && (administrator || (card.data.mcpGrants ?? []).length > 0) && <Agents card={card.data} />}
                {administrator && me.data?.id === user.id && <ConnectAgent user={user} />}
              </Stack>
            ))}
            {consentsOn && panel('consents', tab === 'consents' && <UserConsents userId={user.id} locale={user.locale} />)}
            {panel('history', (
              <Card>
                <Stack>
                  <Group justify="space-between">
                    <Title order={3} size="h4">{t('admin.user.audit')}</Title>
                    {can(me.data, 'audit.view') && (
                      <Anchor component={Link} to={`/admin/audit?userId=${user.id}`} size="sm">
                        {t('admin.user.allAudit')}
                      </Anchor>
                    )}
                  </Group>
                  <AuditTable entries={card.data.audit} />
                </Stack>
              </Card>
            ))}
            {vehiclesOn && panel('vehicles', tab === 'vehicles' && <VehicleList userId={user.id} />)}
            {petsOn && panel('pets', tab === 'pets' && <PetList userId={user.id} />)}
            {penaltiesOn && panel('penalties', (
              <Card>
                <Stack>
                  {tg && (
                    <Group justify="flex-end">
                      <IssueButton messenger={tg.type} externalId={tg.externalId} />
                    </Group>
                  )}
                  {penalties.isPending ? <Loader /> : penalties.isError ? <Alert color="red">{errorText(t, penalties.error)}</Alert>
                    : penalties.data.items.length === 0 ? <Text c="dimmed">{t('admin.penalties.empty.person')}</Text>
                    : (
                      <Stack gap={0}>
                        <PenaltyTable items={penalties.data.items} withPerson={false} canLift />
                        <PenaltyPager total={penalties.data.total} page={penaltyPage} onChange={setPenaltyPage} />
                      </Stack>
                    )}
                </Stack>
              </Card>
            ))}
            {modulePages.map((p) => {
              const key = pageSection(p)
              return <Fragment key={key}>{panel(key, tab === key && <RecordSection p={p} surface="person" record={user.id} />)}</Fragment>
            })}
          </Stack>
        </Grid.Col>
      </Grid>
    </Stack>
  )
}
