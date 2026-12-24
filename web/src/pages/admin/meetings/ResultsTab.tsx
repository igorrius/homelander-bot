import { Alert, Button, Card, Group, Loader, NumberInput, Stack, Text } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { IconBell } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMeetingResults, useRemindVoters, useSetOwners, type Meeting, type MeetingResults, type QuestionResult } from '../../../api/meetings'
import { ConfirmButton } from '../../../components/ConfirmButton'
import { QuestionVotes, VerdictBadge } from '../../../components/meetings/QuestionVotes'
import { errorText, useApiErrors } from '../../../lib/errors'
import { formatDateTime } from '../../../lib/format'

function QuestionCard({ m, r }: { m: Meeting; r: QuestionResult }) {
  const q = m.questions[r.number - 1]
  return (
    <Card withBorder data-testid={`result-${r.number}`}>
      <Stack gap="sm">
        <Group justify="space-between" align="flex-start" gap="xs">
          <Text fw={600} style={{ flex: '1 1 260px', minWidth: 0 }}>{r.number}. {q?.title}</Text>
          <VerdictBadge r={r} />
        </Group>
        <QuestionVotes r={r} words={m.settings.answers} />
      </Stack>
    </Card>
  )
}

/** How many co-owners there are, when a question is measured against it and the register can't say. */
function OwnersCard({ m, r }: { m: Meeting; r: MeetingResults }) {
  const { t } = useTranslation()
  const save = useSetOwners(m.id)
  const { message, fields } = useApiErrors(save.error)
  const [n, setN] = useState<number | string>(r.ownersTotal || '')
  return (
    <Card withBorder>
      <form onSubmit={(e) => { e.preventDefault(); save.mutate(Number(n) || 0) }}>
        <Stack gap="xs">
          <Group align="flex-end" gap="sm">
            <NumberInput label={t('meetings.results.owners')} value={n} onChange={setN} min={1} max={1000000} allowDecimal={false} allowNegative={false}
              hideControls w={260} maw="100%" disabled={m.state !== 'open'} error={fields.owners} />
            {m.state === 'open' && <Button type="submit" variant="light" loading={save.isPending} disabled={(Number(n) || 0) === r.ownersTotal}>{t('common.save')}</Button>}
          </Group>
          <Text size="xs" c="dimmed">{t('meetings.results.ownersHint')}</Text>
          {message && <Text size="sm" c="red">{message}</Text>}
        </Stack>
      </form>
    </Card>
  )
}

/** Who can still vote in the cabinet, and the button that reminds them. */
function RemindersCard({ m, r }: { m: Meeting; r: MeetingResults['reminders'] }) {
  const { t, i18n } = useTranslation()
  const remind = useRemindVoters(m.id)
  const code = remind.error?.fields.remind
  const at = (v: string) => ({ at: formatDateTime(v, i18n.language) })
  if (!r.people && !r.invitedAt) return null
  return (
    <Card withBorder data-testid="reminders">
      <Group justify="space-between" align="center" gap="sm">
        <div style={{ flex: '1 1 280px', minWidth: 0 }}>
          <Text fw={600}>{t('meetings.remind.title')}</Text>
          <Text size="sm">{r.people ? t('meetings.remind.people', { count: r.people }) : t('meetings.remind.nobody')}</Text>
          <Text size="xs" c="dimmed">
            {[r.invitedAt && t('meetings.remind.invited', at(r.invitedAt)), r.remindedAt && t('meetings.remind.reminded', at(r.remindedAt)), t('meetings.remind.auto'),
              !m.trial && m.settings.tell === 'labels' && t('meetings.tell.only')].filter(Boolean).join(' ')}
          </Text>
          {remind.isError && <Text size="sm" c="red">{code ? t(`meetings.remind.error.${code}`) : errorText(t, remind.error)}</Text>}
        </div>
        {r.people > 0 && (
          <ConfirmButton variant="light" leftSection={<IconBell size={16} />} loading={remind.isPending} message={t('meetings.remind.confirm')} data-testid="remind"
            onConfirm={() => remind.mutate(undefined, { onSuccess: (x) => notifications.show({ message: t('meetings.remind.done', { count: x.people }), color: 'green' }) })}>
            {t('meetings.remind.button')}
          </ConfirmButton>
        )}
      </Group>
    </Card>
  )
}

/** The count of every question while people vote and after. */
export function ResultsTab({ m }: { m: Meeting }) {
  const { t } = useTranslation()
  const res = useMeetingResults(m.id, true)
  if (res.isPending) return <Loader />
  if (res.isError) return <Alert color="red">{errorText(t, res.error)}</Alert>
  return (
    <Stack>
      <Text size="sm" c="dimmed">{t(m.state === 'closed' ? 'meetings.results.final' : 'meetings.results.running')}</Text>
      {res.data.needOwners && !res.data.ownersKnown && <OwnersCard key={res.data.ownersTotal} m={m} r={res.data} />}
      {m.state === 'open' && <RemindersCard m={m} r={res.data.reminders} />}
      {res.data.questions.map((r) => <QuestionCard key={r.questionId} m={m} r={r} />)}
    </Stack>
  )
}
