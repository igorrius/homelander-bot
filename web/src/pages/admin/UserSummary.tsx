import { ActionIcon, Alert, Anchor, Avatar, Badge, Button, Card, CopyButton, Group, Modal, Paper, Select, Stack, Switch, Text, Title, Tooltip } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { IconBrandTelegram, IconCheck, IconClock, IconCopy, IconPhone, IconX } from '@tabler/icons-react'
import { QRCodeSVG } from 'qrcode.react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { usePatchUser, useUserAction, type UserAction, type UserPatch } from '../../api/admin'
import { useAssignRole, useRoles, useUnassignRole, type RoleGrant } from '../../api/roles'
import { useMe, useSite } from '../../api/public'
import type { RoleRef, UserCard } from '../../api/types'
import { ConfirmButton } from '../../components/ConfirmButton'
import { DateTimeInput } from '../../components/DateTimeInput'
import { fromDateTimeLocal, toDateTimeLocal } from '../../lib/datetimeLocal'
import { errorText } from '../../lib/errors'
import { formatDate, formatDateTime, fullName } from '../../lib/format'
import { adminRoleKey, can, canAll, coversRoles, holdsRole, roleName, useCan } from '../../lib/permissions'
import { StatusBadge } from './StatusBadge'
import { RejectApplicationButton } from './RejectApplicationButton'
import { EraseBlock, MoveOutButton } from './UserLeave'
import { MergeButton, MergedNote } from './UserMerge'

/** A small copy-to-clipboard icon button. */
export function Copy({ value, label }: { value: string; label: string }) {
  const { t } = useTranslation()
  return (
    <CopyButton value={value}>
      {({ copied, copy }) => (
        <Tooltip label={copied ? t('common.copied') : label} withArrow>
          <ActionIcon variant="subtle" size="sm" onClick={copy} aria-label={label} color={copied ? 'green' : 'gray'}>
            {copied ? <IconCheck size={14} /> : <IconCopy size={14} />}
          </ActionIcon>
        </Tooltip>
      )}
    </CopyButton>
  )
}

function initials(first: string, last: string): string {
  return `${first.charAt(0)}${last.charAt(0)}`.trim().toUpperCase() || '·'
}

/** For a person approved but not yet activated: the bot link to send them, with its QR code. */
function BotLink() {
  const { t } = useTranslation()
  const site = useSite()
  const url = site.data?.botUrl
  if (!url) return null
  return (
    <Paper withBorder p="sm" bg="var(--mantine-primary-color-light)">
      <Stack gap="xs">
        <Text fw={600} size="sm">
          {t('admin.user.botLink.title')}
        </Text>
        <Text size="sm" c="dimmed">
          {t('admin.user.botLink.hint')}
        </Text>
        <Group gap={4} wrap="nowrap">
          <Anchor href={url} target="_blank" rel="noopener noreferrer" size="sm" style={{ wordBreak: 'break-all' }}>
            {url}
          </Anchor>
          <Copy value={url} label={t('admin.user.copyLink')} />
        </Group>
        <Paper p={4} bg="white" w="fit-content" style={{ lineHeight: 0 }}>
          <QRCodeSVG value={url} size={140} title={t('qr.title')} marginSize={1} />
        </Paper>
      </Stack>
    </Paper>
  )
}

