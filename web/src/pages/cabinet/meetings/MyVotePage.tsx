import { Alert, Anchor, Button, Card, Group, Loader, SimpleGrid, Stack, Text, Title } from '@mantine/core'
import { IconArrowRight, IconDownload, IconFileTypePdf, IconPencil } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useParams } from 'react-router'
import { isVoted, useMyMeeting, usePrepareSheet, type Answer, type GivenAnswer, type MyMeeting, type MyVote } from '../../../api/meetings'
import { mySignPDFURL, useMySignDoc } from '../../../api/signatures'
import { BackLink } from '../../../components/BackLink'
import { SignPanel } from '../../../components/signatures/SignPanel'
import { errorText } from '../../../lib/errors'
import { voteRefusal } from '../../../lib/voteRefusal'
import { AnswersList, QuestionBody, VoteBadge, VoteShares } from './parts'

const answerColor: Record<Answer, string> = { for: 'teal', against: 'red', abstain: 'gray' }

/** Step one: an answer to every question. */
function AnswersForm({ m, v, given, onDone, onCancel }: { m: MyMeeting; v: MyVote; given: GivenAnswer[]; onDone(): void; onCancel?(): void }) {
  const { t } = useTranslation()
  const prepare = usePrepareSheet(m.id, v.id)
  const [answers, setAnswers] = useState<Record<number, Answer>>(() => Object.fromEntries(given.map((a) => [a.questionId, a.answer])))
  const asked = m.questions.map((q, i) => ({ q, n: i + 1 })).filter(({ q }) => isVoted(q))
  const left = asked.filter(({ q }) => !answers[q.id])
  const choices = (['for', 'against', 'abstain'] as const).filter((a) => m.answers[a])
  const refused = prepare.error?.fields.vote
  return (
    <Stack>
      <div>
        <Title order={2} size="h4">{t('cabinet.meetings.answer.title')}</Title>
        <Text size="sm" c="dimmed">{t('cabinet.meetings.answer.hint')}</Text>
      </div>
      {asked.map(({ q, n }) => (
        <Card key={q.id} withBorder id={`q-${n}`} data-testid={`answer-${n}`} style={{ scrollMarginTop: 80 }}>
          <Stack gap="sm">
            <Text fw={600}>{n}. {q.title}</Text>
            <QuestionBody q={q} />
            <SimpleGrid cols={choices.length} spacing="xs" role="group" aria-label={q.title}>
              {choices.map((a) => (
                <Button key={a} variant={answers[q.id] === a ? 'filled' : 'default'} color={answerColor[a]} aria-pressed={answers[q.id] === a} px="xs" h="auto" mih={42}
                  styles={{ label: { whiteSpace: 'normal', overflowWrap: 'anywhere' } }} onClick={() => setAnswers((x) => ({ ...x, [q.id]: a }))}>{m.answers[a]}</Button>
              ))}
            </SimpleGrid>
          </Stack>
        </Card>
      ))}
      <Card withBorder>
        <Stack gap="sm">
          <Text size="sm">
            {left.length === 0 ? t('cabinet.meetings.answer.all') : <>
              {t('cabinet.meetings.answer.left')} {left.map(({ n }, i) => <span key={n}>{i > 0 && ', '}<Anchor size="sm" href={`#q-${n}`}>{n}</Anchor></span>)}
            </>}
          </Text>
          {prepare.isError && <Text size="sm" c="red" role="alert">{refused ? voteRefusal(t, refused) : errorText(t, prepare.error)}</Text>}
          <Group gap="xs">
            <Button rightSection={<IconArrowRight size={16} />} disabled={left.length > 0} loading={prepare.isPending} data-testid="answers-next"
              onClick={() => prepare.mutate(asked.map(({ q }) => ({ questionId: q.id, answer: answers[q.id] })), { onSuccess: () => { onDone(); window.scrollTo({ top: 0 }) } })}>
              {t('cabinet.meetings.answer.next')}
            </Button>
            {onCancel && <Button variant="default" onClick={onCancel}>{t('common.cancel')}</Button>}
          </Group>
        </Stack>
      </Card>
    </Stack>
  )
}

