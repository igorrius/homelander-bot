import { Alert, Badge, Button, Card, Checkbox, Group, Modal, Pagination, Radio, Skeleton, Stack, Text, TextInput, Title } from '@mantine/core'
import { IconCheck } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useParams } from 'react-router'
import { ApiError } from '../../api/client'
import { consentRequired } from '../../api/consents'
import { useCabinetPoll, useVote, VoteConflict, type CabinetPoll, type UnitBallot } from '../../api/polls'
import { BackLink } from '../../components/BackLink'
import { ConsentDialog } from '../../components/consent/ConsentDialog'
import { PollResults } from '../../components/PollResults'
import { CabinetReportButton } from '../../components/PollReport'
import { errorText } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'
import { NotFoundPage } from '../NotFoundPage'
import { premiseLabel } from '../../lib/premises'

const answerOf = (poll: CabinetPoll, idx: number[] | null) => (idx ?? []).map((i) => poll.options[i]?.text ?? '').join(', ')

/** Voting for one unit (an apartment, or the person in person mode). */
function UnitVote({ poll, unit }: { poll: CabinetPoll; unit: UnitBallot }) {
  const { t, i18n } = useTranslation()
  const vote = useVote(poll.id)
  const [picked, setPicked] = useState<string[]>((unit.options ?? []).map(String))
  const [conflict, setConflict] = useState<UnitBallot | null>(null)
  const [editing, setEditing] = useState(unit.options === null)
  // An open vote shows the flat's answer to the neighbours: the rules may want consent to that first.
  const [consentFor, setConsentFor] = useState<string | null>(null)
  const voted = unit.options !== null
  // Someone else of the flat voted: ask before changing their vote.
  const submit = () => {
    if (voted && !unit.castByMe && answerOf(poll, picked.map(Number)) !== answerOf(poll, unit.options)) setConflict(unit)
    else send(unit.version)
  }
  const send = (version: number) => {
    vote.mutate({ unit: unit.unit, options: picked.map(Number), version }, {
      onSuccess: () => {
        setConflict(null)
        setEditing(false)
      },
      onError: (err) => {
        if (err instanceof VoteConflict) setConflict(err.current)
        else setConsentFor(consentRequired(err))
      },
    })
  }
  const tooMany = poll.maxChoices > 0 && picked.length > poll.maxChoices
  const label = unit.number ? t('cabinet.polls.flat', { premise: premiseLabel(t, unit), house: unit.houseName || t('premise.common') }) : null
  return (
    <Card withBorder data-testid={`vote-${unit.unit}`}>
      <Stack gap="sm">
        {label && <Text fw={600}>{label}</Text>}
        {voted && !editing ? (
          <Group justify="space-between" gap="sm">
            <Group gap="xs">
              <IconCheck size={18} color="var(--mantine-color-teal-filled)" aria-hidden />
              <Text>{t('cabinet.polls.yourVote', { answer: answerOf(poll, unit.options) })}</Text>
              {unit.castByName && (
                <Text size="xs" c="dimmed">{t('cabinet.polls.castBy', { name: unit.castByName, date: formatDateTime(unit.castAt, i18n.language) })}</Text>
              )}
            </Group>
            <Button variant="light" size="xs" onClick={() => setEditing(true)}>{t('cabinet.polls.change')}</Button>
          </Group>
        ) : (
          <>
            {poll.multiple ? (
              <Checkbox.Group value={picked} onChange={setPicked}
                description={poll.maxChoices > 0 ? t('cabinet.polls.pickMax', { count: poll.maxChoices }) : t('cabinet.polls.pickAny')}>
                <Stack gap="xs" mt="xs">
                  {poll.options.map((o) => <Checkbox key={o.index} value={String(o.index)} label={o.text} />)}
                </Stack>
              </Checkbox.Group>
            ) : (
              <Radio.Group value={picked[0] ?? null} onChange={(v) => setPicked([v])}>
                <Stack gap="xs">
                  {poll.options.map((o) => <Radio key={o.index} value={String(o.index)} label={o.text} />)}
                </Stack>
              </Radio.Group>
            )}
            {poll.openVote && <Text size="xs" c="dimmed">{t('cabinet.polls.openVoteNotice')}</Text>}
            {vote.error && !(vote.error instanceof VoteConflict) && !consentRequired(vote.error) && <Alert color="red">{errorText(t, vote.error)}</Alert>}
            <Group justify="flex-end">
              {voted && <Button variant="default" onClick={() => setEditing(false)}>{t('common.cancel')}</Button>}
              <Button disabled={picked.length === 0 || tooMany} loading={vote.isPending} onClick={submit}>
                {t('cabinet.polls.vote')}
              </Button>
            </Group>
          </>
        )}
      </Stack>
      {consentFor && <ConsentDialog purpose={consentFor} onClose={() => setConsentFor(null)} onAgreed={() => send(unit.version)} />}
      <Modal opened={conflict !== null} onClose={() => setConflict(null)} title={t('cabinet.polls.changeTitle')} centered>
        {conflict && (
          <Stack>
            <Text>
              {t('cabinet.polls.alreadyVoted', { answer: answerOf(poll, conflict.options), name: conflict.castByName,
                date: formatDateTime(conflict.castAt, i18n.language) })}
            </Text>
            <Text>{t('cabinet.polls.changeTo', { answer: answerOf(poll, picked.map(Number)) })}</Text>
            <Group justify="flex-end">
              <Button variant="default" onClick={() => setConflict(null)}>{t('common.cancel')}</Button>
              <Button loading={vote.isPending} onClick={() => send(conflict.version)}>{t('cabinet.polls.changeConfirm')}</Button>
            </Group>
          </Stack>
        )}
      </Modal>
    </Card>
  )
}

