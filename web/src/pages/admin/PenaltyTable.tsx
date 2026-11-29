import { Anchor, Badge, Group, Stack, Table, Text } from '@mantine/core'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useLiftPenalty, type Penalty, type PenaltyState } from '../../api/penalties'
import { ConfirmButton } from '../../components/ConfirmButton'
import { errorText } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'
import { personName, personPath, useUntil } from '../../lib/penalties'
import { AnnulledBadge } from './PenaltyAppealCard'

const stateColor: Record<PenaltyState, string> = {
  pending: 'yellow', active: 'red', expired: 'gray', lifted: 'teal', lifted_in_telegram: 'teal', replaced: 'gray',
  failed: 'orange', cancelled: 'gray', done: 'gray',
}

export function PenaltyStateBadge({ state }: { state: PenaltyState }) {
  const { t } = useTranslation()
  return (
    <Badge variant="light" color={stateColor[state]} style={{ flexShrink: 0, maxWidth: 'none' }}>
      {t(`admin.penalties.state.${state}`)}
    </Badge>
  )
}

/** Penalties as a table: who, what, where, until when, who gave it; with lift when asked for. */
export function PenaltyTable({ items, withPerson = true, canLift = false }: { items: Penalty[]; withPerson?: boolean; canLift?: boolean }) {
  const { t, i18n } = useTranslation()
  const lift = useLiftPenalty()
  const until = useUntil()
  return (
    <Stack gap="xs">
      {lift.isError && <Text c="red" size="sm">{errorText(t, lift.error)}</Text>}
      <Table.ScrollContainer minWidth={withPerson ? 720 : 560}>
        <Table striped verticalSpacing="sm">
          <Table.Thead>
            <Table.Tr>
              {withPerson && <Table.Th>{t('admin.penalties.col.person')}</Table.Th>}
              <Table.Th>{t('admin.penalties.col.kind')}</Table.Th>
              <Table.Th>{t('admin.penalties.col.chats')}</Table.Th>
              <Table.Th>{t('admin.penalties.col.until')}</Table.Th>
              <Table.Th>{t('admin.penalties.col.issued')}</Table.Th>
              <Table.Th />
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {items.map((p) => (
              <Table.Tr key={p.id}>
                {withPerson && (
                  <Table.Td>
                    <Anchor component={Link} to={personPath(p.person)} size="sm">
                      {personName(p.person)}
                    </Anchor>
                  </Table.Td>
                )}
                <Table.Td>
                  <Group gap={6} wrap="wrap">
                    <Anchor component={Link} to={`/admin/modules/penalties/${p.id}`} size="sm" fw={500}>
                      {t(`admin.penalties.kind.${p.kind}`)}
                    </Anchor>
                    <PenaltyStateBadge state={p.state} />
                    {p.annulledAt && <AnnulledBadge />}
                  </Group>
                  {p.rule && (
                    <Anchor href={p.rule.url} target="_blank" rel="noopener" size="xs">{t('admin.penalties.rule.number', { n: p.rule.anchor })}</Anchor>
                  )}
                  {p.note && <Text size="xs" c="dimmed" lineClamp={1}>{p.note}</Text>}
                </Table.Td>
                <Table.Td>
                  <Text size="sm">{p.chats.map((c) => c.title || `#${c.chatId}`).join(', ')}</Text>
                </Table.Td>
                <Table.Td>
                  <Text size="sm">{until(p)}</Text>
                </Table.Td>
                <Table.Td>
                  <Text size="sm">{p.issuedBy?.name ?? '—'}</Text>
                  <Text size="xs" c="dimmed">{formatDateTime(p.createdAt, i18n.language)}</Text>
                </Table.Td>
                <Table.Td ta="right">
                  {canLift && (p.state === 'active' || p.state === 'pending') && (
                    <ConfirmButton size="xs" variant="light" color="teal" message={t('admin.penalties.liftMessage', { name: personName(p.person) })}
                      onConfirm={() => lift.mutate({ id: p.id })} loading={lift.isPending && lift.variables?.id === p.id}>
                      {t('admin.penalties.lift')}
                    </ConfirmButton>
                  )}
                </Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
    </Stack>
  )
}
