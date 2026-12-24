import { meetingReportFile } from '../../../api/meetingReports'
import { ReportPdfButton } from '../../../components/ReportPanel'
import { Alert, Anchor, Badge, Button, Card, Group, Loader, Progress, SimpleGrid, Stack, Tabs, Text, Title } from '@mantine/core'
import { IconHome, IconListNumbers } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { Link, useParams } from 'react-router'
import { paperFits, useMyMeeting, voteWaits, type MyMeeting, type MyVote } from '../../../api/meetings'
import { formatDay } from '../../../api/property'
import { BackLink } from '../../../components/BackLink'
import { CountBadge } from '../../../components/CountBadge'
import { QuestionVotes, VerdictBadge } from '../../../components/meetings/QuestionVotes'
import { Turnout } from '../../../components/meetings/Turnout'
import { RenderedPage } from '../../../components/RenderedPage'
import { formatArea, formatPart } from '../../../lib/area'
import { errorText } from '../../../lib/errors'
import { voteRefusal } from '../../../lib/voteRefusal'
import { MeetingStateBadge, TrialBadge } from '../../admin/MeetingsAdminPage'
import { PaperSheet, QuestionBody, VoteBadge, VoteShares } from './parts'

function VoteCard({ m, v }: { m: MyMeeting; v: MyVote }) {
  const { t } = useTranslation()
  const settling = v.sheet?.state === 'checking' || v.sheet?.state === 'confirm'
  const go = v.sheet?.state === 'unsigned' && !v.no ? 'sign' : voteWaits(v) ? 'vote' : settling || v.ballot || v.sheet?.state === 'refused' ? 'see' : null
  return (
    <Card withBorder data-testid={`my-vote-${v.id}`}>
      <Stack gap="sm">
        <Group justify="space-between" align="flex-start" wrap="nowrap" gap="sm"><VoteShares v={v} /><VoteBadge v={v} /></Group>
        {v.no && !v.ballot && !settling && <Text size="sm">{voteRefusal(t, v.no)}</Text>}
        {go && (
          <Button component={Link} to={`/my/meetings/${m.id}/votes/${v.id}`} variant={go === 'see' ? 'default' : 'filled'} style={{ alignSelf: 'flex-start' }}
            data-testid="vote-go">{t(`cabinet.meetings.vote.go.${go}`)}</Button>
        )}
        {paperFits(v) && <PaperSheet m={m} v={v} />}
      </Stack>
    </Card>
  )
}

function Voted({ m }: { m: MyMeeting }) {
  const { t, i18n } = useTranslation()
  const x = m.turnout
  if (!x) return null
  return (
    <Card withBorder data-testid="my-meeting-turnout">
      <Stack gap="xs">
        <Group justify="space-between" gap="xs">
          <Text size="sm" c="dimmed">{t('meetings.stats.voted')}</Text>
          <Text size="sm" fw={600}>{formatPart(x.voted, x.area, i18n.language)}</Text>
        </Group>
        <Progress value={x.area ? (x.voted * 100) / x.area : 0} aria-label={t('meetings.stats.voted')} />
        <Text size="xs" c="dimmed">
          {t('meetings.stats.votedNote', { voted: formatArea(x.voted, i18n.language), area: formatArea(x.area, i18n.language) })}
          {`. ${t('cabinet.meetings.took', { n: x.full + x.part, of: x.premises })}`}
        </Text>
      </Stack>
    </Card>
  )
}

function Questions({ m }: { m: MyMeeting }) {
  const { t } = useTranslation()
  return (
    <Stack>
      {m.results && <Text size="sm" c="dimmed">{t(m.state === 'closed' ? 'meetings.results.final' : 'cabinet.meetings.running')}</Text>}
      {m.questions.map((q, i) => {
        const r = m.results?.find((x) => x.questionId === q.id)
        return (
          <Card key={q.id} withBorder data-testid={`my-question-${i + 1}`}>
            <Stack gap="sm">
              <Group justify="space-between" align="flex-start" gap="xs">
                <Text fw={600} style={{ flex: '1 1 260px', minWidth: 0 }}>{i + 1}. {q.title}</Text>
                {r ? <VerdictBadge r={r} /> : q.withdrawn && <Badge color="gray" variant="light" tt="none">{t('meetings.results.verdict.withdrawn')}</Badge>}
              </Group>
              <QuestionBody q={q} />
              {!q.onSheet && !q.withdrawn && <Text size="sm" c="dimmed">{t('cabinet.meetings.atMeeting')}</Text>}
              {r && <QuestionVotes r={r} words={m.answers} />}
            </Stack>
          </Card>
        )
      })}
    </Stack>
  )
}