/** Step two: the sheet as a PDF to look through, and its signing. */
function SheetToSign({ m, v, sheet, onEdit }: { m: MyMeeting; v: MyVote; sheet: NonNullable<MyVote['sheet']>; onEdit(): void }) {
  const { t } = useTranslation()
  const doc = useMySignDoc(sheet.documentId)
  return (
    <Stack>
      <div>
        <Title order={2} size="h4">{t('cabinet.meetings.sheet.title')}</Title>
        <Text size="sm" c="dimmed">{t(v.ballot ? 'cabinet.meetings.sheet.hintAgain' : 'cabinet.meetings.sheet.hint')}</Text>
      </div>
      <Group gap="xs">
        <Button leftSection={<IconFileTypePdf size={16} />} variant="light" component="a" href={mySignPDFURL(sheet.documentId)} target="_blank" rel="noopener"
          data-testid="sheet-open">{t('cabinet.meetings.sheet.open')}</Button>
        <Button leftSection={<IconDownload size={16} />} variant="light" component="a" href={mySignPDFURL(sheet.documentId, true)}>{t('signatures.my.download')}</Button>
      </Group>
      <AnswersList m={m} answers={sheet.answers} />
      {!v.no && <Button leftSection={<IconPencil size={16} />} variant="default" style={{ alignSelf: 'flex-start' }} onClick={onEdit} data-testid="answers-edit">{t('cabinet.meetings.sheet.edit')}</Button>}
      {v.no ? <Alert color="gray" variant="light">{voteRefusal(t, v.no)}</Alert>
        : doc.isPending ? <Loader /> : doc.isError ? <Alert color="red">{errorText(t, doc.error)}</Alert> : <SignPanel d={doc.data} />}
    </Stack>
  )
}

/** A vote already given, or signed and still being checked. */
function Given({ m, v, onAgain }: { m: MyMeeting; v: MyVote; onAgain(): void }) {
  const { t } = useTranslation()
  const settling = v.sheet?.state === 'checking' || v.sheet?.state === 'confirm' ? v.sheet : null
  const answers = settling ? settling.answers : v.ballot?.answers
  const doc = settling?.documentId ?? v.ballot?.documentId
  return (
    <Stack>
      {settling ? <Alert color="yellow" variant="light">{t(`cabinet.meetings.given.${settling.state}`)}</Alert>
        : <Alert color="teal" variant="light">{t(v.ballot?.electronic ? 'cabinet.meetings.given.electronic' : `cabinet.meetings.given.${v.ballot?.way}`)}</Alert>}
      {answers ? <AnswersList m={m} answers={answers} /> : <Text size="sm" c="dimmed">{t('cabinet.meetings.given.hidden')}</Text>}
      <Group gap="xs">
        {!!doc && <Button variant="light" leftSection={<IconFileTypePdf size={16} />} component="a" href={mySignPDFURL(doc)} target="_blank" rel="noopener">{t('cabinet.meetings.sheet.open')}</Button>}
        {!v.no && <Button variant="default" leftSection={<IconPencil size={16} />} onClick={onAgain} data-testid="vote-again">{t('cabinet.meetings.given.again')}</Button>}
      </Group>
      {!v.no && <Text size="sm" c="dimmed">{t('cabinet.meetings.given.againHint')}</Text>}
    </Stack>
  )
}

function Vote({ m, v }: { m: MyMeeting; v: MyVote }) {
  const { t } = useTranslation()
  const [editing, setEditing] = useState(false)
  const st = v.sheet?.state
  const start = v.sheet?.answers ?? v.ballot?.answers ?? []
  const form = (cancel?: () => void) => <AnswersForm m={m} v={v} given={start} onDone={() => setEditing(false)} onCancel={cancel} />
  let step
  if (editing && !v.no) step = form(() => setEditing(false))
  else if (st === 'unsigned' && v.sheet && (!v.ballot || !v.no)) step = <SheetToSign key={v.sheet.documentId} m={m} v={v} sheet={v.sheet} onEdit={() => setEditing(true)} />
  else if (v.ballot || st === 'checking' || st === 'confirm') step = <Given m={m} v={v} onAgain={() => setEditing(true)} />
  else if (v.no) step = <Alert color="gray" variant="light">{voteRefusal(t, v.no)}</Alert>
  else step = form()
  return (
    <Stack gap="lg">
      <Stack gap="xs">
        <Title order={1} size="h2">{t('cabinet.meetings.vote.title', { count: 1 })}</Title>
        <Card withBorder><Group justify="space-between" align="flex-start" wrap="nowrap" gap="sm"><VoteShares v={v} /><VoteBadge v={v} /></Group></Card>
      </Stack>
      {m.trial && <Alert color="violet" variant="light">{t('cabinet.meetings.trial')}</Alert>}
      {st === 'refused' && v.sheet && !v.ballot && <Alert color="red" variant="light" title={t('cabinet.meetings.refused')}>{voteRefusal(t, v.sheet.refused)}</Alert>}
      {step}
    </Stack>
  )
}

/** Voting for one share: answer every question, look through the sheet, sign it. */
export function MyVotePage() {
  const { t } = useTranslation()
  const { id, vote } = useParams()
  const m = useMyMeeting(Number(id))
  const v = m.data?.votes.find((x) => x.id === Number(vote))
  return (
    <Stack gap="lg">
      <BackLink to={`/my/meetings/${id}`}>{m.data?.title ?? t('meetings.title')}</BackLink>
      {m.isPending && <Loader />}
      {m.isError && <Alert color="red">{errorText(t, m.error)}</Alert>}
      {m.data && (v ? <Vote m={m.data} v={v} /> : <Alert color="gray">{t('cabinet.meetings.no.no_right')}</Alert>)}
    </Stack>
  )
}
