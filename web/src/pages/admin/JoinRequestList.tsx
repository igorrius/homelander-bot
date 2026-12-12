import { Alert, Anchor, Badge, Button, Card, Group, Loader, Paper, Stack, Text } from '@mantine/core'
import { IconCheck, IconUsersGroup, IconX } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useDecideJoinRequest, useJoinRequests } from '../../api/chats'
import type { JoinRequest } from '../../api/types'
import { ConfirmButton } from '../../components/ConfirmButton'
import { EmptyState } from '../../components/EmptyState'
import { errorText } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'

/** The stage of a request as one key: registered people by their account's status. */
function joinStageKey(r: JoinRequest): string {
  return r.stage === 'registered' && r.user ? `user_${r.user.status}` : r.stage
}

const stageColor: Record<string, string> = {
  no_form: 'gray',
  form_shown: 'orange',
  form_opened: 'orange',
  phone_shared: 'yellow',
  user_pending_approval: 'blue',
  user_awaiting_activation: 'teal',
  user_active: 'green',
  user_rejected: 'red',
  user_disabled: 'red',
}

function Item({ r }: { r: JoinRequest }) {
  const { t, i18n } = useTranslation()
  const decide = useDecideJoinRequest()
  const key = joinStageKey(r)
  const name = r.name || (r.username ? `@${r.username}` : t('admin.joinRequests.noName'))
  return (
    <Paper withBorder p="sm">
      <Group justify="space-between" align="center" gap="sm" wrap="wrap">
        <Stack gap={4} style={{ minWidth: 0, flex: 1 }}>
          <Group gap="xs" wrap="wrap">
            <Text fw={600} style={{ overflowWrap: 'anywhere' }}>{name}</Text>
            {r.username && r.name && (
              <Anchor href={`https://t.me/${r.username}`} target="_blank" rel="noopener noreferrer" size="sm">@{r.username}</Anchor>
            )}
            <Badge variant="light" color={stageColor[key] ?? 'gray'}>{t(`admin.joinRequests.stage.${key}`, { defaultValue: key })}</Badge>
          </Group>
          <Text size="sm" c="dimmed">
            {t('admin.joinRequests.asked', { chat: r.chatTitle, at: formatDateTime(r.requestedAt, i18n.language) })}
          </Text>
          <Text size="sm">{t(`admin.joinRequests.stageHint.${key}`, { defaultValue: '' })}</Text>
          {r.user && (
            <Anchor component={Link} to={`/admin/users/${r.user.id}`} size="sm" w="fit-content">
              {r.user.status === 'pending_approval' ? t('admin.joinRequests.openApplication') : t('admin.joinRequests.openPerson')}
            </Anchor>
          )}
        </Stack>
        <Group gap="xs" wrap="nowrap">
          <Button size="xs" color="green" leftSection={<IconCheck size={16} />} loading={decide.isPending && decide.variables?.action === 'approve'}
            disabled={decide.isPending} onClick={() => decide.mutate({ id: r.id, action: 'approve' })}>
            {t('admin.joinRequests.approve')}
          </Button>
          <ConfirmButton size="xs" color="red" variant="light" leftSection={<IconX size={16} />} disabled={decide.isPending}
            message={t('admin.joinRequests.declineConfirm', { name })} onConfirm={() => decide.mutate({ id: r.id, action: 'decline' })}>
            {t('admin.joinRequests.decline')}
          </ConfirmButton>
        </Group>
      </Group>
      {decide.error && (
        <Text c="red" size="xs" mt={4}>
          {errorText(t, decide.error)}
        </Text>
      )}
    </Paper>
  )
}

/** Pending requests to join the community's groups, with how far each person got and Let in / Decline (#391). */
export function JoinRequestList() {
  const { t } = useTranslation()
  const list = useJoinRequests()
  if (list.isPending) return <Loader />
  if (list.isError) return <Alert color="red">{errorText(t, list.error)}</Alert>
  return (
    <Stack gap="xs">
      <Text size="sm" c="dimmed">{t('admin.joinRequests.hint')}</Text>
      {list.data.length === 0 ? (
        <Card>
          <EmptyState icon={IconUsersGroup} title={t('admin.joinRequests.empty')} hint={t('admin.joinRequests.emptyHint')} />
        </Card>
      ) : (
        list.data.map((r) => <Item key={r.id} r={r} />)
      )}
    </Stack>
  )
}