/** The top of the user card's left column: who this is, how to reach them and, before activation, the bot link. */
export function UserSummary({ card }: { card: UserCard }) {
  const { t } = useTranslation()
  const { user } = card
  // Without people.contacts the server sends the phone masked: shown as it is, with nothing to copy.
  const contacts = useCan('people.contacts')
  const telegram = card.channels.find((c) => c.type === 'telegram')
  // Activated by an admin without a messenger: counts, but cannot sign in.
  const noMessenger = user.status === 'active' && card.channels.length === 0
  return (
    <Card>
      <Stack gap="md">
        <Group gap="md" wrap="nowrap" align="flex-start">
          <Avatar size={56} radius="xl" color="teal">
            {initials(user.firstName, user.lastName)}
          </Avatar>
          <Stack gap={6} style={{ minWidth: 0 }}>
            <Title order={2} size="h3" style={{ overflowWrap: 'anywhere' }}>
              {fullName(user)}
            </Title>
            <Group gap={6}>
              <StatusBadge status={user.status} />
              <Badge variant="outline" color="gray">
                {t(`admin.user.source.${user.source}`)}
              </Badge>
            </Group>
          </Stack>
        </Group>

        <Stack gap={6}>
          <Group gap="xs" wrap="nowrap">
            <IconPhone size={16} aria-hidden />
            <Text size="sm">{user.phone}</Text>
            {contacts && <Copy value={user.phone} label={t('admin.user.copyPhone')} />}
          </Group>
          <Group gap="xs" wrap="nowrap">
            <IconBrandTelegram size={16} aria-hidden />
            {telegram ? (
              <Text size="sm">{telegram.username ? `@${telegram.username}` : t('admin.user.channelType.telegram')}</Text>
            ) : (
              <Text size="sm" c="dimmed">
                {t('admin.user.telegramNone')}
              </Text>
            )}
          </Group>
          {noMessenger && (
            <Text size="xs" c="dimmed">
              {t('admin.user.activatedManually')}
            </Text>
          )}
        </Stack>

        {user.status === 'awaiting_activation' && <BotLink />}
      </Stack>
    </Card>
  )
}

/** Gives the person a role, for good or until a time, or changes when a role they hold ends. */
function RoleUntilModal({ role, held, name, onSave, onClose }: { role: RoleRef; held: boolean; name: string; onSave(g: RoleGrant): void; onClose(): void }) {
  const { t } = useTranslation()
  const [until, setUntil] = useState(toDateTimeLocal(role.until))
  const [bad, setBad] = useState(false)
  return (
    <Modal opened onClose={onClose} centered title={t(held ? 'admin.user.untilTitle' : 'admin.user.giveRole', { role: roleName(t, role), name })}>
      <Stack>
        <DateTimeInput label={t('admin.user.until')} description={t('admin.user.untilHint')} value={until}
          onChange={(v, isBad) => { setUntil(v); setBad(isBad) }} />
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
          <Button disabled={bad} onClick={() => {
            onSave({ roleId: role.id, until: fromDateTimeLocal(until) ?? undefined })
            onClose()
          }}>
            {t(held ? 'common.save' : 'admin.user.give')}
          </Button>
        </Group>
      </Stack>
    </Modal>
  )
}

