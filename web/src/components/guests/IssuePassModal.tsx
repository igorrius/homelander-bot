import { Alert, Button, CopyButton, Group, Modal, NumberInput, Paper, Select, Stack, Text, TextInput } from '@mantine/core'
import { IconCheck, IconCopy } from '@tabler/icons-react'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useIssueGuestPass, type CreatedGuestPass, type IssuableType } from '../../api/guestPasses'
import { fromDateTimeLocal } from '../../lib/datetimeLocal'
import { useApiErrors } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'
import { useOnce } from '../../lib/useOnce'
import { DateTimeInput } from '../DateTimeInput'
import { QrLink } from '../QrLink'

const HOUR = 60 * 60 * 1000

/** Issues a guest pass of one of the types and shows its one-time link. */
export function IssuePassModal({ opened, onClose, types }: { opened: boolean; onClose(): void; types: IssuableType[] }) {
  const { t } = useTranslation()
  return (
    <Modal opened={opened} onClose={onClose} title={t('guests.issue')} centered>
      <IssueBody types={types} onClose={onClose} />
    </Modal>
  )
}

function IssueBody({ types, onClose }: { types: IssuableType[]; onClose(): void }) {
  const [created, setCreated] = useState<CreatedGuestPass | null>(null)
  return created ? <IssueResult created={created} onClose={onClose} /> : <IssueForm types={types} onCreated={setCreated} onCancel={onClose} />
}

function IssueForm({ types, onCreated, onCancel }: { types: IssuableType[]; onCreated(c: CreatedGuestPass): void; onCancel(): void }) {
  const { t, i18n } = useTranslation()
  const issue = useIssueGuestPass()
  const free = types.filter((x) => x.left !== 0)
  const [typeId, setTypeId] = useState<string | null>(free[0] ? String(free[0].id) : null)
  const [note, setNote] = useState('')
  const [phone, setPhone] = useState('')
  const [start, setStart] = useState('')
  const [badStart, setBadStart] = useState(false)
  const [hours, setHours] = useState<number | string>(Math.min(3, free[0]?.maxHours ?? 3))
  const [opened] = useState(() => Date.now())
  const { message, fields } = useApiErrors(issue.error)
  const type = types.find((x) => String(x.id) === typeId)
  const max = type?.maxHours ?? 1
  const h = Number(hours)
  const ready = !!type && type.left !== 0 && Number.isInteger(h) && h >= 1 && h <= max && !badStart
  const startsAt = fromDateTimeLocal(start)
  const until = ready ? new Date((startsAt ? new Date(startsAt).getTime() : opened) + h * HOUR).toISOString() : null
  const pick = (id: string | null) => {
    setTypeId(id)
    const next = types.find((x) => String(x.id) === id)
    if (next && h > next.maxHours) setHours(next.maxHours)
  }
  const save = useOnce(async () => {
    onCreated(await issue.mutateAsync({ typeId: Number(typeId), note: note.trim(), phone: phone.trim(), startsAt: startsAt ?? undefined, hours: h }))
  })
  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    if (ready) save()
  }
  return (
    <form onSubmit={onSubmit}>
      <Stack>
        <Select label={t('guests.type')} description={type?.description || undefined} value={typeId} onChange={pick} allowDeselect={false}
          data={types.map((x) => ({ value: String(x.id), label: x.left === 0 ? t('guests.typeFull', { name: x.name }) : x.name, disabled: x.left === 0 }))}
          error={issue.error?.fields.typeId === 'too_many' ? t('guests.tooMany') : fields.typeId} />
        <TextInput label={t('guests.note')} description={t('guests.noteHint')} value={note} maxLength={100}
          onChange={(e) => setNote(e.currentTarget.value)} error={fields.note} />
        <TextInput label={t('guests.phone')} description={t('guests.phoneHint')} placeholder={t('login.phonePlaceholder')} type="tel" value={phone}
          onChange={(e) => setPhone(e.currentTarget.value)} error={fields.phone} />
        {type && type.places.length > 0 && <Text size="sm" c="dimmed" data-testid="guest-places">{t('guests.places', { places: type.places.join('; ') })}</Text>}
        <DateTimeInput label={t('guests.start')} description={t('guests.startHint')} value={start}
          onChange={(v, bad) => { setStart(v); setBadStart(bad) }} error={issue.error?.fields.startsAt === 'too_far' ? t('guests.tooFar') : fields.startsAt} />
        <NumberInput label={t('guests.hours')} description={t('guests.hoursHint', { max })} value={hours} onChange={setHours} min={1} max={max}
          clampBehavior="blur" allowDecimal={false} allowNegative={false} error={fields.hours} />
        {until && <Text size="sm">{t('guests.willEnd', { at: formatDateTime(until, i18n.language) })}</Text>}
        {message && <Alert color="red">{message}</Alert>}
        <Group justify="flex-end">
          <Button variant="default" onClick={onCancel}>{t('common.cancel')}</Button>
          <Button type="submit" loading={issue.isPending} disabled={!ready}>{t('guests.create')}</Button>
        </Group>
      </Stack>
    </form>
  )
}

/** The pass just made: its link (shown only now) as a QR code and the ready text to send. */
function IssueResult({ created, onClose }: { created: CreatedGuestPass; onClose(): void }) {
  const { t, i18n } = useTranslation()
  const { pass, link } = created
  const text = t('guests.readyText', { type: pass.type, from: formatDateTime(pass.startsAt, i18n.language), until: formatDateTime(pass.endsAt, i18n.language),
    link, interpolation: { escapeValue: false } })
  return (
    <Stack>
      <Alert color="green" icon={<IconCheck size={16} />}>{t(pass.phone ? 'guests.createdPhone' : 'guests.created', { phone: pass.phone })}</Alert>
      <QrLink url={link} copy />
      <Stack gap={4}>
        <Text size="sm" fw={500}>{t('guests.readyTextLabel')}</Text>
        <Paper withBorder p="xs">
          <Text size="sm" style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }} data-testid="guest-ready-text">{text}</Text>
        </Paper>
        <CopyButton value={text}>
          {({ copied, copy }) => (
            <Button variant="light" size="xs" w="fit-content" onClick={copy} leftSection={copied ? <IconCheck size={14} /> : <IconCopy size={14} />}>
              {copied ? t('common.copied') : t('guests.copyText')}
            </Button>
          )}
        </CopyButton>
      </Stack>
      <Group justify="flex-end">
        <Button variant="default" onClick={onClose}>{t('common.close')}</Button>
      </Group>
    </Stack>
  )
}
