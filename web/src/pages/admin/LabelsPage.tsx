import { Alert, Badge, Button, Group, Loader, Modal, Stack, Table, Text, TextInput, Textarea, Tooltip } from '@mantine/core'
import { IconKey, IconMessages, IconPlus } from '@tabler/icons-react'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useStatuses } from '../../api/admin'
import { useChats, useCreateLabel, useDeleteLabel, useLabels, useUpdateLabel } from '../../api/chats'
import type { Label } from '../../api/types'
import { ConfirmButton } from '../../components/ConfirmButton'
import { PageHeader } from '../../components/PageHeader'
import { grantName } from '../../lib/access'
import { labelPlaces } from '../../lib/chats'
import { errorText, useApiErrors } from '../../lib/errors'
import { useLocalized } from '../../lib/localized'
import { ChatsTabs } from './ChatsTabs'
import { TestSendButton } from './TestSendButton'

function LabelForm({ initial, onDone }: { initial?: Label; onDone(): void }) {
  const { t } = useTranslation()
  const create = useCreateLabel()
  const update = useUpdateLabel(initial?.id ?? 0)
  const m = initial ? update : create
  const [name, setName] = useState(initial?.name ?? '')
  const [description, setDescription] = useState(initial?.description ?? '')
  const managed = initial?.statusId != null
  const { message, fields } = useApiErrors(m.error)
  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    m.mutate({ name: name.trim(), description: description.trim() }, { onSuccess: onDone })
  }
  return (
    <form onSubmit={onSubmit}>
      <Stack>
        <TextInput label={t('admin.labels.name')} value={name} onChange={(e) => setName(e.currentTarget.value)} error={fields.name} data-autofocus
          disabled={managed} description={managed ? t('admin.labels.nameManaged') : undefined} />
        <Textarea label={t('admin.labels.descriptionField')} value={description} onChange={(e) => setDescription(e.currentTarget.value)} error={fields.description} autosize minRows={2} />
        {message && <Alert color="red">{message}</Alert>}
        <Group justify="flex-end">
          <Button type="submit" loading={m.isPending}>{t('common.save')}</Button>
        </Group>
      </Stack>
    </form>
  )
}

/** Up to this many people a label's row names them; above it, and on labels by status, only counts them. */
const maxNamedPeople = 10

