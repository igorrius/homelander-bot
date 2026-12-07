import { Alert, Anchor, Card, Group, Loader, Pagination, SegmentedControl, Stack, Table, Text } from '@mantine/core'
import { IconRobot } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useSummary } from '../../api/admin'
import { proposalPageSize, useProposals } from '../../api/proposals'
import { CountBadge } from '../../components/CountBadge'
import { PageHeader } from '../../components/PageHeader'
import { errorText } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'
import { ProposalStatusBadge } from './ProposalStatusBadge'

/** Agents' proposals: changes an AI agent asked for that wait for an admin. */
export function ProposalsPage() {
  const { t, i18n } = useTranslation()
  const [status, setStatus] = useState('pending')
  const [page, setPage] = useState(1)
  const list = useProposals(status, page)
  const pending = useSummary().data?.pendingProposals ?? 0
  const pages = Math.max(1, Math.ceil((list.data?.total ?? 0) / proposalPageSize))
  return (
    <Stack>
      <PageHeader icon={IconRobot} title={t('admin.proposals.title')} description={t('admin.proposals.hint')} />
      <SegmentedControl w="fit-content" value={status} onChange={(v) => { setStatus(v); setPage(1) }}
        data={[{
          value: 'pending',
          label: (
            <Group gap={6} wrap="nowrap" justify="center">
              {t('admin.proposals.filter.pending')}
              {pending > 0 && <CountBadge size="sm" color="yellow" variant="filled" n={pending} data-testid="proposals-pending-count" />}
            </Group>
          ),
        }, { value: '', label: t('admin.proposals.filter.all') }]} />
      <Card p={0}>
        {list.isPending ? (
          <Loader m="md" size="sm" />
        ) : list.isError ? (
          <Alert m="md" color="red">{errorText(t, list.error)}</Alert>
        ) : list.data.items.length === 0 ? (
          <Text m="md" size="sm" c="dimmed">{t(status === 'pending' ? 'admin.proposals.emptyPending' : 'admin.proposals.empty')}</Text>
        ) : (
          <Table.ScrollContainer minWidth={560}>
            <Table verticalSpacing="sm" highlightOnHover>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>{t('admin.proposals.col.summary')}</Table.Th>
                  <Table.Th>{t('admin.proposals.col.agent')}</Table.Th>
                  <Table.Th>{t('admin.proposals.col.created')}</Table.Th>
                  <Table.Th>{t('admin.proposals.col.status')}</Table.Th>
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {list.data.items.map((p) => (
                  <Table.Tr key={p.id}>
                    <Table.Td>
                      <Anchor component={Link} to={`/admin/proposals/${p.id}`} size="sm">{p.summary}</Anchor>
                    </Table.Td>
                    <Table.Td>
                      <Text size="sm">{p.agent}</Text>
                      {p.user && <Text size="xs" c="dimmed">{t('admin.proposals.for', { name: p.user.name })}</Text>}
                    </Table.Td>
                    <Table.Td><Text size="sm">{formatDateTime(p.createdAt, i18n.language)}</Text></Table.Td>
                    <Table.Td><ProposalStatusBadge status={p.status} /></Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        )}
      </Card>
      {pages > 1 && (
        <Group justify="center"><Pagination value={page} onChange={setPage} total={pages} /></Group>
      )}
    </Stack>
  )
}