/** The bottom of the user card's left column: roles, dates and the main actions. */
export function UserControls({ card }: { card: UserCard }) {
  const { t, i18n } = useTranslation()
  const { user } = card
  const patch = usePatchUser(user.id)
  const action = useUserAction()
  const assign = useAssignRole(user.id)
  const unassign = useUnassignRole(user.id)
  const busy = patch.isPending || action.isPending || assign.isPending || unassign.isPending
  const saved = () => notifications.show({ message: t('common.saved'), color: 'green' })
  const reset = () => {
    patch.reset()
    action.reset()
    assign.reset()
    unassign.reset()
  }
  const run = (a: UserAction, reason?: string) => {
    reset()
    action.mutate({ id: user.id, action: a, reason }, { onSuccess: saved })
  }
  const setFlag = (body: UserPatch) => {
    reset()
    patch.mutate(body, { onSuccess: saved })
  }
  const err = patch.error ?? action.error ?? assign.error ?? unassign.error
  const firstAdmin = user.source === 'bootstrap'
  // Activated by an admin without a messenger: counts, but cannot sign in.
  const noMessenger = user.status === 'active' && card.channels.length === 0
  const me = useMe().data
  const mayAssign = can(me, 'roles.assign')
  const roles = useRoles()
  const administrator = holdsRole(user, adminRoleKey)
  // Nobody changes a person whose roles give rights they don't hold (the server refuses it).
  const locked = !coversRoles(me, user, roles.data)
  const mayManage = can(me, 'people.manage') && !locked
  const mayReview = can(me, 'applications.review') && !locked
  // Roles are given and taken by roles.assign. On one's own card only an Administrator changes them (they hold every
  // permission already), and never takes Administrator from themselves; the first administrator keeps Administrator.
  const self = me?.id === user.id
  const mayChangeRoles = mayAssign && !locked && (!self || holdsRole(me, adminRoleKey))
  const mayTake = (key: string) => mayChangeRoles && !(key === adminRoleKey && (firstAdmin || self))
  // A disabled or erased person gets no role. Only roles the viewer's rights cover are offered (Administrator only to
  // an Administrator), and Administrator needs a messenger to sign in. Residents comes with a premise, never by hand.
  const offered = mayChangeRoles && user.status !== 'disabled' && !user.erasedAt
    ? (roles.data ?? []).filter((r) => !r.automatic && !holdsRole(user, r.key) && coversRoles(me, { roles: [r] }, roles.data) && !(r.key === adminRoleKey && noMessenger))
    : []
  // The role whose end is being chosen: one to give, or one the person holds.
  const [ending, setEnding] = useState<RoleRef | null>(null)
  const give = (grant: RoleGrant) => {
    reset()
    assign.mutate(grant, { onSuccess: saved })
  }
  // Administrator never ends by itself, so there is nothing to ask.
  const pick = (id: number) => {
    const role = offered.find((r) => r.id === id)
    if (!role) return
    if (role.key === adminRoleKey) give({ roleId: id })
    else setEnding({ id, key: role.key, name: role.name })
  }
  const take = (roleId: number) => {
    reset()
    unassign.mutate(roleId, { onSuccess: saved })
  }
  return (
    <Card>
      <Stack gap="md">
        <Stack gap="xs">
          <Text size="xs" fw={600} c="dimmed" tt="uppercase">
            {t('admin.user.roles')}
          </Text>
          <Group gap={6}>
            {user.resident && <Badge variant="light">{t('admin.user.resident')}</Badge>}
            {user.roles.map((r) => (
              <Badge key={r.id} variant="light" color={r.key === adminRoleKey ? 'grape' : 'blue'} pr={mayTake(r.key) ? 3 : undefined}
                rightSection={mayTake(r.key) && (<>
                  {r.key !== adminRoleKey && user.status !== 'disabled' && (
                    <Button size="compact-xs" variant="transparent" color="gray" px={2} disabled={busy} onClick={() => setEnding(r)}
                      aria-label={t('admin.user.untilOf', { role: roleName(t, r) })} title={t('admin.user.untilOf', { role: roleName(t, r) })}>
                      <IconClock size={12} />
                    </Button>
                  )}
                  <ConfirmButton size="compact-xs" variant="transparent" color="gray" px={2} disabled={busy}
                    aria-label={t('admin.user.removeRole', { role: roleName(t, r) })} title={t('admin.user.removeRole', { role: roleName(t, r) })}
                    message={t('admin.user.removeRoleConfirm', { role: roleName(t, r), name: fullName(user) })} onConfirm={() => take(r.id)}>
                    <IconX size={12} />
                  </ConfirmButton>
                </>)}>
                {roleName(t, r)}{r.until && ` · ${t('admin.user.untilAt', { at: formatDateTime(r.until, i18n.language) })}`}
              </Badge>
            ))}
          </Group>
          {offered.length > 0 && (
            <Select label={t('admin.user.addRole')} placeholder={t('admin.user.addRoleHint')} size="xs" value={null} disabled={busy}
              data={offered.map((r) => ({ value: String(r.id), label: roleName(t, r) }))} onChange={(v) => v && pick(Number(v))} />
          )}
          {ending && (
            <RoleUntilModal role={ending} held={holdsRole(user, ending.key)} name={fullName(user)} onSave={give} onClose={() => setEnding(null)} />
          )}
          {mayChangeRoles && canAll(me) && noMessenger && !administrator && (
            <Text size="xs" c="dimmed">{t('admin.user.adminNeedsMessenger')}</Text>
          )}
          {canAll(me) && (
            <Switch label={t('admin.user.isMcp')} checked={administrator && !!user.isMcp}
              disabled={busy || !administrator} onChange={(e) => setFlag({ isMcp: e.currentTarget.checked })} />
          )}
        </Stack>

        <Text size="xs" c="dimmed">
          {t('admin.user.created', { at: formatDateTime(user.createdAt, i18n.language) })}
          {user.approvedAt && ` · ${t('admin.user.approved', { at: formatDateTime(user.approvedAt, i18n.language) })}`}
          {user.activatedAt && ` · ${t('admin.user.activated', { at: formatDateTime(user.activatedAt, i18n.language) })}`}
        </Text>

        {user.movedOutAt && !user.erasedAt && (
          <Text size="xs" c="dimmed" data-testid="moved-out">
            {t(user.status === 'pending_approval' ? 'admin.user.leave.returning' : 'admin.user.leave.movedOutAt',
              { at: formatDate(user.movedOutAt, i18n.language) })}
          </Text>
        )}
        {user.accessEndedAt && (
          <Text size="xs" c="dimmed" data-testid="access-ended">
            {t('admin.user.accessEnded', { at: formatDate(user.accessEndedAt, i18n.language), due: formatDate(user.eraseDueAt, i18n.language) })}
          </Text>
        )}
        {user.rejectedAt && !user.erasedAt && (user.status === 'rejected' || user.status === 'pending_approval') && (
          <Text size="xs" c={user.status === 'pending_approval' ? 'red' : 'dimmed'} data-testid="rejected-at">
            {t(user.status === 'pending_approval' ? 'admin.applications.rejectedBefore' : 'admin.user.rejectedAt',
              { at: formatDate(user.rejectedAt, i18n.language) })}
          </Text>
        )}
        {user.applicationNote && (
          <Paper withBorder p="xs" data-testid="application-note">
            <Text size="xs" c="dimmed" mb={2}>{t('admin.applications.note')}</Text>
            <Text size="sm" style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>{user.applicationNote}</Text>
          </Paper>
        )}
        {locked && (
          <Text size="xs" c="dimmed">
            {t('admin.roles.lockedForStaff')}
          </Text>
        )}
        {!locked && <Group gap="xs">
          {mayReview && user.status === 'pending_approval' && (
            <>
              <Button color="green" leftSection={<IconCheck size={16} />} loading={busy} onClick={() => run('approve')}>
                {t('admin.user.approve')}
              </Button>
              <RejectApplicationButton color="red" variant="light" disabled={busy} name={fullName(user)} onReject={(reason) => run('reject', reason)}>
                {t('admin.user.reject')}
              </RejectApplicationButton>
            </>
          )}
          {mayManage && !firstAdmin && (user.status === 'active' || user.status === 'awaiting_activation' || (user.status === 'disabled' && !!user.movedOutAt && !user.erasedAt)) && (
            <ConfirmButton color="red" variant="light" disabled={busy} message={t('admin.user.disableConfirm', { name: fullName(user) })} onConfirm={() => run('disable')}>
              {t('admin.user.disable')}
            </ConfirmButton>
          )}
          {mayManage && user.status === 'awaiting_activation' && user.roles.length === 0 && (
            <ConfirmButton variant="light" disabled={busy} message={t('admin.user.activateConfirm', { name: fullName(user) })} onConfirm={() => run('activate')}>
              {t('admin.user.activate')}
            </ConfirmButton>
          )}
          {mayManage && user.status === 'disabled' && !user.erasedAt && !user.mergedInto && (
            <Button loading={busy} onClick={() => run('enable')}>
              {t('admin.user.enable')}
            </Button>
          )}
          {mayManage && !firstAdmin && !user.erasedAt && !user.mergedInto && !user.movedOutAt && user.status !== 'pending_approval' && user.status !== 'rejected' && (
            <MoveOutButton card={card} disabled={busy} />
          )}
        </Group>}
        <MergedNote card={card} />
        {!locked && !firstAdmin && <EraseBlock card={card} canErase={can(me, 'people.erase')} canDecline={can(me, 'privacy.manage')} />}
        {!locked && !firstAdmin && can(me, 'people.erase') && !user.erasedAt && !user.mergedInto && (
          <Group><MergeButton card={card} disabled={busy} /></Group>
        )}
        {firstAdmin && (
          <Text size="xs" c="dimmed">
            {t('admin.user.firstAdminLocked')}
          </Text>
        )}
        {err && <Alert color="red">{errorText(t, err)}</Alert>}
      </Stack>
    </Card>
  )
}
