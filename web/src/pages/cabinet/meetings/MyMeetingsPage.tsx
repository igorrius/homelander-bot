import { Alert, Badge, Card, Group, Loader, Stack, Text, Title, UnstyledButton } from '@mantine/core'
import { IconBuildingBank } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useMyMeetings, voteWaits, type MyMeetingRow } from '../../../api/meetings'
import { formatDay } from '../../../api/property'
import { EmptyState } from '../../../components/EmptyState'
import { errorText } from '../../../lib/errors'
import { MeetingStateBadge, TrialBadge } from '../../admin/MeetingsAdminPage'
import { VoteBadge } from './parts'

/** One meeting in a list: until when people vote and where the person's own votes stand. */
export function MeetingListCard({ m }: { m: MyMeetingRow }) {
  const { t, i18n } = useTranslation()
  const waits = m.votes.some(voteWaits)
  return (
    <UnstyledButton component={Link} to={`/my/meetings/${m.id}`} data-testid={`my-meeting-${m.id}`}>
      <Card withBorder padding="md">
        <Stack gap={6}>
          <Group justify="space-between" align="flex-start" wrap="nowrap" gap="sm">
            <Text fw={600} style={{ minWidth: 0 }}>{m.title}</Text>
            {waits ? <Badge color="orange" variant="light" tt="none" style={{ flexShrink: 0 }}>{t('cabinet.meetings.yourTurn')}</Badge>
              : m.state === 'open' && m.votes.length > 0 ? <VoteBadge v={m.votes[0]} /> : <MeetingStateBadge state={m.state} />}
          </Group>
          {m.trial && <Group><TrialBadge /></Group>}
          <Text size="sm" c="dimmed">
            {m.state === 'open' ? t('cabinet.meetings.until', { day: formatDay(m.surveyTo, i18n.language) }) : t('cabinet.meetings.held', { day: formatDay(m.heldOn, i18n.language) })}
            {` · ${t('cabinet.meetings.questions', { count: m.questionCount })}`}
          </Text>
        </Stack>
      </Card>
    </UnstyledButton>
  )
}

/** The general meetings a resident can read, and vote in with a confirmed share. */
export function MyMeetingsPage() {
  const { t } = useTranslation()
  const list = useMyMeetings()
  return (
    <Stack gap="lg">
      <Group gap="sm">
        <IconBuildingBank size={26} stroke={1.6} color="var(--mantine-color-teal-filled)" />
        <Title order={1} size="h2">{t('meetings.title')}</Title>
      </Group>
      <Text c="dimmed">{t('cabinet.meetings.intro')}</Text>
      {list.isPending && <Loader />}
      {list.isError && <Alert color="red">{errorText(t, list.error)}</Alert>}
      {list.data?.length === 0 && <EmptyState icon={IconBuildingBank} title={t('cabinet.meetings.empty')} />}
      {list.data && list.data.length > 0 && <Stack gap="sm">{list.data.map((m) => <MeetingListCard key={m.id} m={m} />)}</Stack>}
    </Stack>
  )
}
