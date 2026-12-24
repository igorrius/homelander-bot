import { Anchor, Badge, Button, Card, Group, Stack, Text } from '@mantine/core'
import { IconFile, IconPrinter } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { mySheetURL, type GivenAnswer, type MeetingSettings, type MyMeeting, type MyQuestion, type MyVote } from '../../../api/meetings'
import { RenderedPage } from '../../../components/RenderedPage'
import { formatArea } from '../../../lib/area'
import { premiseLabel } from '../../../lib/premises'

/** Where a vote stands, in one badge. */
export function VoteBadge({ v }: { v: MyVote }) {
  const { t } = useTranslation()
  const [state, color] = v.sheet?.state === 'checking' || v.sheet?.state === 'confirm' ? ['checking', 'yellow'] : v.ballot ? ['counted', 'teal']
    : v.no ? ['none', 'gray'] : v.sheet?.state === 'unsigned' ? ['unsigned', 'orange'] : ['waits', 'orange']
  return <Badge color={color} variant="light" tt="none" style={{ flexShrink: 0 }}>{t(`cabinet.meetings.vote.state.${state}`)}</Badge>
}

/** The premises a vote is for, whose they are and how much the vote weighs. */
export function VoteShares({ v }: { v: MyVote }) {
  const { t, i18n } = useTranslation()
  return (
    <div style={{ minWidth: 0 }}>
      <Text fw={600}>{v.shares.map((s) => `${s.house ? `${s.house}, ` : ''}${premiseLabel(t, s)}`).join('; ')}</Text>
      {v.rep && <Text size="sm">{t('cabinet.meetings.vote.for', { name: v.owner })}</Text>}
      <Text size="sm" c="dimmed">
        {v.shares.length === 1 && v.shares[0].share !== '1' && `${t('meetings.voters.share')} ${v.shares[0].share}, `}
        {t('cabinet.meetings.vote.weight', { weight: formatArea(v.weight, i18n.language) })}
      </Text>
    </div>
  )
}

/** The question's draft decision and its attachments. */
export function QuestionBody({ q }: { q: MyQuestion }) {
  return (
    <>
      {q.html && <RenderedPage html={q.html} />}
      {q.files.length > 0 && (
        <Group gap="md">
          {q.files.map((f) => (
            <Anchor key={f.id} href={f.url} target="_blank" rel="noopener" size="sm"><Group gap={4} wrap="nowrap"><IconFile size={14} />{f.name}</Group></Anchor>
          ))}
        </Group>
      )}
    </>
  )
}

/** The answers given, one line a question. */
export function AnswersList({ m, answers }: { m: MyMeeting; answers: GivenAnswer[] }) {
  const word = new Map(answers.map((a) => [a.questionId, m.answers[a.answer]]))
  return (
    <Card withBorder p={0} data-testid="given-answers">
      {m.questions.map((q, i) => ({ q, n: i + 1 })).filter(({ q }) => word.has(q.id)).map(({ q, n }, i) => (
        <Group key={q.id} justify="space-between" wrap="nowrap" align="flex-start" px="lg" py="xs" style={i > 0 ? { borderTop: '1px solid var(--mantine-color-default-border)' } : undefined}>
          <Text size="sm" style={{ minWidth: 0 }}>{n}. {q.title}</Text>
          <Text size="sm" fw={600} style={{ flexShrink: 0 }}>{word.get(q.id)}</Text>
        </Group>
      ))}
    </Card>
  )
}

/** The paper way: the person's sheet with their data, answered by hand. */
export function PaperSheet({ m, v }: { m: MyMeeting; v: MyVote }) {
  const { t } = useTranslation()
  return (
    <Stack gap="xs" align="flex-start">
      <Text size="sm" c="dimmed">{t('cabinet.meetings.paper.hint', words(m.answers))}</Text>
      <Button variant="default" size="xs" component="a" href={mySheetURL(m.id, v.id)} target="_blank" rel="noopener" leftSection={<IconPrinter size={14} />}
        data-testid="paper-sheet">{t('cabinet.meetings.paper.open')}</Button>
    </Stack>
  )
}

const words = (a: MeetingSettings['answers']) => ({ for: a.for, against: a.against })
