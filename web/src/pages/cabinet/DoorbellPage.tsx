import { Alert, Anchor, Button, Card, Group, Loader, Modal, SimpleGrid, Stack, Switch, Text, Title } from '@mantine/core'
import { IconBell, IconBellOff, IconBellZ, IconQrcode } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { plainActions, useMakeDoorQr, useMuteDoor, useMyDoorbell, useRemoveDoorQr, useSetDoorActions, useSetRing, type MyDoor } from '../../api/doorbell'
import type { MyAction } from '../../api/moduleActions'
import { ConfirmButton } from '../../components/ConfirmButton'
import { CountBadge } from '../../components/CountBadge'
import { DoorCallCard } from '../../components/doorbell/DoorCallCard'
import { PointActions } from '../../components/doorbell/PointActions'
import { SignPrint } from '../../components/doorbell/SignPrint'
import { errorText } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'

function DoorCard({ d, onSign }: { d: MyDoor; onSign(): void }) {
  const { t, i18n } = useTranslation()
  const ring = useSetRing()
  const mute = useMuteDoor()
  const make = useMakeDoorQr()
  const error = ring.error ?? mute.error ?? make.error
  const muted = d.reason === 'muted'
  return (
    <Card withBorder data-testid={`door-${d.premiseId}`}>
      <Stack gap="sm">
        <Text fw={600} size="lg">{d.title}</Text>
        <Switch label={t('doorbell.ring')} checked={d.rings || muted} disabled={d.reason === 'no_bot' || ring.isPending}
          onChange={(e) => ring.mutate({ premiseId: d.premiseId, ring: e.currentTarget.checked })} data-testid={`door-ring-${d.premiseId}`} />
        <Text size="sm" c="dimmed" data-testid={`door-why-${d.premiseId}`}>
          {muted ? t('doorbell.why.muted', { until: formatDateTime(d.mutedUntil ?? '', i18n.language) })
            : t(`doorbell.why.${d.reason === 'chosen' ? (d.rings ? 'chosenOn' : 'chosenOff') : d.reason}`)}
          {d.choice !== null && (
            <>
              {' '}
              <Anchor component="button" type="button" size="sm" onClick={() => ring.mutate({ premiseId: d.premiseId, ring: null })}
                data-testid={`door-auto-${d.premiseId}`}>{t('doorbell.auto')}</Anchor>
            </>
          )}
        </Text>
        {error && <Text size="sm" c="red">{errorText(t, error)}</Text>}
        <SimpleGrid cols={{ base: 1, xs: 2 }} spacing="xs">
          <Button size="xs" variant="light" leftSection={<IconQrcode size={14} />} loading={make.isPending} data-testid={`door-sign-${d.premiseId}`}
            onClick={() => (d.qrLink ? onSign() : make.mutate({ premiseId: d.premiseId, replace: false }, { onSuccess: onSign }))}>
            {t(d.qrLink ? 'doorbell.sign.open' : 'doorbell.sign.make')}
          </Button>
          {(d.rings || muted) && (
            <Button size="xs" variant="light" color="gray" leftSection={muted ? <IconBell size={14} /> : <IconBellZ size={14} />} loading={mute.isPending}
              onClick={() => mute.mutate({ premiseId: d.premiseId, off: muted })} data-testid={`door-mute-${d.premiseId}`}>
              {t(muted ? 'doorbell.unmute' : 'doorbell.mute')}
            </Button>
          )}
        </SimpleGrid>
      </Stack>
    </Card>
  )
}

