import { Anchor, Badge, Button, Card, Code, Group, Stack, Text } from '@mantine/core'
import { IconPhone } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { useAnswerCall, type CallAnswer, type CallPerson, type IncomingCall, type OutgoingCall } from '../../api/vehicles'
import { errorText } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'

/** "Olena Koval, apt. 12" — the name and premises of a person in a call. */
function personLine(p: CallPerson | null, unknown: string): string {
  if (!p) return unknown
  if (p.outsider) return p.name
  return [p.name, p.premises].filter(Boolean).join(', ') || unknown
}

const answerColor: Record<CallAnswer, string> = { coming: 'teal', phone: 'teal', cant: 'orange', spam: 'red' }

/** A call that reached the person: who calls and why, with the answers they may still give. */
export function IncomingCallCard({ c }: { c: IncomingCall }) {
  const { t, i18n } = useTranslation()
  const answer = useAnswerCall()
  const reason = t(`vehicles.call.reasons.${c.reason}`) + (c.note ? ` — ${c.note}` : '')
  return (
    <Card withBorder data-testid={`incoming-call-${c.id}`}>
      <Stack gap={6}>
        <Group justify="space-between" wrap="nowrap" align="flex-start">
          <Text fw={600}>
            {t('vehicles.calls.incomingTitle')} <Code fw={700} style={{ whiteSpace: 'nowrap' }}>{c.carPlate}</Code>{c.carName && ` (${c.carName})`}
          </Text>
          <Text size="xs" c="dimmed" style={{ flex: 'none' }}>{formatDateTime(c.createdAt, i18n.language)}</Text>
        </Group>
        <Text size="sm">{t('vehicles.calls.reasonLine', { reason })}</Text>
        <Text size="sm">{t('vehicles.calls.callerLine', { who: c.module || personLine(c.caller, t('vehicles.calls.unknown')) || t('vehicles.calls.noName') })}</Text>
        {c.caller?.outsider && (
          <Group gap="xs">
            <Badge variant="light" color="grape">{t('vehicles.calls.outsider')}</Badge>
            {c.caller.erased ? <Text size="sm" c="dimmed">{t('vehicles.calls.erased')}</Text>
              : <Anchor href={`tel:${c.caller.phone}`} fw={600} data-testid={`outsider-phone-${c.id}`}>{c.caller.phone}</Anchor>}
          </Group>
        )}
        {c.myAnswer && <Badge variant="light" color={answerColor[c.myAnswer]}>{t(`vehicles.calls.myAnswer.${c.myAnswer}`)}</Badge>}
        {!c.myAnswer && c.state === 'answered' && <Text size="sm" c="dimmed">{t('vehicles.calls.otherAnswered')}</Text>}
        {!c.myAnswer && c.answers.length === 0 && c.state !== 'answered' && <Text size="sm" c="dimmed">{t('vehicles.calls.ended')}</Text>}
        {c.answers.length > 0 && (
          <Group gap="xs">
            {c.answers.map((a) => (
              <Button key={a} size="xs" variant={a === 'coming' || a === 'phone' ? 'filled' : 'light'}
                color={a === 'spam' ? 'red' : a === 'cant' ? 'orange' : undefined} loading={answer.isPending && answer.variables?.answer === a}
                onClick={() => answer.mutate({ id: c.id, answer: a })} data-testid={`answer-${c.id}-${a}`}>
                {t(`vehicles.calls.answer.${a}`)}
              </Button>
            ))}
          </Group>
        )}
        {c.answers.includes('phone') && <Text size="xs" c="dimmed">{t('vehicles.calls.phoneHint')}</Text>}
        {answer.error && <Text size="sm" c="red">{errorText(t, answer.error)}</Text>}
      </Stack>
    </Card>
  )
}

/** What happened to a call the person made. */
function outgoingStatus(c: OutgoingCall): { key: string; color: string } {
  if (c.state === 'answered') return { key: c.answer === 'phone' ? 'phone' : 'coming', color: 'teal' }
  if (c.state === 'declined') return { key: 'declined', color: 'orange' }
  if (c.state === 'expired' || !c.live) return { key: 'expired', color: 'gray' }
  return { key: 'waiting', color: 'blue' }
}

/** A call the person made: whom it reached and who answered, with the phone when the owner sent it. */
export function OutgoingCallCard({ c }: { c: OutgoingCall }) {
  const { t, i18n } = useTranslation()
  const s = outgoingStatus(c)
  return (
    <Card withBorder data-testid={`outgoing-call-${c.id}`}>
      <Stack gap={6}>
        <Group justify="space-between" wrap="nowrap" align="flex-start">
          <Text fw={600}>{t('vehicles.calls.outgoingTitle')} <Code fw={700} style={{ whiteSpace: 'nowrap' }}>{c.plate}</Code></Text>
          <Badge variant="light" color={s.color} style={{ flex: 'none' }}>{t(`vehicles.calls.status.${s.key}`)}</Badge>
        </Group>
        <Text size="sm" c="dimmed">
          {t('vehicles.calls.reached', { count: c.owners })} · {formatDateTime(c.createdAt, i18n.language)}
        </Text>
        {c.answeredBy && (
          <Text size="sm">{t('vehicles.calls.answeredBy', { who: personLine(c.answeredBy, t('vehicles.calls.unknown')) })}</Text>
        )}
        {c.answeredBy?.phone && (
          <Group gap={6}>
            <IconPhone size={16} />
            <Anchor href={`tel:${c.answeredBy.phone}`} fw={600} data-testid={`call-phone-${c.id}`}>{c.answeredBy.phone}</Anchor>
          </Group>
        )}
        {c.declined > 0 && c.state === 'open' && <Text size="sm" c="orange">{t('vehicles.calls.someDeclined', { count: c.declined })}</Text>}
        {c.escalated && <Text size="sm" c="dimmed">{t('vehicles.calls.escalated')}</Text>}
      </Stack>
    </Card>
  )
}

/** Both lists: calls to the person's cars first, then the calls they made. */
export function VehicleCallLists({ incoming, outgoing }: { incoming: IncomingCall[]; outgoing: OutgoingCall[] }) {
  const { t } = useTranslation()
  return (
    <Stack gap="sm">
      {incoming.length > 0 && <Text fw={600} size="sm">{t('vehicles.calls.incoming')}</Text>}
      {incoming.map((c) => <IncomingCallCard key={c.id} c={c} />)}
      {outgoing.length > 0 && <Text fw={600} size="sm">{t('vehicles.calls.outgoing')}</Text>}
      {outgoing.map((c) => <OutgoingCallCard key={c.id} c={c} />)}
    </Stack>
  )
}
