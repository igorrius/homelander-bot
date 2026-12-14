import { Alert, Anchor, Badge, Button, Card, Divider, Group, Loader, Modal, Pagination, Stack, Tabs, Text, Textarea, TextInput } from '@mantine/core'
import { IconHammer, IconPlus, IconSettings } from '@tabler/icons-react'
import { Fragment, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { useModuleEnabled } from '../../../api/modules'
import { pageSize, ProjectsPlaceContext, useAdminProjects, useCreateProject, useQueue, type AdminTab, type Project } from '../../../api/projects'
import { EmptyState } from '../../../components/EmptyState'
import { QueueList } from '../../../components/projects/ContributionsBlock'
import { PageHeader } from '../../../components/PageHeader'
import { ProjectStatusBadge } from '../../../components/ProjectParts'
import { errorText, useApiErrors } from '../../../lib/errors'
import { formatDateTime } from '../../../lib/format'
import { progressText } from '../../../lib/projects'
import { ModuleGate } from '../ModuleOff'
import { useCan } from '../../../lib/permissions'

const projectAdminPath = (id: number) => `/admin/modules/projects/${id}`

function NewProjectModal({ onClose }: { onClose(): void }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const create = useCreateProject()
  const [title, setTitle] = useState('')
  const [summary, setSummary] = useState('')
  const { message, fields } = useApiErrors(create.error)
  return (
    <Modal opened onClose={onClose} title={t('admin.projects.new')} centered>
      <Stack gap="sm">
        <TextInput label={t('manage.about.name')} value={title} onChange={(e) => setTitle(e.currentTarget.value)} required maxLength={120}
          error={fields.title} data-autofocus />
        <Textarea label={t('manage.about.summary')} description={t('manage.about.summaryHint')} value={summary} autosize minRows={2} maxLength={300}
          onChange={(e) => setSummary(e.currentTarget.value)} error={fields.summary} />
        <Text size="sm" c="dimmed">{t('admin.projects.newHint')}</Text>
        {message && <Alert color="red">{message}</Alert>}
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
          <Button loading={create.isPending} disabled={title.trim() === ''}
            onClick={() => create.mutate({ title, summary }, { onSuccess: (p) => navigate(projectAdminPath(p.id)) })}>
            {t('admin.projects.create')}
          </Button>
        </Group>
      </Stack>
    </Modal>
  )
}

function ProjectRow({ project: p }: { project: Project }) {
  const { t, i18n } = useTranslation()
  return (
    <Group justify="space-between" align="flex-start" gap="sm" p="md" data-testid={`admin-project-${p.id}`}>
      <Stack gap={4} style={{ flex: '1 1 260px', minWidth: 0 }}>
        <Anchor component={Link} to={projectAdminPath(p.id)} fw={500} c="inherit" lineClamp={2}>{p.title}</Anchor>
        <Text size="xs" c="dimmed">
          {[p.scopeText, p.progress ? progressText(t, p.progress) : '', t('admin.projects.teamCount', { count: p.team.length }),
            t('admin.projects.updated', { date: formatDateTime(p.updatedAt, i18n.language) })].filter(Boolean).join(' · ')}
        </Text>
      </Stack>
      <Group gap={6} justify="flex-end">
        {!p.published && <Badge variant="outline" color="gray">{t('projects.draft')}</Badge>}
        <ProjectStatusBadge status={p.status} />
      </Group>
    </Group>
  )
}

function ProjectList({ tab }: { tab: AdminTab }) {
  const { t } = useTranslation()
  const [params, setParams] = useSearchParams()
  const page = Number(params.get('page')) || 1
  const list = useAdminProjects(tab, page)
  if (list.isPending) return <Loader />
  if (list.isError) return <Alert color="red">{errorText(t, list.error)}</Alert>
  if (list.data.items.length === 0) {
    return (
      <Card withBorder>
        <EmptyState icon={IconHammer} title={t(`admin.projects.empty.${tab}`)} hint={tab === 'drafts' ? t('admin.projects.emptyHint') : undefined} />
      </Card>
    )
  }
  return (
    <Stack>
      <Card withBorder p={0}>
        {list.data.items.map((p, i) => (
          <Fragment key={p.id}>
            {i > 0 && <Divider />}
            <ProjectRow project={p} />
          </Fragment>
        ))}
      </Card>
      {list.data.total > pageSize && (
        <Pagination total={Math.ceil(list.data.total / pageSize)} value={page}
          onChange={(n) => setParams((prev) => {
            const next = new URLSearchParams(prev)
            next.set('page', String(n))
            return next
          })} />
      )}
    </Stack>
  )
}

const tabs: AdminTab[] = ['active', 'drafts', 'finished']
type Tab = AdminTab | 'queue'

/** The To confirm tab's title, with how many wait. */
function QueueTab() {
  const { t } = useTranslation()
  const queue = useQueue()
  const waiting = queue.data?.items.length ?? 0
  return <>{t('admin.projects.tabs.queue')}{waiting > 0 ? ` · ${waiting}` : ''}</>
}

function Page() {
  const { t } = useTranslation()
  const [params, setParams] = useSearchParams()
  const [creating, setCreating] = useState(false)
  const raw = params.get('tab')
  const tab: Tab = raw === 'queue' || tabs.includes(raw as AdminTab) ? (raw as Tab) : 'active'
  const on = useModuleEnabled('projects') === true
  const maySettings = useCan('projects.manage')
  return (
    <Stack>
      <PageHeader icon={IconHammer} title={t('admin.projects.title')} description={t('admin.projects.description')}
        actions={on && (
          <>
            {maySettings && (
              <Button component={Link} to="/admin/modules/projects/settings" variant="default" leftSection={<IconSettings size={16} />}>
                {t('admin.projects.settings')}
              </Button>
            )}
            <Button leftSection={<IconPlus size={16} />} onClick={() => setCreating(true)}>{t('admin.projects.new')}</Button>
          </>
        )} />
      <ModuleGate code="projects">
        <Tabs value={tab} onChange={(v) => setParams({ tab: v ?? 'active' }, { replace: true })} keepMounted={false}>
          <Tabs.List mb="lg">
            {tabs.map((x) => <Tabs.Tab key={x} value={x}>{t(`admin.projects.tabs.${x}`)}</Tabs.Tab>)}
            <Tabs.Tab value="queue" data-testid="admin-tab-queue"><QueueTab /></Tabs.Tab>
          </Tabs.List>
          {tabs.map((x) => (
            <Tabs.Panel key={x} value={x}><ProjectList tab={x} /></Tabs.Panel>
          ))}
          <Tabs.Panel value="queue"><QueueList /></Tabs.Panel>
        </Tabs>
      </ModuleGate>
      {creating && <NewProjectModal onClose={() => setCreating(false)} />}
    </Stack>
  )
}

/**
 * The projects module's admin page: projects by tab, the admins' To confirm (projects without an active Money
 * member), New project and the settings.
 */
export function ProjectsAdminPage() {
  return (
    <ProjectsPlaceContext.Provider value="admin">
      <Page />
    </ProjectsPlaceContext.Provider>
  )
}
