import { Alert, Button, Card, Group, Loader, Modal, Stack, Text, Title } from '@mantine/core'
import { IconClockEdit, IconPlus, IconTicket } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMoveGuestPassEnd, useMyGuestPasses, useRevokeGuestPass, type GuestPass } from '../../api/guestPasses'
import { ConfirmButton } from '../../components/ConfirmButton'
import { DateTimeInput } from '../../components/DateTimeInput'
import { EmptyState } from '../../components/EmptyState'
import { GuestPassBadge, GuestPassTime } from '../../components/guests/GuestPassStatus'
import { IssuePassModal } from '../../components/guests/IssuePassModal'
import { fromDateTimeLocal, toDateTimeLocal } from '../../lib/datetimeLocal'
import { errorText, useApiErrors } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'

function PassCard({ pass, onMoveEnd }: { pass: GuestPass; onMoveEnd(): void }) {
  const { t } = useTranslation()
  const revoke = useRevokeGuestPass()
  const who = pass.guest?.name ?? pass.phone
  return (
    <Card withBorder data-testid={`guest-pass-${pass.id}`}>
      <Stack gap="xs">
        <Group justify="space-between" align="flex-start" wrap="nowrap" gap="xs">
          <Stack gap={2} style={{ minWidth: 0 }}>
            <Text fw={600} style={{ overflowWrap: 'anywhere' }}>{pass.type}</Text>
            {pass.note && <Text size="sm" style={{ overflowWrap: 'anywhere' }}>{pass.note}</Text>}
          </Stack>
          <GuestPassBadge pass={pass} />
        </Group>
        {who && <Text size="sm">{t('guests.guest')}: {who}{pass.guest && pass.phone ? `, ${pass.phone}` : ''}</Text>}
        <GuestPassTime pass={pass} />
        {pass.status !== 'ended' && (
          <Group gap="xs">
            <Button size="xs" variant="light" leftSection={<IconClockEdit size={14} />} onClick={onMoveEnd}>{t('guests.moveEnd')}</Button>
            <ConfirmButton size="xs" color="red" variant="light" loading={revoke.isPending} message={t('guests.revokeConfirm', { name: pass.type })}
              onConfirm={() => revoke.mutate(pass.id)}>{t('guests.revoke')}</ConfirmButton>
          </Group>
        )}
        {revoke.error && <Text size="sm" c="red">{errorText(t, revoke.error)}</Text>}
      </Stack>
    </Card>
  )
}

/** Moves a pass's end: sooner, or later up to what its type allows. */
function MoveEndForm({ pass, onDone }: { pass: GuestPass; onDone(): void }) {
  const { t, i18n } = useTranslation()
  const move = useMoveGuestPassEnd()
  const [end, setEnd] = useState(toDateTimeLocal(pass.endsAt))
  const { message, fields } = useApiErrors(move.error)
  const iso = fromDateTimeLocal(end)
  return (
    <form onSubmit={(e) => { e.preventDefault(); if (iso) move.mutate({ id: pass.id, endsAt: iso }, { onSuccess: onDone }) }}>
      <Stack>
        <DateTimeInput label={t('guests.newEnd')} description={t('guests.latest', { at: formatDateTime(pass.longestEnd, i18n.language) })} value={end}
          onChange={setEnd} error={move.error?.fields.endsAt === 'too_long' ? t('guests.latest', { at: formatDateTime(pass.longestEnd, i18n.language) }) : fields.endsAt} />
        {message && <Alert color="red">{message}</Alert>}
        <Group justify="flex-end">
          <Button variant="default" onClick={onDone}>{t('common.cancel')}</Button>
          <Button type="submit" loading={move.isPending} disabled={!iso}>{t('common.save')}</Button>
        </Group>
      </Stack>
    </form>
  )
}

/** The guest passes the person issued, and issuing one of the types they may. */
export function MyGuestsPage() {
  const { t } = useTranslation()
  const q = useMyGuestPasses()
  const [issuing, setIssuing] = useState(false)
  const [moving, setMoving] = useState<GuestPass | null>(null)
  if (q.isPending) return <Loader />
  if (q.isError) return <Alert color="red">{errorText(t, q.error)}</Alert>
  const { types, passes } = q.data
  const live = passes.filter((p) => p.status !== 'ended')
  const ended = passes.filter((p) => p.status === 'ended')
  const full = types.length > 0 && types.every((x) => x.left === 0)
  return (
    <Stack gap="lg">
      <Group justify="space-between">
        <Group gap="sm">
          <IconTicket size={26} stroke={1.6} color="var(--mantine-color-teal-filled)" />
          <Title order={1} size="h2">{t('guests.title')}</Title>
        </Group>
        {types.length > 0 && (
          <Button leftSection={<IconPlus size={16} />} disabled={full} onClick={() => setIssuing(true)}>{t('guests.issue')}</Button>
        )}
      </Group>
      <Text c="dimmed">{t(types.length > 0 ? 'guests.intro' : 'guests.mayNot')}</Text>
      {full && <Alert color="blue">{t('guests.full')}</Alert>}
      {live.length > 0
        ? <Stack gap="sm">{live.map((p) => <PassCard key={p.id} pass={p} onMoveEnd={() => setMoving(p)} />)}</Stack>
        : <Card withBorder><EmptyState icon={IconTicket} title={t('guests.empty')} /></Card>}
      {ended.length > 0 && (
        <Stack gap="sm">
          <Title order={2} size="h4">{t('guests.endedTitle')}</Title>
          {ended.map((p) => <PassCard key={p.id} pass={p} onMoveEnd={() => setMoving(p)} />)}
        </Stack>
      )}
      <IssuePassModal opened={issuing} onClose={() => setIssuing(false)} types={types} />
      <Modal opened={moving !== null} onClose={() => setMoving(null)} title={t('guests.moveEnd')} centered>
        {moving && <MoveEndForm pass={moving} onDone={() => setMoving(null)} />}
      </Modal>
    </Stack>
  )
}
