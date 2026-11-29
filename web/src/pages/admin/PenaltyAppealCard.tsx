import { Alert, Badge, Blockquote, Button, Card, Group, Stack, Text, Textarea, Title } from '@mantine/core'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { ApiError } from '../../api/client'
import { useDecideAppeal, type AppealState, type PenaltyAppeal } from '../../api/penalties'
import { ConfirmButton } from '../../components/ConfirmButton'
import { errorText } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'

const appealColor: Record<AppealState, string> = { open: 'yellow', accepted: 'teal', rejected: 'gray' }

export function AppealStateBadge({ state }: { state: AppealState }) {
  const { t } = useTranslation()
  return (
    <Badge variant="light" color={appealColor[state]} style={{ flexShrink: 0, maxWidth: 'none' }}>
      {t(`admin.penalties.appeal.state.${state}`)}
    </Badge>
  )
}

/** Marks a penalty an accepted appeal annulled. */
export function AnnulledBadge() {
  const { t } = useTranslation()
  return (
    <Badge variant="light" color="grape" style={{ flexShrink: 0, maxWidth: 'none', minWidth: 'max-content' }}>
      {t('admin.penalties.annulled')}
    </Badge>
  )
}

const maxAnswer = 1000

function Decide({ penaltyId }: { penaltyId: number }) {
  const { t } = useTranslation()
  const decide = useDecideAppeal()
  const [answer, setAnswer] = useState('')
  const err = decide.error instanceof ApiError ? decide.error : null
  const answerError = err?.fields?.answer ? t(`admin.penalties.appeal.answerError.${err.fields.answer}`, err.fields.answer) : undefined
  const send = (accept: boolean) => decide.mutate({ id: penaltyId, accept, answer: answer.trim() })
  return (
    <Stack gap="sm">
      <Textarea label={t('admin.penalties.appeal.answer')} description={t('admin.penalties.appeal.answerHint')} value={answer}
        onChange={(e) => setAnswer(e.currentTarget.value)} autosize minRows={2} maxRows={8} maxLength={maxAnswer} error={answerError} />
      {decide.isError && !answerError && <Alert color="red" p="xs">{errorText(t, decide.error)}</Alert>}
      <Group justify="flex-end" gap="sm">
        <Button variant="light" color="red" disabled={answer.trim() === ''} loading={decide.isPending && decide.variables?.accept === false}
          onClick={() => send(false)}>
          {t('admin.penalties.appeal.reject')}
        </Button>
        <ConfirmButton color="teal" message={t('admin.penalties.appeal.acceptMessage')} onConfirm={() => send(true)}
          loading={decide.isPending && decide.variables?.accept === true}>
          {t('admin.penalties.appeal.accept')}
        </ConfirmButton>
      </Group>
    </Stack>
  )
}

/** The person's appeal on the penalty page: its text and, while open, the decision. */
export function PenaltyAppealCard({ penaltyId, appeal }: { penaltyId: number; appeal: PenaltyAppeal }) {
  const { t, i18n } = useTranslation()
  const deliveryColor = appeal.delivery === 'failed' ? 'orange' : appeal.delivery === 'sent' ? 'teal' : 'dimmed'
  return (
    <Card withBorder padding="md" style={appeal.state === 'open' ? { borderColor: 'var(--mantine-color-yellow-filled)' } : undefined}>
      <Stack gap="sm">
        <Group justify="space-between" gap="xs">
          <Title order={3} size="h5">{t('admin.penalties.appeal.title')}</Title>
          <AppealStateBadge state={appeal.state} />
        </Group>
        <Blockquote p="sm" color="yellow">
          <Text size="sm" style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>{appeal.text}</Text>
        </Blockquote>
        <Text size="xs" c="dimmed">
          {formatDateTime(appeal.createdAt, i18n.language)} · {t(`admin.penalties.appeal.via.${appeal.via}`)}
        </Text>
        {appeal.state === 'open' ? (
          <Decide penaltyId={penaltyId} />
        ) : (
          <Stack gap={4}>
            <Text size="xs" c="dimmed" tt="uppercase" fw={600}>{t('admin.penalties.appeal.answer')}</Text>
            <Text size="sm" style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>{appeal.answer || '—'}</Text>
            <Text size="xs" c="dimmed">
              {appeal.decidedBy?.name ?? '—'}{appeal.decidedAt ? ` · ${formatDateTime(appeal.decidedAt, i18n.language)}` : ''}
            </Text>
            {appeal.delivery && (
              <Text size="xs" c={deliveryColor}>{t(`admin.penalties.appeal.delivery.${appeal.delivery}`)}</Text>
            )}
          </Stack>
        )}
      </Stack>
    </Card>
  )
}
