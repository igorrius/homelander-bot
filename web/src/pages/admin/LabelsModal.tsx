import { Alert, Badge, Button, Group, Modal, Stack, Text, TextInput } from '@mantine/core'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useCreateLabel, useLabels, useSetLabels } from '../../api/chats'
import type { LabelTargetType } from '../../api/types'
import { LabelMultiSelect } from '../../components/LabelPicker'
import { useApiErrors } from '../../lib/errors'

/** Picks the labels of a chat, topic or person; a new label can be created on the spot. */
export function LabelsModal({ target, current, title, onClose }: {
  target: { type: LabelTargetType; id: number }
  current: number[]
  title: string
  onClose(): void
}) {
  const { t } = useTranslation()
  const create = useCreateLabel()
  const save = useSetLabels()
  // On a person, labels kept by residency status follow their residencies: shown, not picked.
  const all = useLabels()
  const byStatus = target.type === 'user' ? (all.data ?? []).filter((l) => l.statusId != null) : []
  const [selected, setSelected] = useState<number[]>(current)
  const picked = selected.filter((id) => !byStatus.some((l) => l.id === id))
  const [name, setName] = useState('')
  const created = useApiErrors(create.error)
  const saved = useApiErrors(save.error)
  return (
    <Modal opened onClose={onClose} title={title} centered closeButtonProps={{ 'aria-label': t('common.close') }}>
      <Stack>
        {byStatus.some((l) => current.includes(l.id)) && (
          <Stack gap={4}>
            <Text size="sm" fw={500}>{t('admin.labels.byStatusOnPerson')}</Text>
            <Group gap={4}>
              {byStatus.filter((l) => current.includes(l.id)).map((l) => (
                <Badge key={l.id} variant="light" color="teal" radius="sm" tt="none">{l.name}</Badge>
              ))}
            </Group>
          </Stack>
        )}
        <LabelMultiSelect label={t('admin.labels.title')} value={picked} onChange={(ids) => setSelected([...ids].sort((a, b) => a - b))}
          labels={target.type === 'user' && all.data ? all.data.filter((l) => l.statusId == null) : undefined}
          data-testid="labels-modal-picker" />
        <Group align="flex-end" wrap="nowrap">
          <TextInput style={{ flex: 1 }} label={t('admin.labels.newLabel')} value={name} error={created.fields.name ?? created.message}
            onChange={(e) => setName(e.currentTarget.value)} />
          <Button variant="default" loading={create.isPending} disabled={name.trim() === ''}
            onClick={() => create.mutate({ name: name.trim(), description: '' }, {
              onSuccess: (l) => {
                setSelected((s) => [...s, l.id].sort((a, b) => a - b))
                setName('')
              },
            })}>
            {t('admin.labels.create')}
          </Button>
        </Group>
        {saved.message && <Alert color="red">{saved.message}</Alert>}
        <Group justify="flex-end">
          <Button loading={save.isPending} onClick={() => save.mutate({ ...target, labelIds: picked }, { onSuccess: onClose })}>
            {t('common.save')}
          </Button>
        </Group>
      </Stack>
    </Modal>
  )
}
