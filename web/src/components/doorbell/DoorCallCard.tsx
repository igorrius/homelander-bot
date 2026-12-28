import { Alert, Badge, Button, Card, Group, Stack, Text } from '@mantine/core'
import { IconLockOpen } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useAnswerDoorCall, useOpenDoor, type DoorCall } from '../../api/doorbell'
import { pickText } from '../../api/installedModules'
import type { CallAnswer } from '../../api/vehicles'
import { actionOutcome, type ActionOutcome } from '../../cabinet/actionOutcome'
import { errorText } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'
import { ConfirmButton } from '../ConfirmButton'

const answerColor: Record<CallAnswer | 'opened', string> = { opened: 'teal', coming: 'teal', phone: 'teal', cant: 'orange', spam: 'red' }

/** A ring of the person's flat: who rang, how it ended, and the answers they may still give. */
export function DoorCallCard({ c }: { c: DoorCall }) {
  const { t, i18n } = useTranslation()
  const answer = useAnswerDoorCall()
  const open = useOpenDoor()
  const [last, setLast] = useState<ActionOutcome | null>(null)
  const run = (key: string, label: string) => open.mutate({ id: c.id, key }, {
    onSuccess: (res) => setLast(actionOutcome(t, label, res)),
    onError: (err) => setLast(err.code === 'action_forbidden' || err.code === 'action_unavailable' ? actionOutcome(t, label, undefined, err) : { color: 'red', text: errorText(t, err) }),
  })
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
        {c.open.length > 0 && (
          <Group gap="xs">
            {c.open.map((o) => {
              const label = pickText(o.label, i18n.language)
              const props = { size: 'xs', color: 'teal', leftSection: <IconLockOpen size={14} />, loading: open.isPending && open.variables.key === o.key }
              return o.confirm
                ? <ConfirmButton key={o.key} {...props} title={label} message={t('cabinet.actions.confirm')} onConfirm={() => run(o.key, label)}>{label}</ConfirmButton>
                : <Button key={o.key} {...props} onClick={() => run(o.key, label)} data-testid={`door-open-${c.id}-${o.key}`}>{label}</Button>
            })}
          </Group>
        )}
        {last && <Alert color={last.color} variant="light" p="xs" data-testid={`door-opened-${c.id}`}>{last.text}</Alert>}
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