/** The list of labels: where each hangs, what uses it. */
export function LabelsPage() {
  const { t, i18n } = useTranslation()
  const labels = useLabels()
  const chats = useChats()
  const statuses = useStatuses()
  const text = useLocalized()
  const statusName = (id: number) => {
    const s = statuses.data?.find((x) => x.id === id)
    return s ? text(s.names) : `#${id}`
  }
  const del = useDeleteLabel()
  const [editing, setEditing] = useState<Label | 'new' | null>(null)
  const places = (l: Label) => labelPlaces(t, l, chats.data ?? [])
  // A label by status, or one on many people, shows how many people it has instead of every name.
  const collapsed = (l: Label) => l.users.length > 0 && (l.statusId != null || l.users.length > maxNamedPeople)
  const shown = (l: Label) => (collapsed(l) ? labelPlaces(t, { ...l, targets: l.targets.filter((tg) => tg.type !== 'user') }, chats.data ?? []) : places(l))
  const deleteMessage = (l: Label) =>
    [
      t('admin.labels.deleteConfirm', { name: l.name }),
      l.targets.length > 0 ? t('admin.labels.deleteLoses', { places: [...shown(l), ...(collapsed(l) ? [t('admin.labels.people', { count: l.users.length })] : [])].join(', ') }) : '',
      l.usedByNotices.length > 0
        ? t('admin.labels.deleteSetting', { settings: l.usedByNotices.map((k) => t(`admin.notifications.kinds.${k}.title`)).join(', ') })
        : '',
      (l.grants ?? []).length > 0 ? t('admin.labels.deleteGrants', { grants: (l.grants ?? []).map((g) => grantName(g, i18n.language)).join(', ') }) : '',
    ].filter(Boolean).join(' ')
  return (
    <Stack>
      <PageHeader icon={IconMessages} title={t('admin.chats.title')} description={t('admin.labels.description')}
        actions={<Button leftSection={<IconPlus size={16} />} onClick={() => setEditing('new')}>{t('admin.labels.add')}</Button>} />
      <ChatsTabs />
      {labels.isPending ? (
        <Loader />
      ) : labels.isError ? (
        <Alert color="red">{errorText(t, labels.error)}</Alert>
      ) : labels.data.length === 0 ? (
        <Text c="dimmed">{t('admin.labels.empty')}</Text>
      ) : (
        <Table striped>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>{t('admin.labels.name')}</Table.Th>
              <Table.Th>{t('admin.labels.where')}</Table.Th>
              <Table.Th>{t('admin.labels.usedBy')}</Table.Th>
              <Table.Th />
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {labels.data.map((l) => (
              <Table.Tr key={l.id}>
                <Table.Td>
                  <Group gap={6} wrap="nowrap">
                    <Text fw={500}>{l.name}</Text>
                    {l.statusId != null && (
                      <Tooltip label={t('admin.labels.byStatusHint', { status: statusName(l.statusId) })} multiline w={280} withArrow>
                        <Badge variant="light" color="teal" radius="sm" tt="none">{t('admin.labels.byStatus')}</Badge>
                      </Tooltip>
                    )}
                  </Group>
                  {l.description && <Text size="xs" c="dimmed">{l.description}</Text>}
                </Table.Td>
                <Table.Td>
                  {l.targets.length === 0 ? (
                    <Text size="sm" c="dimmed">{t('admin.labels.nowhere')}</Text>
                  ) : (
                    <Group gap={4}>
                      {shown(l).map((p) => <Badge key={p} variant="light" radius="sm" tt="none">{p}</Badge>)}
                      {collapsed(l) && (
                        <Tooltip label={t('admin.labels.peopleReachable', { count: l.users.filter((u) => u.reachable).length })} withArrow>
                          <Badge variant="light" color="gray" radius="sm" tt="none">{t('admin.labels.people', { count: l.users.length })}</Badge>
                        </Tooltip>
                      )}
                    </Group>
                  )}
                </Table.Td>
                <Table.Td>
                  <Group gap={4}>
                    {l.usedByNotices.map((k) => (
                      <Badge key={k} color="grape" radius="sm" tt="none">{t(`admin.notifications.kinds.${k}.title`)}</Badge>
                    ))}
                    {(l.grants ?? []).map((g) => (
                      <Tooltip key={`${g.module}.${g.field}`} label={t('admin.labels.grantsHint')} multiline w={280} withArrow>
                        <Badge color="orange" variant="light" radius="sm" tt="none" leftSection={<IconKey size={12} />}>{grantName(g, i18n.language)}</Badge>
                      </Tooltip>
                    ))}
                  </Group>
                </Table.Td>
                <Table.Td>
                  <Group gap={4} justify="flex-end" wrap="nowrap">
                    {l.targets.length > 0 && <TestSendButton target={{ type: 'label', id: l.id }} />}
                    <Button size="xs" variant="subtle" onClick={() => setEditing(l)}>{t('common.edit')}</Button>
                    {l.statusId == null && (
                      <ConfirmButton size="xs" variant="subtle" color="red" message={deleteMessage(l)} onConfirm={() => del.mutate(l.id)}>
                        {t('common.delete')}
                      </ConfirmButton>
                    )}
                  </Group>
                </Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      )}
      {del.isError && <Alert color="red">{errorText(t, del.error)}</Alert>}
      <Modal opened={editing !== null} onClose={() => setEditing(null)} title={editing === 'new' ? t('admin.labels.add') : t('common.edit')} centered
        closeButtonProps={{ 'aria-label': t('common.close') }}>
        {editing !== null && <LabelForm initial={editing === 'new' ? undefined : editing} onDone={() => setEditing(null)} />}
      </Modal>
    </Stack>
  )
}
