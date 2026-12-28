import { Alert, Anchor, Badge, Button, Card, Group, Loader, Modal, Pagination, Stack, Switch, Table, Tabs, Text } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { IconPlus, IconTicket } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'
import { useStatuses } from '../../api/admin'
import { guestPassPageSize, useDeleteGuestPassType, useGuestPasses, useGuestPassTypes, useMyGuestPasses, useRevokeGuestPass, type GuestPass, type GuestPassType } from '../../api/guestPasses'
import { pickText } from '../../api/installedModules'
import { usePermissionCatalog, useRoles } from '../../api/roles'
import { ConfirmButton } from '../../components/ConfirmButton'
import { CountBadge } from '../../components/CountBadge'
import { EmptyState } from '../../components/EmptyState'
import { GuestPassBadge, GuestPassTime } from '../../components/guests/GuestPassStatus'
import { IssuePassModal } from '../../components/guests/IssuePassModal'
import { PageHeader } from '../../components/PageHeader'
import { errorText } from '../../lib/errors'
import { useLocalized } from '../../lib/localized'
import { roleName, useCan } from '../../lib/permissions'
import { GuestPassTypeForm } from './GuestPassTypeForm'
import { ModuleGate } from './ModuleOff'

/** Guest passes: everyone's passes (people.manage) and the types they are made of (roles.manage). */
export function GuestsPage() {
  const { t } = useTranslation()
  const issuable = useMyGuestPasses().data?.types ?? []
  const [issuing, setIssuing] = useState(false)
  return (
    <Stack>
      <PageHeader icon={IconTicket} title={t('admin.guests.title')} description={t('admin.guests.intro')}
        actions={issuable.length > 0 && <Button leftSection={<IconPlus size={16} />} onClick={() => setIssuing(true)}>{t('guests.issue')}</Button>} />
      <ModuleGate code="guestpasses">
        <GuestTabs />
        <IssuePassModal opened={issuing} onClose={() => setIssuing(false)} types={issuable} />
      </ModuleGate>
    </Stack>
  )
}

function GuestTabs() {
  const { t } = useTranslation()
  const [params, setParams] = useSearchParams()
  const mayPasses = useCan('people.manage')
  const mayTypes = useCan('roles.manage')
  const live = useGuestPasses(false, 1, mayPasses)
  const types = useGuestPassTypes()
  // Without a type there is nothing to issue: the types come first then.
  const first = mayPasses && !(mayTypes && types.data?.length === 0) ? 'passes' : 'types'
  const asked = params.get('tab')
  const tab = (asked === 'types' && mayTypes) || (asked === 'passes' && mayPasses) ? asked : first
  if (types.isPending) return <Loader />
  return (
    <Tabs variant="pills" value={tab} keepMounted={false} onChange={(v) => v && setParams({ tab: v }, { replace: true })}>
      <Tabs.List mb="md">
        {mayPasses && (
          <Tabs.Tab value="passes" rightSection={live.data ? <CountBadge size="xs" variant="light" n={live.data.total} /> : undefined}>
            {t('admin.guests.tabs.passes')}
          </Tabs.Tab>
        )}
        {mayTypes && (
          <Tabs.Tab value="types" rightSection={types.data ? <CountBadge size="xs" variant="light" n={types.data.length} /> : undefined}>
            {t('admin.guests.tabs.types')}
          </Tabs.Tab>
        )}
      </Tabs.List>
      {mayPasses && <Tabs.Panel value="passes"><PassList /></Tabs.Panel>}
      {mayTypes && <Tabs.Panel value="types"><TypeList /></Tabs.Panel>}
    </Tabs>
  )
}

function PassList() {
  const { t } = useTranslation()
  const [ended, setEnded] = useState(false)
  const [page, setPage] = useState(1)
  const list = useGuestPasses(ended, page)
  return (
    <Stack>
      <Switch label={t('admin.guests.showEnded')} checked={ended} onChange={(e) => { setEnded(e.currentTarget.checked); setPage(1) }} />
      {list.isPending ? <Loader /> : list.isError ? <Alert color="red">{errorText(t, list.error)}</Alert> : list.data.items.length === 0 ? (
        <Card><EmptyState icon={IconTicket} title={t(ended ? 'admin.guests.noneEnded' : 'guests.empty')} /></Card>
      ) : (
        <>
          <PassTable passes={list.data.items} ended={ended} />
          {list.data.total > guestPassPageSize && <Pagination total={Math.ceil(list.data.total / guestPassPageSize)} value={page} onChange={setPage} />}
        </>
      )}
    </Stack>
  )
}

