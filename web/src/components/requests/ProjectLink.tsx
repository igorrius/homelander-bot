import { Alert, Badge, Button, Group, List, Modal, Select, Stack, Text, Textarea, TextInput, Tooltip } from '@mantine/core'
import { IconBriefcase, IconBriefcaseOff, IconPlus } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'
import { useLinkRequests, useProjectFromRequests, useProjectOptions, useUnlinkProject } from '../../api/requestProjects'
import type { RequestItem, RequestProject, RequestView } from '../../api/requests'
import { errorText, useApiErrors } from '../../lib/errors'
import { PageLink } from '../PageLink'
import { projectAdminPath } from '../../lib/projects'

// A request done in a project (#459): the project leads it. These are the request's side of the link: the note on
// its page, the dispatcher's "Move to a project…", the board's badge and "Create a project" from a selection.

/** On a request's page: the project it is done in. The team gets the project and its stage with "Take out"; a
 * resident gets "Will be done as part of the project «…»", or only "Work is planned" while the project is a draft. */
export function ProjectNote({ v, team }: { v: RequestView; team: boolean }) {
  const { t } = useTranslation()
  const unlink = useUnlinkProject(v.id)
  const p = v.project
  if (!p) return null
  if (!team) {
    return (
      <Alert color="indigo" variant="light" icon={<IconBriefcase size={18} />} data-testid="project-note"
        title={p.title ? t('requests.project.resident', { title: p.title }) : t('requests.project.planned')}>
        <Stack gap={4}>
          <Text size="sm">{p.title ? t('requests.project.residentHint') : t('requests.project.plannedHint')}</Text>
          {p.id && p.title ? <PageLink to={`/my/projects/${p.id}`} size="sm">{t('requests.project.open')}</PageLink> : null}
        </Stack>
      </Alert>
    )
  }
  return (
    <Alert color="indigo" variant="light" icon={<IconBriefcase size={18} />} data-testid="project-note"
      title={t('requests.project.inProject', { title: p.title ?? '' })}>
      <Stack gap={6}>
        {p.stageTitle && <Text size="sm">{t('requests.project.stageLine', { stage: p.stageTitle })}</Text>}
        {!p.published && <Text size="sm" c="dimmed">{t('requests.project.draftHint')}</Text>}
        <Text size="sm" c="dimmed">{t('requests.project.teamHint')}</Text>
        <Group gap="xs">
          {p.id ? <PageLink to={projectAdminPath(p.id)} size="sm">{t('requests.project.open')}</PageLink> : null}
          {v.canLinkProject && (
            <Tooltip label={t('requests.project.unlinkHint')} multiline w={280}>
              <Button size="compact-sm" variant="subtle" color="gray" leftSection={<IconBriefcaseOff size={14} />} loading={unlink.isPending}
                onClick={() => unlink.mutate()} data-testid="project-unlink">{t('requests.project.unlink')}</Button>
            </Tooltip>
          )}
        </Group>
        {unlink.error && <Alert color="red">{errorText(t, unlink.error)}</Alert>}
      </Stack>
    </Alert>
  )
}

/** On the board: the request is done in a project (its title on hover). */
export function ProjectBadge({ project }: { project: RequestProject | null }) {
  const { t } = useTranslation()
  if (!project) return null
  return (
    <Tooltip label={[project.title, project.stageTitle].filter(Boolean).join(' · ')}>
      <Badge size="sm" variant="light" color="indigo" leftSection={<IconBriefcase size={12} />} style={{ flexShrink: 0 }} tt="none" data-testid="project-badge">
        {t('requests.project.badge')}
      </Badge>
    </Tooltip>
  )
}

/**
 * Pick the project (and, optionally, one of its stages) the requests move into. Projects that are not finished are
 * offered, drafts marked; "New project" makes a draft from these requests instead.
 */
