import { Badge, Button, Card, Group, Stack, Text } from '@mantine/core'
import { useTranslation } from 'react-i18next'
import { useAnswerDoorCall, type DoorCall } from '../../api/doorbell'
import type { CallAnswer } from '../../api/vehicles'
import { errorText } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'

const answerColor: Record<CallAnswer, string> = { coming: 'teal', phone: 'teal', cant: 'orange', spam: 'red' }

/** A ring of the person's flat: who rang, how it ended, and the answers they may still give. */
export function DoorCallCard({ c }: { c: DoorCall }) {
  const { t, i18n } = useTranslation()
  const answer = useAnswerDoorCall()
  const outcome = c.answer || (c.state === 'answered' ? 'taken' : c.answers.length === 0 ? 'missed' : '')
  return (
    <Card withBorder data-testid={`door-call-${c.id}`}>
      <Stack gap={6}>
        <Group justify="space-between" wrap="nowrap" align="flex-start">
          <Text fw={600}>{c.place}</Text>
          <Text size="xs" c="dimmed" style={{ flex: 'none' }}>{formatDateTime(c.createdAt, i18n.language)}</Text>
        </Group>
        <Text size="sm">{c.visitor}</Text>
        {outcome && <Badge variant="light" color={c.answer ? answerColor[c.answer] : 'gray'}>{t(`doorbell.calls.outcome.${outcome}`)}</Badge>}
        {c.answers.length > 0 && (
          <Group gap="xs">
            {c.answers.map((a) => (
              <Button key={a} size="xs" variant={a === 'coming' || a === 'phone' ? 'filled' : 'light'}
                color={a === 'spam' ? 'red' : a === 'cant' ? 'orange' : undefined} loading={answer.isPending && answer.variables.answer === a}
                onClick={() => answer.mutate({ id: c.id, answer: a })} data-testid={`door-answer-${c.id}-${a}`}>
                {t(`doorbell.calls.answer.${a}`)}
              </Button>
            ))}
          </Group>
        )}
        {answer.error && <Text size="sm" c="red">{errorText(t, answer.error)}</Text>}
      </Stack>
    </Card>
  )
}
