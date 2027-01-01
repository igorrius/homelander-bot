import { Alert, Anchor, Badge, Button, Group, List, Loader, Modal, Stack, Text } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { IconArrowMerge } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useMergePreview, useMergeUser, type MergeMoves, type MergePerson, type MergeReport } from '../../api/admin'
import type { UserCard } from '../../api/types'
import { errorText } from '../../lib/errors'
import { formatDateTime, fullName } from '../../lib/format'
import { UserSelect } from './property/Pickers'

/** The lines of a merge's moves that are not zero, in the order a person reads them. */
const moveKeys: (keyof MergeMoves)[] = [
  'residencies', 'residenciesKept', 'roles', 'rolesKept', 'labels', 'owners', 'poas', 'vehicles', 'vehiclesKept', 'pets',
  'requests', 'requestFollows', 'requestAssigned', 'projectTeam', 'fieldValues', 'fieldValuesKept', 'signIdentity',
  'ballots', 'ballotsDropped', 'responses', 'responsesDropped',
]

function Person({ p }: { p: MergePerson }) {
  const { t } = useTranslation()
  return (
    <Group gap="xs">
      <Anchor component={Link} to={`/admin/users/${p.id}`} size="sm">{p.name || `#${p.id}`}</Anchor>
      <Text size="sm" c="dimmed">{p.phone}</Text>
      <Badge variant="light" color="gray">{t(`userStatus.${p.status}`, { defaultValue: p.status })}</Badge>
    </Group>
  )
}

/** What a merge does: who is closed, who is kept, and what moves (the panel's preview and a proposal's). */
export function MergeReportView({ r }: { r: MergeReport }) {
  const { t } = useTranslation()
  const lines = moveKeys.filter((k) => r.moves[k] === true || (typeof r.moves[k] === 'number' && r.moves[k] > 0))
  return (
    <Stack gap="xs" data-testid="merge-report">
      <Text size="sm" fw={500}>{t('admin.user.merge.from')}</Text>
      <Person p={r.from} />
      <Text size="sm" fw={500}>{t('admin.user.merge.into')}</Text>
      <Person p={r.into} />
      <Text size="sm" fw={500}>{t('admin.user.merge.moves')}</Text>
      {lines.length === 0 && !r.note && Object.keys(r.channels).length === 0 ? (
        <Text size="sm" c="dimmed">{t('admin.user.merge.nothing')}</Text>
      ) : (
        <List size="sm" spacing={2}>
          {lines.map((k) => <List.Item key={k}>{t(`admin.user.merge.move.${k}`, { count: Number(r.moves[k]) })}</List.Item>)}
          {Object.entries(r.channels).map(([kind, what]) => (
            <List.Item key={kind}>{t(`admin.user.merge.channel.${what}`, { kind: kind === 'telegram' ? 'Telegram' : kind })}</List.Item>
          ))}
          {r.note && <List.Item>{t('admin.user.merge.note')}</List.Item>}
          {r.noteKept && <List.Item>{t('admin.user.merge.noteKept')}</List.Item>}
        </List>
      )}
      <Text size="xs" c="dimmed">{t('admin.user.merge.phoneNote', { phone: r.from.phone })}</Text>
    </Stack>
  )
}

/** "Merge with…": the duplicate (this card) goes into the account the admin picks, after a preview. No undo. */
export function MergeButton({ card, disabled }: { card: UserCard; disabled?: boolean }) {
  const { t } = useTranslation()
  const { user } = card
  const [opened, setOpened] = useState(false)
  const [into, setInto] = useState<number | null>(null)
  const preview = useMergePreview(user.id, into)
  const merge = useMergeUser(user.id)
  const close = () => {
    setOpened(false)
    setInto(null)
    merge.reset()
  }
  const submit = () => {
    if (into === null) return
    merge.mutate(into, {
      onSuccess: () => {
        close()
        notifications.show({ message: t('admin.user.merge.done'), color: 'green' })
      },
    })
  }
  return (
    <>
      <Button variant="subtle" size="xs" leftSection={<IconArrowMerge size={14} />} disabled={disabled} onClick={() => setOpened(true)}>
        {t('admin.user.merge.button')}
      </Button>
      <Modal opened={opened} onClose={close} title={t('admin.user.merge.title', { name: fullName(user) })} centered size="lg">
        <Stack gap="sm">
          <Text size="sm">{t('admin.user.merge.text')}</Text>
          <UserSelect label={t('admin.user.merge.pick')} value={into} onChange={setInto} />
          {into === user.id ? (
            <Alert color="yellow">{t('admin.user.merge.same')}</Alert>
          ) : into !== null && preview.isPending ? (
            <Loader size="sm" />
          ) : preview.isError ? (
            <Alert color="red">{errorText(t, preview.error)}</Alert>
          ) : preview.data ? (
            <MergeReportView r={preview.data} />
          ) : null}
          <Alert color="orange" variant="light">{t('admin.user.merge.noUndo')}</Alert>
          {merge.error && <Alert color="red">{errorText(t, merge.error)}</Alert>}
          <Group justify="flex-end">
            <Button variant="default" onClick={close}>{t('common.cancel')}</Button>
            <Button color="orange" loading={merge.isPending} disabled={!preview.data || into === user.id} onClick={submit}>
              {t('admin.user.merge.confirm')}
            </Button>
          </Group>
        </Stack>
      </Modal>
    </>
  )
}

/** On a merged duplicate's card: where the person's account is now. */
export function MergedNote({ card }: { card: UserCard }) {
  const { t, i18n } = useTranslation()
  const { user } = card
  if (!user.mergedInto) return null
  return (
    <Alert color="gray" icon={<IconArrowMerge size={18} />} data-testid="merged">
      {t('admin.user.merge.mergedAt', { at: user.mergedAt ? formatDateTime(user.mergedAt, i18n.language) : '' })}{' '}
      <Anchor component={Link} to={`/admin/users/${user.mergedInto}`}>{t('admin.user.merge.openKept', { id: user.mergedInto })}</Anchor>
    </Alert>
  )
}
