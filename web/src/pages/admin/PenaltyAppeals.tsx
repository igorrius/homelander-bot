import { Alert, Anchor, Group, Loader, Stack, Table, Text } from '@mantine/core'
import { IconMessageCircleCheck } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useAppeals } from '../../api/penalties'
import { EmptyState } from '../../components/EmptyState'
import { errorText } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'
import { personName, personPath } from '../../lib/penalties'
import { PenaltyPager } from './PenaltiesPage'
import { AnnulledBadge, AppealStateBadge } from './PenaltyAppealCard'

/** The Appeals tab: open appeals first (oldest first), then decided ones. */
export function PenaltyAppeals() {
  const { t, i18n } = useTranslation()
  const [page, setPage] = useState(1)
  const q = useAppeals(page)
  if (q.isPending) return <Loader />
  if (q.isError) return <Alert color="red">{errorText(t, q.error)}</Alert>
  if (q.data.items.length === 0) return <EmptyState icon={IconMessageCircleCheck} title={t('admin.penalties.appeals.empty')} />
  return (
    <Stack gap={0}>
      <Table.ScrollContainer minWidth={760}>
        <Table striped verticalSpacing="sm">
          <Table.Thead>
            <Table.Tr>
              <Table.Th>{t('admin.penalties.col.person')}</Table.Th>
              <Table.Th>{t('admin.penalties.appeals.col.penalty')}</Table.Th>
              <Table.Th w="34%">{t('admin.penalties.appeals.col.text')}</Table.Th>
              <Table.Th>{t('admin.penalties.appeals.col.submitted')}</Table.Th>
              <Table.Th>{t('admin.penalties.appeals.col.state')}</Table.Th>
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {q.data.items.map(({ appeal, penalty: p }) => (
              <Table.Tr key={appeal.id}>
                <Table.Td>
                  <Anchor component={Link} to={personPath(p.person)} size="sm">{personName(p.person)}</Anchor>
                </Table.Td>
                <Table.Td>
                  <Group gap={6} wrap="wrap">
                    <Anchor component={Link} to={`/admin/modules/penalties/${p.id}`} size="sm" fw={500}>
                      {t(`admin.penalties.kind.${p.kind}`)}
                    </Anchor>
                    {p.annulledAt && <AnnulledBadge />}
                  </Group>
                  <Text size="xs" c="dimmed">{p.chats.map((c) => c.title || `#${c.chatId}`).join(', ')}</Text>
                </Table.Td>
                <Table.Td>
                  <Text size="sm" lineClamp={2} style={{ overflowWrap: 'anywhere' }}>{appeal.text}</Text>
                </Table.Td>
                <Table.Td>
                  <Text size="sm">{formatDateTime(appeal.createdAt, i18n.language)}</Text>
                  <Text size="xs" c="dimmed">{t(`admin.penalties.appeal.via.${appeal.via}`)}</Text>
                </Table.Td>
                <Table.Td>
                  <AppealStateBadge state={appeal.state} />
                </Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
      <PenaltyPager total={q.data.total} page={page} onChange={setPage} />
    </Stack>
  )
}