const flatsPageSize = 50

/** How each premise voted in an open vote: searchable by number, 50 a page. */
function Apartments({ poll }: { poll: CabinetPoll }) {
  const { t } = useTranslation()
  const [q, setQ] = useState('')
  const [page, setPage] = useState(1)
  const all = poll.apartments ?? []
  const found = q.trim() === '' ? all : all.filter((a) => a.number.toLowerCase().startsWith(q.trim().toLowerCase()))
  const pages = Math.ceil(found.length / flatsPageSize)
  const shown = found.slice((page - 1) * flatsPageSize, page * flatsPageSize)
  return (
    <Card withBorder data-testid="poll-apartments">
      <Stack gap="sm">
        <Group justify="space-between" align="flex-end">
          <Text fw={600}>{t('cabinet.polls.byFlat')}</Text>
          {all.length > 10 && (
            <TextInput size="xs" maw={180} placeholder={t('cabinet.polls.searchFlat')} aria-label={t('cabinet.polls.searchFlat')} value={q}
              onChange={(e) => {
                setQ(e.currentTarget.value)
                setPage(1)
              }} />
          )}
        </Group>
        <Stack gap={4}>
          {shown.map((a) => (
            <Text key={`${a.houseName}-${a.number}`} size="sm" data-testid="poll-apartment">
              {t('cabinet.polls.flat', { premise: premiseLabel(t, a), house: a.houseName || t('premise.common') })}: {answerOf(poll, a.options)}
            </Text>
          ))}
          {found.length === 0 && <Text size="sm" c="dimmed">{t('cabinet.polls.noFlat')}</Text>}
        </Stack>
        {pages > 1 && <Pagination size="sm" total={pages} value={page} onChange={setPage} />}
      </Stack>
    </Card>
  )
}

function Loaded({ poll }: { poll: CabinetPoll }) {
  const { t, i18n } = useTranslation()
  const open = poll.state === 'open'
  const who = [poll.statuses.join(', '), t(`cabinet.polls.count.${poll.count}`)].filter(Boolean).join(' · ')
  return (
    <Stack gap="lg">
      <Stack gap={4}>
        <Group gap="sm">
          <Title order={1} size="h2">{poll.question}</Title>
          {!open && <Badge variant="light" color={poll.state === 'cancelled' ? 'red' : 'gray'}>{t(`cabinet.polls.state.${poll.state}`)}</Badge>}
        </Group>
        {poll.description && <Text style={{ whiteSpace: 'pre-wrap' }}>{poll.description}</Text>}
        <Text size="sm" c="dimmed">{t('cabinet.polls.who', { who })}{poll.houses.length > 0 && ` · ${poll.houses.join(', ')}`}</Text>
        <Text size="sm" c="dimmed">
          {open ? t('cabinet.polls.until', { date: formatDateTime(poll.endsAt, i18n.language) })
            : t('cabinet.polls.closed', { date: formatDateTime(poll.closedAt, i18n.language) })}
        </Text>
      </Stack>
      {poll.report && <CabinetReportButton pollId={poll.id} />}
      {poll.state === 'cancelled' && <Alert color="red">{t('cabinet.polls.cancelled', { reason: poll.cancelReason })}</Alert>}
      {poll.state !== 'cancelled' && (
        <Card withBorder>
          <Stack gap="sm">
            <Text fw={600}>{t(`cabinet.polls.turnout.${poll.count}`, { voted: poll.voted, eligible: poll.eligible })}</Text>
            {poll.results ? (
              <PollResults options={poll.options} result={poll.results} testId="poll-results" />
            ) : (
              <Text size="sm" c="dimmed">{t('cabinet.polls.resultsLater')}</Text>
            )}
          </Stack>
        </Card>
      )}
      {open && (poll.mine.length > 0 ? (
        poll.mine.map((u) => <UnitVote key={u.unit} poll={poll} unit={u} />)
      ) : (
        <Alert color="gray">{t('cabinet.polls.cannotVote')}</Alert>
      ))}
      {poll.apartments && poll.apartments.length > 0 && <Apartments poll={poll} />}
    </Stack>
  )
}

/** One poll: its rules, turnout, results when allowed, and voting. */
export function PollPage() {
  const { t } = useTranslation()
  const { id } = useParams()
  const poll = useCabinetPoll(Number(id))
  if (poll.error instanceof ApiError && poll.error.status === 404) return <NotFoundPage />
  return (
    <Stack>
      <BackLink to="/my/polls">{t('cabinet.polls.back')}</BackLink>
      {poll.isPending ? <Skeleton h={200} radius="md" /> : poll.isError ? <Alert color="red">{errorText(t, poll.error)}</Alert> : <Loaded poll={poll.data} />}
    </Stack>
  )
}