/** What the flat's code does besides ringing: actions of modules the person may use themselves. */
function FlatActions({ d, offered }: { d: MyDoor; offered: readonly MyAction[] }) {
  const { t } = useTranslation()
  const save = useSetDoorActions()
  const [actions, setActions] = useState(() => plainActions(d.actions))
  if (offered.length === 0 && d.actions.length === 0) return null
  const changed = JSON.stringify(actions) !== JSON.stringify(plainActions(d.actions))
  return (
    <Stack gap="xs" data-testid="flat-actions">
      <Text fw={600}>{t('doorbell.actions.flatTitle')}</Text>
      <Text size="sm" c="dimmed">{t('doorbell.actions.flatHint')}</Text>
      <PointActions offered={offered} value={actions} onChange={setActions} />
      {save.error && <Alert color="red" p="xs">{errorText(t, save.error)}</Alert>}
      <Group justify="flex-end">
        <Button size="xs" disabled={!changed} loading={save.isPending} onClick={() => save.mutate({ premiseId: d.premiseId, actions })} data-testid="flat-actions-save">{t('common.save')}</Button>
      </Group>
    </Stack>
  )
}

/** The flat's sign to print, and its code's replacement and removal. */
function FlatSign({ d, offered, onDone }: { d: MyDoor; offered: readonly MyAction[]; onDone(): void }) {
  const { t } = useTranslation()
  const make = useMakeDoorQr()
  const remove = useRemoveDoorQr()
  const error = make.error ?? remove.error
  return (
    <Stack>
      <Text size="sm">{t('doorbell.sign.intro')}</Text>
      <SignPrint of={{ premiseId: d.premiseId }} kind="flat" />
      <FlatActions d={d} offered={offered} />
      {error && <Alert color="red" p="xs">{errorText(t, error)}</Alert>}
      <Group justify="space-between" gap="xs">
        <ConfirmButton size="xs" variant="light" message={t('doorbell.sign.replaceConfirm')} onConfirm={() => make.mutate({ premiseId: d.premiseId, replace: true })}>
          {t('doorbell.sign.replace')}
        </ConfirmButton>
        <ConfirmButton size="xs" variant="light" color="red" message={t('doorbell.sign.removeConfirm')}
          onConfirm={() => remove.mutate({ premiseId: d.premiseId }, { onSuccess: onDone })}>
          {t('doorbell.sign.remove')}
        </ConfirmButton>
      </Group>
    </Stack>
  )
}

/** The doorbells of the person's flats: whether they are rung, the sign for the door, and the rings of the last 30 days. */
export function DoorbellPage() {
  const { t } = useTranslation()
  const q = useMyDoorbell()
  const [signFor, setSignFor] = useState<number | null>(null)
  if (q.isPending) return <Loader />
  if (q.isError) return <Alert color="red">{errorText(t, q.error)}</Alert>
  const { doors, calls, offered } = q.data
  const signDoor = doors.find((d) => d.premiseId === signFor && d.qrLink)
  return (
    <Stack gap="lg">
      <Group gap="sm">
        <IconBell size={26} stroke={1.6} color="var(--mantine-color-teal-filled)" />
        <Title order={1} size="h2">{t('doorbell.title')}</Title>
      </Group>
      <Text c="dimmed">{t('doorbell.intro')}</Text>
      {doors.length === 0 ? (
        <Group gap="xs"><IconBellOff size={20} aria-hidden /><Text>{t('doorbell.noFlats')}</Text></Group>
      ) : (
        <Stack gap="sm">{doors.map((d) => <DoorCard key={d.premiseId} d={d} onSign={() => setSignFor(d.premiseId)} />)}</Stack>
      )}
      {calls.length > 0 && (
        <Stack gap="sm">
          <Group gap="xs">
            <Title order={2} size="h4">{t('doorbell.calls.title')}</Title>
            <CountBadge n={calls.length} variant="light" />
          </Group>
          {calls.map((c) => <DoorCallCard key={c.id} c={c} />)}
        </Stack>
      )}
      <Modal opened={signDoor !== undefined} onClose={() => setSignFor(null)} title={t('doorbell.sign.title', { place: signDoor?.title })} size="lg">
        {signDoor && <FlatSign d={signDoor} offered={offered} onDone={() => setSignFor(null)} />}
      </Modal>
    </Stack>
  )
}
