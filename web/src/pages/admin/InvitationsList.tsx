import { Alert, Anchor, Badge, Card, Group, Loader, Table, Text } from '@mantine/core'
import { IconMailForward } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate } from 'react-router'
import { useActivateInvitation, useInvitations, useRevokeInvitation, type InvitationStatus } from '../../api/invitations'
import { ConfirmButton } from '../../components/ConfirmButton'
import { EmptyState } from '../../components/EmptyState'
import { errorText } from '../../lib/errors'
import { formatDate, formatDateTime } from '../../lib/format'
import { adminRoleKey, roleName } from '../../lib/permissions'

const statusColor: Record<InvitationStatus, string> = { open: 'blue', accepted: 'green', revoked: 'gray', expired: 'orange' }

/** The invitations, newest first, with their status; an open one can be revoked. Never shows a code or link. */
export function InvitationsList() {
  const { t, i18n } = useTranslation()
  const list = useInvitations()
  const revoke = useRevokeInvitation()
  const activate = useActivateInvitation()
  const navigate = useNavigate()
  if (list.isPending) return <Loader />
  if (list.isError) return <Alert color="red">{errorText(t, list.error)}</Alert>
  if (list.data.length === 0) {
    return (
      <Card>
        <EmptyState icon={IconMailForward} title={t('admin.invite.empty')} />
      </Card>
    )
  }
  return (
    <>
      {revoke.error && <Alert color="red">{errorText(t, revoke.error)}</Alert>}
      {activate.error && <Alert color="red">{errorText(t, activate.error)}</Alert>}
      <Card p={0}>
        <Table.ScrollContainer minWidth={760}>
          <Table striped>
            <Table.Thead>
              <Table.Tr>
                <Table.Th>{t('admin.users.name')}</Table.Th>
                <Table.Th>{t('admin.users.phone')}</Table.Th>
                <Table.Th>{t('admin.users.flags')}</Table.Th>
                <Table.Th>{t('admin.users.status')}</Table.Th>
                <Table.Th>{t('admin.invite.expires')}</Table.Th>
                <Table.Th>{t('admin.invite.createdBy')}</Table.Th>
                <Table.Th>{t('admin.invite.acceptedBy')}</Table.Th>
                <Table.Th />
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {list.data.map((inv) => {
                const name = `${inv.firstName} ${inv.lastName}`.trim()
                return (
                  <Table.Tr key={inv.id}>
                    <Table.Td>{name}</Table.Td>
                    <Table.Td>{inv.phone}</Table.Td>
                    <Table.Td>
                      <Group gap={4}>
                        {inv.roles.map((r) => (
                          <Badge key={r.id} variant="light" color={r.key === adminRoleKey ? 'grape' : 'blue'}>{roleName(t, r)}</Badge>
                        ))}
                        {inv.accessUntil && <Text size="xs" c="dimmed">{t('admin.invite.rolesUntil', { at: formatDateTime(inv.accessUntil, i18n.language) })}</Text>}
                        {inv.premises.length > 0 && <Badge variant="light" color="gray">{t('admin.invite.premises')}: {inv.premises.length}</Badge>}
                      </Group>
                    </Table.Td>
                    <Table.Td>
                      <Badge variant="light" color={statusColor[inv.status]}>{t(`admin.invite.status.${inv.status}`)}</Badge>
                    </Table.Td>
                    <Table.Td>{formatDate(inv.expiresAt, i18n.language)}</Table.Td>
                    <Table.Td>{inv.createdBy.name}</Table.Td>
                    <Table.Td>
                      {inv.acceptedUser && (
                        <Anchor component={Link} to={`/admin/users/${inv.acceptedUser.id}`}>
                          {inv.acceptedUser.name}
                        </Anchor>
                      )}
                    </Table.Td>
                    <Table.Td>
                      <Group gap={4} wrap="nowrap">
                      {inv.status === 'open' && inv.phone !== '' && inv.premises.length > 0 && inv.roles.length === 0 && (
                        <ConfirmButton size="xs" variant="light" disabled={activate.isPending} message={t('admin.user.activateConfirm', { name })}
                          onConfirm={() => activate.mutate(inv.id, { onSuccess: (card) => navigate(`/admin/users/${card.user.id}`) })}>
                          {t('admin.user.activate')}
                        </ConfirmButton>
                      )}
                      {inv.status === 'open' && (
                        <ConfirmButton size="xs" color="red" variant="light" disabled={revoke.isPending}
                          message={t('admin.invite.revokeConfirm', { name })} onConfirm={() => revoke.mutate(inv.id)}>
                          {t('admin.invite.revoke')}
                        </ConfirmButton>
                      )}
                      </Group>
                    </Table.Td>
                  </Table.Tr>
                )
              })}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      </Card>
    </>
  )
}