export function LinkProjectForm({ requests, current, onCancel, onDone, onNew }: {
  requests: Pick<RequestItem, 'id' | 'number' | 'title'>[]; current?: RequestProject | null; onCancel(): void; onDone(): void; onNew(): void
}) {
  const { t } = useTranslation()
  const options = useProjectOptions()
  const link = useLinkRequests()
  const [projectId, setProjectId] = useState<string | null>(current?.id ? String(current.id) : null)
  const [stageId, setStageId] = useState<string | null>(current?.stageId ? String(current.stageId) : null)
  const project = options.data?.find((p) => String(p.id) === projectId)
  const stages = (project?.stages ?? []).filter((s) => s.status !== 'done' && s.status !== 'cancelled')
  const { message, fields } = useApiErrors(link.error)
  return (
    <Stack>
      <Text size="sm" c="dimmed">{t('requests.project.hint')}</Text>
      {requests.length > 1 && (
        <List size="sm" spacing={2}>
          {requests.map((r) => <List.Item key={r.id}>№{r.number} · {r.title}</List.Item>)}
        </List>
      )}
      <Select label={t('requests.project.project')} placeholder={t('requests.project.search')} required searchable data-autofocus
        value={projectId} onChange={(v) => { setProjectId(v); setStageId(null) }} error={fields.projectId}
        nothingFoundMessage={t('requests.project.noProjects')} data-testid="project-pick"
        data={(options.data ?? []).map((p) => ({
          value: String(p.id),
          label: p.published ? `${p.title} · ${t(`projects.status.${p.status}`)}` : `${p.title} · ${t('requests.project.draft')}`,
        }))} />
      {stages.length > 0 && (
        <Select label={t('requests.project.stage')} placeholder={t('requests.project.wholeProject')} clearable value={stageId} onChange={setStageId}
          description={t('requests.project.stageHint')} error={fields.stageId}
          data={stages.map((s) => ({ value: String(s.id), label: s.title }))} />
      )}
      {project && !project.published && <Alert color="gray" variant="light">{t('requests.project.draftHint')}</Alert>}
      {message && <Alert color="red">{message}</Alert>}
      <Group justify="space-between">
        <Button variant="subtle" leftSection={<IconPlus size={16} />} onClick={onNew} data-testid="project-new">{t('requests.project.newProject')}</Button>
        <Group gap="xs">
          <Button variant="default" onClick={onCancel}>{t('common.cancel')}</Button>
          <Button disabled={!projectId} loading={link.isPending} data-testid="project-submit"
            onClick={() => projectId && link.mutate({ projectId: Number(projectId), stageId: stageId ? Number(stageId) : null, requestIds: requests.map((r) => r.id) },
              { onSuccess: onDone })}>
            {t('requests.project.submit')}
          </Button>
        </Group>
      </Group>
    </Stack>
  )
}

/** A draft project made from requests: title and summary here, who it is for from their places, the rest on its page. */
export function NewProjectForm({ requests, onCancel, onDone }: { requests: Pick<RequestItem, 'id' | 'number' | 'title'>[]; onCancel(): void; onDone(): void }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const create = useProjectFromRequests()
  const [title, setTitle] = useState('')
  const [summary, setSummary] = useState('')
  const { message, fields } = useApiErrors(create.error)
  return (
    <Stack>
      <Text size="sm" c="dimmed">{t('requests.project.new.hint')}</Text>
      <TextInput label={t('manage.about.name')} required maxLength={120} value={title} onChange={(e) => setTitle(e.currentTarget.value)} error={fields.title} data-autofocus />
      <Textarea label={t('manage.about.summary')} description={t('manage.about.summaryHint')} autosize minRows={2} maxLength={300} value={summary}
        onChange={(e) => setSummary(e.currentTarget.value)} error={fields.summary} />
      <Stack gap={4}>
        <Text size="sm" fw={500}>{t('requests.project.new.requests', { count: requests.length })}</Text>
        <List size="sm" spacing={2}>
          {requests.map((r) => <List.Item key={r.id}>№{r.number} · {r.title}</List.Item>)}
        </List>
      </Stack>
      {message && <Alert color="red">{message}</Alert>}
      <Group justify="flex-end">
        <Button variant="default" onClick={onCancel}>{t('common.cancel')}</Button>
        <Button disabled={!title.trim()} loading={create.isPending} data-testid="project-create"
          onClick={() => create.mutate({ title: title.trim(), summary: summary.trim(), requestIds: requests.map((r) => r.id) },
            { onSuccess: (p) => { onDone(); void navigate(projectAdminPath(p.id)) } })}>
          {t('requests.project.new.submit')}
        </Button>
      </Group>
    </Stack>
  )
}

/** "Move to a project…" and "New project" for some requests: the two modals, switched between; onDone after either
 * succeeded. */
export function ProjectModals({ requests, current, mode, onClose, onDone }: {
  requests: Pick<RequestItem, 'id' | 'number' | 'title'>[]; current?: RequestProject | null; mode: 'link' | 'new' | null
  onClose(): void; onDone?(): void
}) {
  const { t } = useTranslation()
  const [m, setM] = useState<'new' | null>(null)
  const shown = m ?? mode
  const close = () => { setM(null); onClose() }
  const done = () => { close(); onDone?.() }
  return (
    <>
      <Modal opened={shown === 'link'} onClose={close} title={t('requests.project.title')} size="lg">
        {shown === 'link' && <LinkProjectForm requests={requests} current={current} onCancel={close} onDone={done} onNew={() => setM('new')} />}
      </Modal>
      <Modal opened={shown === 'new'} onClose={close} title={t('requests.project.new.title')} size="lg">
        {shown === 'new' && <NewProjectForm requests={requests} onCancel={close} onDone={done} />}
      </Modal>
    </>
  )
}