function PassTable({ passes, ended }: { passes: GuestPass[]; ended: boolean }) {
  const { t } = useTranslation()
  const mayOpen = useCan('people.view')
  const revoke = useRevokeGuestPass(true)
  const person = (p: { id: number; name: string }) =>
    mayOpen ? <Anchor component={Link} to={`/admin/users/${p.id}`} size="sm">{p.name}</Anchor> : <Text size="sm">{p.name}</Text>
  return (
    <>
      {revoke.error && <Alert color="red">{errorText(t, revoke.error)}</Alert>}
      <Card p={0}>
        <Table.ScrollContainer minWidth={760}>
          <Table striped>
            <Table.Thead>
              <Table.Tr>
                <Table.Th>{t('guests.type')}</Table.Th>
                <Table.Th>{t('guests.guest')}</Table.Th>
                <Table.Th>{t('admin.guests.issuer')}</Table.Th>
                <Table.Th>{t('admin.users.status')}</Table.Th>
                <Table.Th>{t('admin.guests.when')}</Table.Th>
                {!ended && <Table.Th />}
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {passes.map((p) => (
                <Table.Tr key={p.id}>
                  <Table.Td>
                    <Text size="sm" fw={500}>{p.type}</Text>
                    {p.note && <Text size="xs" c="dimmed">{p.note}</Text>}
                  </Table.Td>
                  <Table.Td>
                    {p.guest && person(p.guest)}
                    {p.phone && <Text size="xs" c="dimmed">{p.phone}</Text>}
                  </Table.Td>
                  <Table.Td>{person(p.issuer)}</Table.Td>
                  <Table.Td><GuestPassBadge pass={p} /></Table.Td>
                  <Table.Td><GuestPassTime pass={p} /></Table.Td>
                  {!ended && (
                    <Table.Td>
                      <ConfirmButton size="xs" color="red" variant="light" disabled={revoke.isPending} message={t('guests.revokeConfirm', { name: p.type })}
                        onConfirm={() => revoke.mutate(p.id)}>{t('guests.revoke')}</ConfirmButton>
                    </Table.Td>
                  )}
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      </Card>
    </>
  )
}

/** Who may issue a type, in words; administrators always may. */
function useIssuersText() {
  const { t } = useTranslation()
  const text = useLocalized()
  const roles = useRoles().data ?? []
  const statuses = useStatuses().data ?? []
  return (type: GuestPassType) => {
    const names = [
      ...(type.issuers.residents ? [t('admin.guests.allResidents')] : []),
      ...statuses.filter((s) => type.issuers.statusIds.includes(s.id)).map((s) => text(s.names) || s.code),
      ...roles.filter((r) => type.issuers.roleIds.includes(r.id)).map((r) => roleName(t, r)),
    ]
    return names.length > 0 ? names.join(', ') : t('admin.guests.adminsOnly')
  }
}

function TypeList() {
  const { t, i18n } = useTranslation()
  const types = useGuestPassTypes()
  const del = useDeleteGuestPassType()
  const catalog = usePermissionCatalog().data
  const issuers = useIssuersText()
  const [editing, setEditing] = useState<GuestPassType | 'new' | null>(null)
  const permission = (key: string) => pickText(catalog?.find((d) => d.key === key)?.name, i18n.language) || key
  if (types.isPending) return <Loader />
  if (types.isError) return <Alert color="red">{errorText(t, types.error)}</Alert>
  const add = <Button variant="light" leftSection={<IconPlus size={16} />} onClick={() => setEditing('new')} w="fit-content">{t('admin.guests.addType')}</Button>
  return (
    <Stack>
      {types.data.length === 0
        ? <Card><EmptyState icon={IconTicket} title={t('admin.guests.noTypes')} hint={t('admin.guests.noTypesHint')} action={add} /></Card>
        : add}
      {types.data.map((x) => (
        <Card key={x.id} withBorder data-testid={`guest-type-${x.id}`}>
          <Stack gap="xs">
            <Group justify="space-between" align="flex-start" gap="xs">
              <Stack gap={2} style={{ minWidth: 0 }}>
                <Group gap="xs">
                  <Text fw={600} style={{ overflowWrap: 'anywhere' }}>{x.name}</Text>
                  {!x.enabled && <Badge color="gray" variant="light">{t('admin.guests.off')}</Badge>}
                  {x.active > 0 && <Badge color="green" variant="light">{t('admin.guests.live', { count: x.active })}</Badge>}
                </Group>
                {x.description && <Text size="sm" c="dimmed">{x.description}</Text>}
              </Stack>
              <Group gap="xs" wrap="nowrap">
                <Button size="xs" variant="light" onClick={() => setEditing(x)}>{t('common.edit')}</Button>
                <ConfirmButton size="xs" variant="light" color="red" loading={del.isPending && del.variables === x.id}
                  message={t('admin.guests.deleteConfirm', { name: x.name, count: x.active })}
                  onConfirm={() => del.mutate(x.id, { onError: (err) => notifications.show({ message: errorText(t, err), color: 'red' }) })}>
                  {t('common.delete')}
                </ConfirmButton>
              </Group>
            </Group>
            <Text size="sm">{t('admin.guests.may')}: {x.permissions.map(permission).join(', ')}</Text>
            <Text size="sm">{t('admin.guests.issuers')}: {issuers(x)}</Text>
            <Text size="sm">{t('admin.guests.limits', { hours: x.maxHours, active: x.maxActive })}</Text>
          </Stack>
        </Card>
      ))}
      <Modal opened={editing !== null} onClose={() => setEditing(null)} title={t(editing === 'new' ? 'admin.guests.addType' : 'admin.guests.editType')} size="lg" centered>
        {editing && <GuestPassTypeForm type={editing === 'new' ? undefined : editing} onDone={() => setEditing(null)} />}
      </Modal>
    </Stack>
  )
}
