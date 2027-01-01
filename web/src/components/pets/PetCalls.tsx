import { Anchor, Badge, Button, Card, Group, Image, Stack, Text } from '@mantine/core'
import { IconMapPin, IconPhone } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { useAnswerPetCall, useClosePetCall, type MyPetCall, type MyPetCalls, type PetCall } from '../../api/pets'
import type { CallAnswer, CallPerson } from '../../api/vehicles'
import { errorText } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'
import { ConfirmButton } from '../ConfirmButton'

/** What the finder told: the photo, the place and the map. */
function Found({ c }: { c: PetCall }) {
  const { t } = useTranslation()
  return (
    <>
      {c.photoUrl && <Image src={c.photoUrl} alt={t('pets.photo')} radius="md" mah={320} fit="contain" />}
      {c.note && <Text size="sm" style={{ overflowWrap: 'anywhere' }}>{t('pets.calls.place', { place: c.note })}</Text>}
      {c.mapLink && (
        <Anchor href={c.mapLink} target="_blank" rel="noopener noreferrer" size="sm" style={{ display: 'inline-flex', alignItems: 'center', gap: 4 }}>
          <IconMapPin size={16} aria-hidden />{t('pets.calls.map')}
        </Anchor>
      )}
    </>
  )
}

function Person({ p, id }: { p: CallPerson; id: number }) {
  const { t } = useTranslation()
  const who = [p.name, p.premises].filter(Boolean).join(', ')
  return (
    <Group gap="xs">
      <Text size="sm">{p.erased ? t('pets.calls.erased') : who || t('pets.calls.noName')}</Text>
      {p.outsider && <Badge variant="light" color="grape">{t('pets.calls.outsider')}</Badge>}
      {p.phone && (
        <Anchor href={`tel:${p.phone}`} fw={600} style={{ display: 'inline-flex', alignItems: 'center', gap: 4 }} data-testid={`pet-call-phone-${id}`}>
          <IconPhone size={16} aria-hidden />{p.phone}
        </Anchor>
      )}
    </Group>
  )
}

const color: Record<CallAnswer, string> = { coming: 'teal', phone: 'teal', cant: 'orange', spam: 'red' }

/** A found animal that is the person's own by its tag, or may be by its photo, with the answers they may still give. */
export function ReceivedPetCall({ c }: { c: MyPetCall }) {
  const { t, i18n } = useTranslation()
  const answer = useAnswerPetCall()
  const photo = c.via === 'photo'
  const word = (a: CallAnswer) => (photo && a !== 'phone' ? (a === 'coming' ? 'mine' : 'notMine') : a)
  return (
    <Card withBorder data-testid={`pet-call-${c.id}`}>
      <Stack gap="xs">
        <Group justify="space-between" wrap="nowrap" align="flex-start">
          <Text fw={600}>{photo ? t(`pets.calls.isYours.${c.kind}`) : t('pets.calls.yourPet', { pet: c.about })}</Text>
          <Text size="xs" c="dimmed" style={{ flex: 'none' }}>{formatDateTime(c.createdAt, i18n.language)}</Text>
        </Group>
        <Found c={c} />
        {c.finder && <><Text size="sm" c="dimmed">{t('pets.calls.finder')}</Text><Person p={c.finder} id={c.id} /></>}
        {c.myAnswer && <Badge variant="light" color={photo && c.myAnswer === 'cant' ? 'gray' : color[c.myAnswer]}>{t(`pets.calls.myAnswer.${word(c.myAnswer)}`)}</Badge>}
        {!c.myAnswer && c.answers.length === 0 && <Text size="sm" c="dimmed">{t(c.state === 'answered' ? 'pets.calls.otherAnswered' : 'pets.calls.ended')}</Text>}
        {c.answers.length > 0 && (
          <Group gap="xs">
            {c.answers.map((a) => (
              <Button key={a} size="xs" variant={a === 'coming' || a === 'phone' ? 'filled' : 'light'} color={a === 'spam' ? 'red' : a === 'cant' ? (photo ? 'gray' : 'orange') : undefined}
                loading={answer.isPending && answer.variables.answer === a} onClick={() => answer.mutate({ id: c.id, answer: a })} data-testid={`pet-answer-${c.id}-${a}`}>
                {t(`pets.calls.answer.${word(a)}`)}
              </Button>
            ))}
          </Group>
        )}
        {c.answers.includes('phone') && <Text size="xs" c="dimmed">{t('pets.calls.phoneHint')}</Text>}
        {photo && c.answers.includes('coming') && <Text size="xs" c="dimmed">{t('pets.calls.mineHint')}</Text>}
        {answer.error && <Text size="sm" c="red">{errorText(t, answer.error)}</Text>}
      </Stack>
    </Card>
  )
}

function madeStatus(c: MyPetCall): { key: string; color: string } {
  if (c.state === 'answered') return { key: c.answer === 'phone' ? 'phone' : c.via === 'photo' ? 'mine' : 'coming', color: 'teal' }
  if (c.state === 'declined') return { key: 'declined', color: 'orange' }
  if (c.state === 'expired' || !c.live) return { key: 'ended', color: 'gray' }
  return { key: 'waiting', color: 'blue' }
}

/** An animal the person found: whom the call reached, what they answered, and "the animal is home". */
export function MadePetCall({ c }: { c: MyPetCall }) {
  const { t, i18n } = useTranslation()
  const close = useClosePetCall()
  const s = madeStatus(c)
  return (
    <Card withBorder data-testid={`pet-made-${c.id}`}>
      <Stack gap="xs">
        <Group justify="space-between" wrap="nowrap" align="flex-start">
          <Text fw={600}>{t(`pets.calls.youFound.${c.kind}`)}</Text>
          <Badge variant="light" color={s.color} style={{ flex: 'none' }}>{t(`pets.calls.status.${s.key}`)}</Badge>
        </Group>
        <Text size="sm" c="dimmed">
          {c.owners > 0 ? t('pets.calls.reached', { count: c.owners }) : t('pets.calls.reachedNobody')} · {formatDateTime(c.createdAt, i18n.language)}
        </Text>
        <Found c={c} />
        {c.announced && <Text size="sm" c="dimmed">{t('pets.calls.announced')}</Text>}
        {c.answeredBy && <Person p={c.answeredBy} id={c.id} />}
        {close.error && <Text size="sm" c="red">{errorText(t, close.error)}</Text>}
        {c.live && (c.state === 'open' || c.state === 'answered') && (
          <Group>
            <ConfirmButton size="xs" variant="light" message={t('pets.calls.closeConfirm')} onConfirm={() => close.mutate(c.id)}>{t('pets.calls.close')}</ConfirmButton>
          </Group>
        )}
      </Stack>
    </Card>
  )
}

/** The calls that concern the person: their own pets first, then animals they may know, then those they found. */
export function PetCallLists({ calls }: { calls: Pick<MyPetCalls, 'received' | 'found' | 'made'> }) {
  const { t } = useTranslation()
  const { received, found, made } = calls
  return (
    <Stack gap="sm">
      {received.map((c) => <ReceivedPetCall key={c.id} c={c} />)}
      {found.length > 0 && <Text fw={600} size="sm">{t('pets.calls.others')}</Text>}
      {found.map((c) => <ReceivedPetCall key={c.id} c={c} />)}
      {made.length > 0 && <Text fw={600} size="sm">{t('pets.calls.made')}</Text>}
      {made.map((c) => <MadePetCall key={c.id} c={c} />)}
    </Stack>
  )
}
