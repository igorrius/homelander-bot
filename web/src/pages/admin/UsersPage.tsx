import { Alert, Anchor, Badge, Button, Card, CloseButton, Group, Loader, Pagination, Select, Stack, Switch, Table, Tabs, TextInput, Tooltip } from '@mantine/core'
import { useDebouncedCallback, useDisclosure } from '@mantine/hooks'
import { useState } from 'react'
import { IconBrandTelegram, IconUserPlus, IconUserSearch, IconUsers } from '@tabler/icons-react'
import { CountBadge } from '../../components/CountBadge'
import { EmptyState } from '../../components/EmptyState'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'
import { useHouses, useSummary, useUsers, type UserQuery } from '../../api/admin'
import { useRoles } from '../../api/roles'
import { userStatuses, type UserStatus } from '../../api/types'
import { errorText } from '../../lib/errors'
import { fullName } from '../../lib/format'
import { adminRoleKey, holdsRole, roleName, useCan } from '../../lib/permissions'
import { InvitationsList } from './InvitationsList'
import { InviteModal } from './InviteModal'
import { StatusBadge } from './StatusBadge'
import { PageHeader } from '../../components/PageHeader'
import { premisePlace } from '../../lib/premises'

const pageSize = 25
const boolParam = (v: string | null) => (v === 'true' ? true : v === 'false' ? false : undefined)
const numParam = (v: string | null) => (v && Number(v) > 0 ? Number(v) : undefined)

