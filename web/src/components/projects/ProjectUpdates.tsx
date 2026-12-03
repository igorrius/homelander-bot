import { Alert, Button, Card, Group, Modal, MultiSelect, Skeleton, Stack, Switch, Text, Textarea, Title } from '@mantine/core'
import { IconPencilPlus } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { usePostUpdate, useProjectOptions, useProjectsPlace, useProjectUpdates, type Project } from '../../api/projects'
import { useApiErrors } from '../../lib/errors'
import { PostCard } from '../../pages/cabinet/PostCard'

const maxBody = 4000

/** Write an update: the text, the labels it goes to in Telegram (the Feed's defaults first) and Important. */
function UpdateModal({ p, onClose }: { p: Project; onClose(): void }) {
  const { t } = useTranslation()
  const options = useProjectOptions()
  const save = usePostUpdate(p.id)
  const { message, fields } = useApiErrors(save.error)
  const [body, setBody] = useState('')
  const [labels, setLabels] = useState<string[] | null>(null)
  const [important, setImportant] = useState(false)
  const chosen = labels ?? (options.data?.feedLabelIds ?? []).map(String)
  return (
    <Modal opened onClose={onClose} title={t('projects.updates.write')} centered size="lg">
      <Stack gap="sm">
        <Text size="sm" c="dimmed">{t('projects.updates.hint')}</Text>
        <Textarea label={t('projects.updates.body')} value={body} onChange={(e) => setBody(e.currentTarget.value)} required autosize minRows={4}
          maxRows={14} maxLength={maxBody} error={fields.body} data-autofocus data-testid="update-body" />
        <MultiSelect label={t('projects.updates.labels')} description={t('projects.updates.labelsHint')} value={chosen} onChange={setLabels}
          data={(options.data?.labels ?? []).map((l) => ({ value: String(l.id), label: l.name }))} searchable clearable error={fields.labelIds}
          comboboxProps={{ withinPortal: true }} />
        <Switch label={t('projects.updates.important')} description={t('projects.updates.importantHint')} checked={important}
          onChange={(e) => setImportant(e.currentTarget.checked)} />
        {message && <Alert color="red">{message}</Alert>}
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
          <Button loading={save.isPending} disabled={body.trim() === ''} data-testid="update-publish"
            onClick={() => save.mutate({ body, labelIds: chosen.map(Number), important }, { onSuccess: onClose })}>
            {t('projects.updates.publish')}
          </Button>
        </Group>
      </Stack>
    </Modal>
  )
}

/**
 * A project's updates (§9): Feed posts linked to it, newest first, and Write an update for the Project tick and
 * admins. Hidden while the Feed is off, and for residents while there are none.
 */
export function ProjectUpdates({ p }: { p: Project }) {
  const { t } = useTranslation()
  const place = useProjectsPlace()
  const shown = p.feedOn && p.published
  const updates = useProjectUpdates(p.id, shown)
  const [writing, setWriting] = useState(false)
  if (!shown) return null
  const items = updates.data ?? []
  if (!p.can.postUpdate && !updates.isPending && items.length === 0) return null
  return (
    <Card withBorder data-testid="project-updates">
      <Stack gap="sm">
        <Group justify="space-between" gap="sm">
          <Title order={2} size="h4">{t('projects.updates.title')}</Title>
          {p.can.postUpdate && (
            <Button variant="light" leftSection={<IconPencilPlus size={16} />} onClick={() => setWriting(true)} data-testid="write-update">
              {t('projects.updates.write')}
            </Button>
          )}
        </Group>
        {updates.isPending ? <Skeleton h={80} radius="md" /> : items.length === 0 ? (
          <Text size="sm" c="dimmed">{t('projects.updates.none')}</Text>
        ) : (
          <Stack gap="sm">
            {items.map((u) => <PostCard key={u.id} post={u} noProject to={place === 'cabinet' ? `/my/feed/${u.id}` : undefined} testId={`update-${u.id}`} />)}
          </Stack>
        )}
      </Stack>
      {writing && <UpdateModal p={p} onClose={() => setWriting(false)} />}
    </Card>
  )
}
