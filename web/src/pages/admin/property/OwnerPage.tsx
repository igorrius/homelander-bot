import { Accordion, Alert, Anchor, Breadcrumbs, Button, Card, Group, Loader, Modal, SegmentedControl, SimpleGrid, Stack, Text, TextInput, Textarea, Title } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { IconBuildingStore, IconLink, IconPencil, IconTrash, IconUser } from '@tabler/icons-react'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useParams } from 'react-router'
import { useOwnershipFields } from '../../../api/fields'
import { formatDay, today, useDeleteOwner, useOwner, useOwnerSuggestions, useUpdateOwner, type Owner, type OwnerKind, type Ownership,
  type PowerOfAttorney } from '../../../api/property'
import type { Premise } from '../../../api/types'
import { PageHeader } from '../../../components/PageHeader'
import { errorText, useApiErrors } from '../../../lib/errors'
import { premisePlace } from '../../../lib/premises'
import { ModuleGate } from '../ModuleOff'
import { FieldColumns } from './FieldValues'
import { UserSelect } from './Pickers'
import { ReasonModal } from './ReasonModal'
import { StateBadge } from './StateBadge'
import { RecordSections } from '../../../components/modulePage/RecordSections'

/** Changes an owner party's kind, name and notes; their records keep their state. */
function OwnerModal({ owner, onClose }: { owner: Owner; onClose(): void }) {
  const { t } = useTranslation()
  const update = useUpdateOwner()
  const [kind, setKind] = useState<OwnerKind>(owner.kind)
  const [name, setName] = useState(owner.name)
  const [notes, setNotes] = useState(owner.notes)
  const { message, fields } = useApiErrors(update.error)
  const submit = (e: FormEvent) => {
    e.preventDefault()
    update.mutate({ id: owner.id, kind, name: name.trim(), notes: notes.trim() }, { onSuccess: onClose })
  }
  return (
    <Modal opened onClose={onClose} title={t('admin.property.edit')} centered>
      <form onSubmit={submit} data-testid="owner-modal">
        <Stack>
          <SegmentedControl value={kind} onChange={(v) => setKind(v as OwnerKind)}
            data={[{ value: 'person', label: t('admin.property.ownerKind.person') }, { value: 'organisation', label: t('admin.property.ownerKind.organisation') }]} />
          <TextInput label={t('admin.property.ownerName')} required maxLength={200} value={name} onChange={(e) => setName(e.currentTarget.value)} error={fields.name} />
          <Textarea label={t('admin.property.notes')} description={t('admin.property.notesHint')} maxLength={1000} autosize minRows={2}
            value={notes} onChange={(e) => setNotes(e.currentTarget.value)} error={fields.notes} />
          {message && <Alert color="red">{message}</Alert>}
          <Group justify="flex-end">
            <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
            <Button type="submit" loading={update.isPending} disabled={!name.trim()}>{t('common.save')}</Button>
          </Group>
        </Stack>
      </form>
    </Modal>
  )
}

/** The owner's link to a user of the system: suggestions by name or phone, a search, or unlinking. */
function UserLink({ owner }: { owner: Owner }) {
  const { t } = useTranslation()
  const update = useUpdateOwner()
  const suggestions = useOwnerSuggestions(owner.id, owner.userId === null)
  const [picked, setPicked] = useState<number | null>(null)
  const link = (userId: number | null) => update.mutate({ id: owner.id, userId }, {
    onSuccess: () => notifications.show({ message: t('admin.property.saved'), color: 'green' }),
  })
  if (owner.userId !== null) {
    return (
      <Group gap="xs" wrap="wrap">
        <Anchor component={Link} to={`/admin/users/${owner.userId}`} size="sm">{owner.userName}</Anchor>
        <Button size="compact-xs" variant="subtle" color="gray" onClick={() => link(null)} loading={update.isPending}>{t('admin.property.unlink')}</Button>
      </Group>
    )
  }
  return (
    <Stack gap="xs">
      <Text size="sm" c="dimmed">{t('admin.property.noUser')}</Text>
      {(suggestions.data?.length ?? 0) > 0 && (
        <Group gap="xs" wrap="wrap" data-testid="owner-suggestions">
          <Text size="xs" c="dimmed">{t('admin.property.suggestions')}</Text>
          {suggestions.data!.map((u) => (
            <Button key={u.id} size="compact-xs" variant="light" leftSection={<IconLink size={12} />} onClick={() => link(u.id)}>
              {`${u.name} · ${u.phone}`}
            </Button>
          ))}
        </Group>
      )}
      <Group gap="xs" align="center" wrap="wrap">
        <div style={{ flex: '1 1 220px', minWidth: 0 }}>
          <UserSelect label={t('admin.property.linkUser')} value={picked} onChange={setPicked} hideLabel />
        </div>
        <Button onClick={() => picked && link(picked)} disabled={!picked} loading={update.isPending}>{t('admin.property.linkUser')}</Button>
      </Group>
      {update.error && <Alert color="red">{errorText(t, update.error)}</Alert>}
    </Stack>
  )
}

