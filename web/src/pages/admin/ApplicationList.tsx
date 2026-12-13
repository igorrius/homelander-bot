import { Anchor, Badge, Button, Checkbox, Group, Paper, Stack, Text, Tooltip } from '@mantine/core'
import { IconArrowBackUp, IconBan, IconCheck, IconListCheck, IconMessage, IconX } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useUserAction } from '../../api/admin'
import type { AdminUser } from '../../api/types'
import { errorText } from '../../lib/errors'
import { formatDate, formatDateTime, fullName } from '../../lib/format'
import { premisePlace } from '../../lib/premises'
import { RejectApplicationButton } from './RejectApplicationButton'

/** What the resident list says of the application, if anything. */
function ListHint({ hint }: { hint: AdminUser['listHint'] }) {
  const { t } = useTranslation()
  if (!hint) return null
  return (
    <Tooltip label={t(`admin.applications.listHint.${hint}Hint`)} withArrow multiline w={280}>
      <Badge variant="light" color={hint === 'auto' ? 'teal' : 'orange'} leftSection={<IconListCheck size={12} />}>
        {t(`admin.applications.listHint.${hint}`)}
      </Badge>
    </Tooltip>
  )
}

function Item({ u, selected, onSelect }: { u: AdminUser; selected?: boolean; onSelect?(on: boolean): void }) {
  const { t, i18n } = useTranslation()
  const action = useUserAction()
  const busy = action.isPending
  return (
    <Paper withBorder p="sm">
      <Group justify="space-between" align="center" gap="sm" wrap="wrap">
        <Group gap="sm" wrap="nowrap" align="flex-start" style={{ minWidth: 0 }}>
          {onSelect && (
            <Checkbox mt={4} checked={!!selected} onChange={(e) => onSelect(e.currentTarget.checked)}
              aria-label={t('admin.applications.select', { name: fullName(u) })} />
          )}
          <Stack gap={2} style={{ minWidth: 0 }}>
            <Group gap="xs" wrap="wrap">
              <Anchor component={Link} to={`/admin/users/${u.id}`} fw={600} style={{ overflowWrap: 'anywhere' }}>
                {fullName(u)}
              </Anchor>
              <ListHint hint={u.listHint} />
              {u.movedOutAt && (
                <Badge variant="light" color="blue" leftSection={<IconArrowBackUp size={12} />} data-testid="returning">
                  {t('admin.applications.returning', { at: formatDate(u.movedOutAt, i18n.language) })}
                </Badge>
              )}
              {u.rejectedAt && (
                <Badge variant="light" color="red" leftSection={<IconBan size={12} />} data-testid="rejected-before">
                  {t('admin.applications.rejectedBefore', { at: formatDate(u.rejectedAt, i18n.language) })}
                </Badge>
              )}
            </Group>
            <Group gap="xs" c="dimmed" fz="sm" wrap="wrap">
              <Text span inherit>{u.phone}</Text>
              {u.residencies.length > 0 && (
                <Text span inherit>{u.residencies.map((r) => premisePlace(t, r)).join('; ')}</Text>
              )}
              <Text span inherit>{formatDateTime(u.createdAt, i18n.language)}</Text>
            </Group>
            {u.applicationNote && (
              <Group gap={6} wrap="nowrap" align="flex-start" data-testid="application-note">
                <IconMessage size={16} style={{ flexShrink: 0, marginTop: 2 }} aria-label={t('admin.applications.note')} />
                <Text size="sm" style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>{u.applicationNote}</Text>
              </Group>
            )}
          </Stack>
        </Group>
        <Group gap="xs" wrap="nowrap">
          <Button size="xs" color="green" leftSection={<IconCheck size={16} />} loading={busy} onClick={() => action.mutate({ id: u.id, action: 'approve' })}>
            {t('admin.applications.approve')}
          </Button>
          <RejectApplicationButton size="xs" color="red" variant="light" leftSection={<IconX size={16} />} disabled={busy}
            name={fullName(u)} onReject={(reason) => action.mutate({ id: u.id, action: 'reject', reason })}>
            {t('admin.applications.reject')}
          </RejectApplicationButton>
        </Group>
      </Group>
      {action.error && (
        <Text c="red" size="xs" mt={4}>
          {errorText(t, action.error)}
        </Text>
      )}
    </Paper>
  )
}

/**
 * Pending applications as rows that wrap on narrow screens, each with Approve and Reject; with onSelect, each has a
 * box to pick it for approving several at once.
 */
export function ApplicationList({ users, selected, onSelect }: { users: AdminUser[]; selected?: Set<number>; onSelect?(id: number, on: boolean): void }) {
  return (
    <Stack gap="xs">
      {users.map((u) => (
        <Item key={u.id} u={u} selected={selected?.has(u.id)} onSelect={onSelect ? (on) => onSelect(u.id, on) : undefined} />
      ))}
    </Stack>
  )
}