function Body({ m }: { m: MyMeeting }) {
  const { t, i18n } = useTranslation()
  const day = (d: string) => formatDay(d, i18n.language)
  const facts: [string, string][] = [
    [t('cabinet.meetings.facts.held'), [day(m.heldOn), m.heldAt, m.place].filter(Boolean).join(', ')],
    [t('cabinet.meetings.facts.survey'), `${day(m.surveyFrom)} – ${day(m.surveyTo)}`],
    [t('meetings.form.surveyor'), m.surveyor],
  ]
  const took = m.turnout ? m.turnout.full + m.turnout.part : 0
  return (
    <Stack gap="lg">
      <Stack gap="xs">
        <Title order={1} size="h2">{m.title}</Title>
        <Group gap="xs"><MeetingStateBadge state={m.state} />{m.trial && <TrialBadge />}<Text size="sm" c="dimmed">{m.organisation}</Text></Group>
      </Stack>
      {m.trial && <Alert color="violet" variant="light">{t('cabinet.meetings.trial')}</Alert>}
      {m.state === 'cancelled' && <Alert color="red" variant="light">{t('meetings.cancel.because', { reason: m.cancelReason })}</Alert>}
      <SimpleGrid cols={{ base: 1, sm: 3 }} spacing="sm">
        {facts.filter(([, v]) => v).map(([k, v]) => <div key={k}><Text size="xs" c="dimmed">{k}</Text><Text size="sm">{v}</Text></div>)}
      </SimpleGrid>
      {m.introHtml && <RenderedPage html={m.introHtml} />}
      {m.votes.length > 0 ? (
        <Stack gap="sm">
          <Title order={2} size="h4">{t('cabinet.meetings.vote.title', { count: m.votes.length })}</Title>
          {m.votes.map((v) => <VoteCard key={v.id} m={m} v={v} />)}
        </Stack>
      ) : m.state === 'open' && (
        <Alert color="gray" variant="light">
          <Text size="sm">{t('cabinet.meetings.noVotes')} <Anchor component={Link} to="/my" size="sm">{t('cabinet.meetings.noVotesLink')}</Anchor></Text>
        </Alert>
      )}
      <Voted m={m} />
      {m.seeTurnout && <ReportPdfButton path={(lang) => `/me/meetings/${m.id}/report?lang=${lang}`} file={meetingReportFile(m.id, 'all', '', 'pdf', 'open')} />}
      {m.seeTurnout ? (
        <Tabs defaultValue="questions" keepMounted={false}>
          <Tabs.List mb="md">
            <Tabs.Tab value="questions" leftSection={<IconListNumbers size={16} />} rightSection={<CountBadge n={m.questions.length} variant="light" />}>{t('meetings.tabs.questions')}</Tabs.Tab>
            <Tabs.Tab value="turnout" leftSection={<IconHome size={16} />} rightSection={took > 0 && <CountBadge n={took} variant="light" />}>{t('meetings.tabs.turnout')}</Tabs.Tab>
          </Tabs.List>
          <Tabs.Panel value="questions"><Questions m={m} /></Tabs.Panel>
          <Tabs.Panel value="turnout"><Turnout id={m.id} mine /></Tabs.Panel>
        </Tabs>
      ) : <Questions m={m} />}
    </Stack>
  )
}

/** A general meeting for a resident: their votes, the questions and, where the voting lets them, the count. */
export function MyMeetingPage() {
  const { t } = useTranslation()
  const m = useMyMeeting(Number(useParams().id))
  return (
    <Stack gap="lg">
      <BackLink to="/my/meetings">{t('meetings.title')}</BackLink>
      {m.isPending && <Loader />}
      {m.isError && <Alert color="red">{errorText(t, m.error)}</Alert>}
      {m.data && <Body m={m.data} />}
    </Stack>
  )
}