function OwnerView() {
  const { t, i18n } = useTranslation()
  const id = Number(useParams().id)
  const card = useOwner(id)
  const defs = useOwnershipFields()
  const remove = useDeleteOwner()
  const navigate = useNavigate()
  const [editing, setEditing] = useState(false)
  const [deleting, setDeleting] = useState(false)
  if (card.isPending) return <Loader />
  if (card.isError) return <Alert color="red">{errorText(t, card.error)}</Alert>
  const { owner, ownerships, poas, premises } = card.data
  const lang = i18n.language
  const premise = (pid: number): Premise | undefined => premises[String(pid)]
  const place = (pid: number) => {
    const p = premise(pid)
    return p ? <Anchor component={Link} to={`/admin/premises/${pid}`} size="sm">{premisePlace(t, p)}</Anchor> : <Text size="sm">#{pid}</Text>
  }
  const dates = (from: string, to: string | null) =>
    to ? t('admin.property.period', { from: formatDay(from, lang), to: formatDay(to, lang) }) : t('admin.property.since', { date: formatDay(from, lang) })
  // As on the premise card: what stands today on top, ended and rejected records in a collapsed history.
  const now = today()
  const ownCurrent = (o: Ownership) => o.state !== 'rejected' && (o.validTo === null || o.validTo > now)
  const poaCurrent = (p: PowerOfAttorney) => p.state !== 'rejected' && (p.validTo === null || p.validTo >= now)
  const currentOwn = ownerships.filter(ownCurrent)
  const pastOwn = ownerships.filter((o) => !ownCurrent(o))
  const currentPoas = poas.filter(poaCurrent)
  const pastPoas = poas.filter((p) => !poaCurrent(p))
  const ownershipRow = (o: Ownership) => (
    <Group key={`o${o.id}`} justify="space-between" gap="xs" wrap="nowrap" align="flex-start" data-testid={`owner-record-${o.id}`}>
      <Stack gap={2} miw={0}>
        {place(o.premiseId)}
        <Text size="xs" c="dimmed">{`${o.share} · ${dates(o.validFrom, o.validTo)}`}</Text>
        <FieldColumns rec={o} defs={defs} />
        {o.state === 'rejected' && <Text size="xs" c="red" style={{ overflowWrap: 'anywhere' }}>{t('admin.property.rejectedBecause', { reason: o.rejectReason })}</Text>}
      </Stack>
      <StateBadge state={o.state} />
    </Group>
  )
  const poaRow = (p: PowerOfAttorney) => (
    <Group key={`p${p.id}`} justify="space-between" gap="xs" wrap="nowrap" align="flex-start">
      <Stack gap={2} miw={0}>
        {place(p.premiseId)}
        <Text size="xs" c="dimmed" style={{ overflowWrap: 'anywhere' }}>{`→ ${p.repUserName || p.repName} · ${p.scope} · ${dates(p.validFrom, p.validTo)}`}</Text>
        {p.state === 'rejected' && <Text size="xs" c="red" style={{ overflowWrap: 'anywhere' }}>{t('admin.property.rejectedBecause', { reason: p.rejectReason })}</Text>}
      </Stack>
      <StateBadge state={p.state} />
    </Group>
  )
  return (
    <Stack>
      <Breadcrumbs>
        <Anchor component={Link} to="/admin/property/owners" size="sm">{t('admin.property.owners')}</Anchor>
        <Text size="sm" c="dimmed" truncate="end" maw={240}>{owner.name}</Text>
      </Breadcrumbs>
      <PageHeader icon={owner.kind === 'organisation' ? IconBuildingStore : IconUser} title={owner.name}
        description={t(`admin.property.ownerKind.${owner.kind}`)} />
      <SimpleGrid cols={{ base: 1, md: 2 }}>
        <Card withBorder data-testid="owner-card">
          <Stack gap="sm">
            <Group justify="space-between" gap="xs">
              <Title order={3} size="h4">{t('admin.property.owner')}</Title>
              <Group gap="xs">
                <Button size="xs" variant="light" leftSection={<IconPencil size={14} />} onClick={() => setEditing(true)}>{t('admin.property.edit')}</Button>
                {owner.premises === 0 && (
                  <Button size="xs" variant="light" color="red" leftSection={<IconTrash size={14} />} onClick={() => setDeleting(true)}
                    data-testid="delete-owner">{t('admin.property.delete')}</Button>
                )}
              </Group>
            </Group>
            <div>
              <Text size="xs" c="dimmed">{t('admin.property.notes')}</Text>
              <Text size="sm" style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>{owner.notes || '—'}</Text>
            </div>
            <div>
              <Text size="xs" c="dimmed" mb={4}>{t('admin.property.user')}</Text>
              <UserLink owner={owner} />
            </div>
          </Stack>
        </Card>
        <Card withBorder data-testid="owner-records">
          <Stack gap="sm">
            <Title order={3} size="h4">{t('admin.property.records')}</Title>
            {currentOwn.length === 0 && <Text size="sm" c="dimmed">{t('admin.property.noOwners')}</Text>}
            {currentOwn.map(ownershipRow)}
            {currentPoas.length > 0 && (
              <>
                <Title order={4} size="h5" mt="xs">{t('admin.property.givenPoas')}</Title>
                {currentPoas.map(poaRow)}
              </>
            )}
            {pastOwn.length + pastPoas.length > 0 && (
              <Accordion variant="contained" chevronPosition="left" data-testid="owner-history">
                <Accordion.Item value="history">
                  <Accordion.Control>{t('admin.property.history', { count: pastOwn.length + pastPoas.length })}</Accordion.Control>
                  <Accordion.Panel>
                    <Stack gap="sm">
                      <Text size="xs" c="dimmed">{t('admin.property.historyHint')}</Text>
                      {pastOwn.map(ownershipRow)}
                      {pastPoas.length > 0 && <Title order={4} size="h5">{t('admin.property.givenPoas')}</Title>}
                      {pastPoas.map(poaRow)}
                    </Stack>
                  </Accordion.Panel>
                </Accordion.Item>
              </Accordion>
            )}
          </Stack>
        </Card>
      </SimpleGrid>
      <RecordSections surface="owner" record={owner.id} />
      {editing && <OwnerModal owner={owner} onClose={() => setEditing(false)} />}
      {deleting && (
        <ReasonModal opened title={t('admin.property.deleteOwnerTitle')} hint={t('admin.property.deleteOwnerHint')} action={t('common.delete')}
          error={remove.error} busy={remove.isPending} onClose={() => { remove.reset(); setDeleting(false) }}
          onConfirm={(reason) => remove.mutate({ id: owner.id, reason }, {
            onSuccess: () => {
              notifications.show({ message: t('admin.property.ownerDeleted'), color: 'green' })
              void navigate('/admin/property/owners')
            },
          })} />
      )}
    </Stack>
  )
}

/** An owner party: notes, the link to a user, and every record on any premise. */
export function OwnerPage() {
  return (
    <ModuleGate code="property">
      <OwnerView />
    </ModuleGate>
  )
}
