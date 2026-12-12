import { Alert, Badge, Card, Group, Pagination, Skeleton, Stack, Tabs, Text, Title, UnstyledButton } from '@mantine/core'
import { IconChartBar } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'
import { ApiError } from '../../api/client'
import { cabinetPageSize, useCabinetPolls, type CabinetPoll } from '../../api/polls'
import { useMyQuestionnaires } from '../../api/questionnaires'
import { EmptyState } from '../../components/EmptyState'
import { errorText } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'
import { NotFoundPage } from '../NotFoundPage'
import { QuestionnaireListCard } from './questionnaires/QuestionnairesPage'

/** One poll in a list: question, until when, turnout, and whether it waits for this person. */
export function PollListCard({ poll }: { poll: CabinetPoll }) {
  const { t, i18n } = useTranslation()
  const open = poll.state === 'open'
  return (
    <UnstyledButton component={Link} to={`/my/polls/${poll.id}`} data-testid={`cabinet-poll-${poll.id}`}>
      <Card withBorder padding="md">
        <Stack gap={6}>
          <Group justify="space-between" align="flex-start" wrap="nowrap" gap="sm">
            <Text fw={600} style={{ minWidth: 0 }}>{poll.question}</Text>
            {open && poll.myTurn && <Badge color="orange" variant="light" style={{ flex: 'none' }}>{t('cabinet.polls.yourTurn')}</Badge>}
            {!open && <Badge color={poll.state === 'cancelled' ? 'red' : 'gray'} variant="light" style={{ flex: 'none' }}>{t(`cabinet.polls.state.${poll.state}`)}</Badge>}
          </Group>
          <Text size="sm" c="dimmed">
            {open ? t('cabinet.polls.until', { date: formatDateTime(poll.endsAt, i18n.language) })
              : t('cabinet.polls.closed', { date: formatDateTime(poll.closedAt, i18n.language) })}
            {poll.state !== 'cancelled' && ` · ${t(`cabinet.polls.turnout.${poll.count}`, { voted: poll.voted, eligible: poll.eligible })}`}
          </Text>
        </Stack>
      </Card>
    </UnstyledButton>
  )
}

/** Every poll of a tab, whatever its kind: advanced ones (forms) first, then simple votes; one empty state. */
function List({ tab }: { tab: 'open' | 'finished' }) {
  const { t } = useTranslation()
  const [page, setPage] = useState(1)
  const polls = useCabinetPolls(tab, page)
  const qs = useMyQuestionnaires(tab)
  if (polls.error instanceof ApiError && polls.error.status === 404) return <NotFoundPage />
  if (polls.isPending || qs.isPending) return <Skeleton h={90} radius="md" />
  if (polls.isError) return <Alert color="red">{errorText(t, polls.error)}</Alert>
  if (qs.isError) return <Alert color="red">{errorText(t, qs.error)}</Alert>
  if (polls.data.total === 0 && qs.data.items.length === 0) {
    return (
      <Card>
        <EmptyState icon={IconChartBar} title={t(`cabinet.polls.empty.${tab}`)} />
      </Card>
    )
  }
  return (
    <Stack>
      {page === 1 && qs.data.items.map((q) => <QuestionnaireListCard key={`q${q.id}`} q={q} />)}
      {polls.data.items.map((p) => (
        <PollListCard key={p.id} poll={p} />
      ))}
      {polls.data.total > cabinetPageSize && (
        <Pagination total={Math.ceil(polls.data.total / cabinetPageSize)} value={page} onChange={setPage} style={{ alignSelf: 'center' }} />
      )}
    </Stack>
  )
}

/** Open and finished polls of the community, of both kinds. */
export function PollsPage() {
  const { t } = useTranslation()
  const [params, setParams] = useSearchParams()
  const tab = params.get('tab') === 'finished' ? 'finished' : 'open'
  return (
    <Stack gap="lg">
      <Stack gap={2}>
        <Title order={1} size="h2">{t('cabinet.polls.title')}</Title>
        <Text c="dimmed">{t('cabinet.polls.subtitle')}</Text>
      </Stack>
      <Tabs value={tab} onChange={(v) => setParams({ tab: v ?? 'open' }, { replace: true })} keepMounted={false}>
        <Tabs.List mb="md">
          <Tabs.Tab value="open">{t('cabinet.polls.tabs.open')}</Tabs.Tab>
          <Tabs.Tab value="finished">{t('cabinet.polls.tabs.finished')}</Tabs.Tab>
        </Tabs.List>
        <Tabs.Panel value="open"><List tab="open" /></Tabs.Panel>
        <Tabs.Panel value="finished"><List tab="finished" /></Tabs.Panel>
      </Tabs>
    </Stack>
  )
}