export function UsersPage() {
  const { t } = useTranslation()
  const [params, setParams] = useSearchParams()
  const [search, setSearch] = useState(params.get('q') ?? '')
  const [inviting, { open, close }] = useDisclosure(false)
  const houses = useHouses(true)
  const roles = useRoles()
  // Inviting a person and the invitations are people.manage.
  const mayInvite = useCan('people.manage')
  // With people.notes the search also matches the staff notes.
  const searchNotes = useCan('people.notes')
  const invitations = mayInvite && params.get('tab') === 'invitations'

  const q: UserQuery = {
    q: params.get('q') || undefined,
    houseId: numParam(params.get('houseId')),
    status: (userStatuses as string[]).includes(params.get('status') ?? '') ? (params.get('status') as UserStatus) : undefined,
    role: params.get('role') || undefined,
    resident: boolParam(params.get('resident')),
    erased: params.get('erased') === 'include' ? 'include' : undefined,
    page: numParam(params.get('page')) ?? 1,
    pageSize,
  }
  const users = useUsers(q, !invitations)
  const summary = useSummary()
  const sd = summary.data
  const counts: Partial<Record<UserStatus, number>> = sd
    ? { pending_approval: sd.pendingApplications, awaiting_activation: sd.awaitingActivation, active: sd.activeUsers, disabled: sd.disabledUsers, rejected: sd.rejectedUsers }
    : {}

  /** Sets one filter and goes back to page 1. */
  const setParam = (key: string, value: string | null) => {
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev)
        if (value) next.set(key, value)
        else next.delete(key)
        if (key !== 'page') next.set('page', '1')
        return next
      },
      { replace: true },
    )
  }
  /** Shows a status tab of the people (back to page 1) or the invitations. */
  const showTab = (v: string | null) => {
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev)
        next.delete('status')
        next.delete('tab')
        if (v === 'invitations') next.set('tab', v)
        else if (v && v !== 'all') next.set('status', v)
        next.set('page', '1')
        return next
      },
      { replace: true },
    )
  }
  const searchLater = useDebouncedCallback((text: string) => {
    if (text.trim() !== (params.get('q') ?? '')) setParam('q', text.trim() || null)
  }, 300)
  /** Empties the search box and shows everyone at once, without waiting for the debounce. */
  const clearSearch = () => {
    searchLater.cancel()
    setSearch('')
    if (params.get('q')) setParam('q', null)
  }

  const yesNo = [
    { value: 'true', label: t('common.yes') },
    { value: 'false', label: t('common.no') },
  ]
  const total = users.data?.total ?? 0
  return (
    <Stack>
      <PageHeader icon={IconUsers} title={t('admin.users.title')}
        actions={mayInvite && <Button leftSection={<IconUserPlus size={16} />} onClick={open}>{t('admin.users.invite')}</Button>} />
      <Tabs variant="pills" value={invitations ? 'invitations' : (q.status ?? 'all')} onChange={showTab}>
        <Tabs.List>
          <Tabs.Tab value="all">{t('admin.users.tabs.all')}</Tabs.Tab>
          {userStatuses.map((s) => (
            <Tabs.Tab key={s} value={s} rightSection={counts[s] !== undefined ? <CountBadge size="xs" variant="light" n={counts[s]} /> : undefined}>
              {t(`userStatus.${s}`)}
            </Tabs.Tab>
          ))}
          {mayInvite && <Tabs.Tab value="invitations">{t('admin.users.tabs.invitations')}</Tabs.Tab>}
        </Tabs.List>
      </Tabs>
      {invitations ? (
        <InvitationsList />
      ) : (
        <>
          <Group align="flex-end">
            <TextInput label={t('admin.users.search')} placeholder={t(searchNotes ? 'admin.users.searchHintNotes' : 'admin.users.searchHint')} value={search}
              onChange={(e) => {
                setSearch(e.currentTarget.value)
                searchLater(e.currentTarget.value)
              }}
              onKeyDown={(e) => {
                if (e.key === 'Escape' && search) clearSearch()
              }}
              rightSection={search ? <CloseButton size="sm" aria-label={t('admin.users.clearSearch')} onClick={clearSearch} /> : undefined}
              w={260} />
            <Select label={t('admin.users.house')} placeholder={t('common.any')} clearable value={params.get('houseId')}
              data={(houses.data ?? []).map((h) => ({ value: String(h.id), label: h.name }))} onChange={(v) => setParam('houseId', v)} w={180} />
            <Select label={t('admin.users.role')} placeholder={t('common.any')} clearable value={params.get('role')}
              data={(roles.data ?? []).map((r) => ({ value: r.key, label: roleName(t, r) }))}
              onChange={(v) => setParam('role', v)} w={160} />
            <Select label={t('admin.users.resident')} placeholder={t('common.any')} clearable value={params.get('resident')}
              data={yesNo} onChange={(v) => setParam('resident', v)} w={130} />
            <Switch label={t('admin.users.showErased')} checked={q.erased === 'include'} mb={8}
              onChange={(e) => setParam('erased', e.currentTarget.checked ? 'include' : null)} />
          </Group>
          {users.isPending ? (
            <Loader />
          ) : users.isError ? (
            <Alert color="red">{errorText(t, users.error)}</Alert>
          ) : users.data.items.length === 0 ? (
            <Card>
              <EmptyState icon={IconUserSearch} title={t('admin.users.empty')} />
            </Card>
          ) : (
            <Card p={0}>
            <Table.ScrollContainer minWidth={720}>
              <Table striped>
                <Table.Thead>
                  <Table.Tr>
                    <Table.Th>{t('admin.users.name')}</Table.Th>
                    <Table.Th>{t('admin.users.phone')}</Table.Th>
                    <Table.Th>{t('admin.users.status')}</Table.Th>
                    <Table.Th>{t('admin.users.flags')}</Table.Th>
                    <Table.Th>{t('admin.users.telegram')}</Table.Th>
                    <Table.Th>{t('admin.users.apartments')}</Table.Th>
                  </Table.Tr>
                </Table.Thead>
                <Table.Tbody>
                  {users.data.items.map((u) => (
                    <Table.Tr key={u.id}>
                      <Table.Td>
                        <Anchor component={Link} to={`/admin/users/${u.id}`}>
                          {fullName(u)}
                        </Anchor>
                      </Table.Td>
                      <Table.Td>{u.phone}</Table.Td>
                      <Table.Td>
                        <Group gap={4}>
                          <StatusBadge status={u.status} />
                          {u.erasedAt && <Badge variant="light" color="gray">{t('admin.users.erased')}</Badge>}
                          {u.mergedInto && <Badge variant="light" color="gray">{t('admin.users.merged')}</Badge>}
                        </Group>
                      </Table.Td>
                      <Table.Td>
                        <Group gap={4}>
                          {u.resident && <Badge variant="light">{t('admin.user.resident')}</Badge>}
                          {u.roles.map((r) => (
                            <Badge key={r.id} variant="light" color={r.key === adminRoleKey ? 'grape' : 'blue'}>{roleName(t, r)}</Badge>
                          ))}
                          {holdsRole(u, adminRoleKey) && u.isMcp && u.status === 'active' && <Badge variant="light" color="teal">{t('admin.user.isMcp')}</Badge>}
                        </Group>
                      </Table.Td>
                      <Table.Td>
                        {u.hasTelegram && (
                          <Tooltip label={t('admin.users.linked')} withArrow>
                            <IconBrandTelegram size={18} stroke={1.6} role="img" aria-label={t('admin.users.linked')} color="var(--mantine-color-blue-6)" />
                          </Tooltip>
                        )}
                      </Table.Td>
                      <Table.Td>{u.residencies.map((r) => premisePlace(t, r)).join('; ')}</Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
            </Card>
          )}
          {total > pageSize && (
            <Pagination total={Math.ceil(total / pageSize)} value={q.page} onChange={(p) => setParam('page', String(p))} />
          )}
        </>
      )}
      <InviteModal opened={inviting} onClose={close} />
    </Stack>
  )
}
