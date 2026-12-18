import { ActionIcon, Alert, Badge, Button, Card, Checkbox, Group, Loader, Menu, Modal, Select, Stack, Tabs, Text, Textarea, Title } from '@mantine/core'
import { useDebouncedValue } from '@mantine/hooks'
import { IconChevronDown, IconEye, IconRefresh, IconSend, IconTrash, IconX } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router'
import { useUsers } from '../../../api/admin'
import { ApiError } from '../../../api/client'
import { isFinished, ProjectsPlaceContext, useAdminProject, useProjectAdminAction, useSetTeam, type Project, type ProjectPerms } from '../../../api/projects'
import { BackLink } from '../../../components/BackLink'
import { ConfirmButton } from '../../../components/ConfirmButton'
import { PageHeader } from '../../../components/PageHeader'
import { ProjectManageBlocks } from '../../../components/projects/ProjectManage'
import { ProjectReportPanel } from '../../../components/projects/ProjectReport'
import { ProjectUpdates } from '../../../components/projects/ProjectUpdates'
import { LinkedRequestsCard } from '../../../components/projects/LinkedRequests'
import { ProjectProgress, ProjectStatusBadge } from '../../../components/ProjectParts'
import { errorText, useApiErrors } from '../../../lib/errors'
import { fullName, maskPhone } from '../../../lib/format'
import { NotFoundPage } from '../../NotFoundPage'
import { ModuleGate } from '../ModuleOff'
import { useCan } from '../../../lib/permissions'

type Member = ProjectPerms & { userId: number; name: string }
const perms = ['money', 'work', 'manage'] as const

/** The team: people with their ticks, an active user picker and Save (§8). */
function TeamCard({ p }: { p: Project }) {
  const { t } = useTranslation()
  const save = useSetTeam(p.id)
  const [members, setMembers] = useState<Member[]>(() => p.team.filter((m) => m.userId).map((m) => ({ ...m, userId: m.userId! })))
  const [q, setQ] = useState('')
  const [debounced] = useDebouncedValue(q, 250)
  const users = useUsers({ status: 'active', q: debounced || undefined, pageSize: 20 })
  const { message, fields } = useApiErrors(save.error)
  const offered = (users.data?.items ?? []).filter((u) => !members.some((m) => m.userId === u.id))
    .map((u) => ({ value: String(u.id), label: `${fullName(u)} · ${maskPhone(u.phone)}` }))
  const set = (id: number, k: (typeof perms)[number], v: boolean) => {
    save.reset()
    setMembers(members.map((m) => (m.userId === id ? { ...m, [k]: v } : m)))
  }
  const empty = members.some((m) => !m.money && !m.work && !m.manage)
  return (
    <Card withBorder data-testid="project-team-editor">
      <Stack gap="sm">
        <Stack gap={2}>
          <Title order={3} size="h4">{t('admin.projects.team.title')}</Title>
          <Text size="sm" c="dimmed">{t('admin.projects.team.hint')}</Text>
        </Stack>
        {members.length === 0 ? <Text size="sm" c="dimmed">{t('admin.projects.team.none')}</Text> : (
          <Stack gap={0}>
            {members.map((m, i) => (
              <Group key={m.userId} justify="space-between" gap="xs" py="xs" data-testid={`member-${m.userId}`}
                style={i > 0 ? { borderTop: '1px solid var(--mantine-color-default-border)' } : undefined}>
                <Text size="sm" fw={500} style={{ flex: '1 1 160px', minWidth: 0 }}>{m.name}</Text>
                <Group gap="xs" wrap="nowrap" align="flex-start" style={{ minWidth: 0 }}>
                  <Group gap="sm" wrap="wrap" style={{ minWidth: 0 }}>
                    {perms.map((k) => (
                      <Checkbox key={k} size="sm" label={t(`projects.perm.${k}`)} aria-label={`${m.name}: ${t(`projects.perm.${k}`)}`} checked={m[k]}
                        onChange={(e) => set(m.userId, k, e.currentTarget.checked)} />
                    ))}
                  </Group>
                  <ActionIcon variant="subtle" color="red" aria-label={t('admin.projects.team.remove', { name: m.name })}
                    onClick={() => setMembers(members.filter((x) => x.userId !== m.userId))}>
                    <IconX size={16} />
                  </ActionIcon>
                </Group>
              </Group>
            ))}
          </Stack>
        )}
        <Text size="xs" c="dimmed">{t('admin.projects.team.perms')}</Text>
        <Select label={t('admin.projects.team.add')} placeholder={t('admin.projects.team.search')} searchable data={offered} value={null}
          searchValue={q} onSearchChange={setQ} filter={({ options }) => options} nothingFoundMessage={t('admin.projects.team.nobody')} maw={420}
          onChange={(v) => {
            const u = users.data?.items.find((x) => String(x.id) === v)
            if (u) setMembers([...members, { userId: u.id, name: fullName(u), money: false, work: false, manage: true }])
            setQ('')
          }} />
        {(message || fields.members) && <Alert color="red">{message ?? fields.members}</Alert>}
        {empty && <Text size="sm" c="orange">{t('admin.projects.team.needTick')}</Text>}
        <Group justify="flex-end" gap="sm">
          {save.isSuccess && !save.isPending && <Text size="sm" c="teal">{t('common.saved')}</Text>}
          <Button loading={save.isPending} disabled={empty} onClick={() => save.mutate(members.map(({ userId, money, work, manage }) => ({ userId, money, work, manage })))}>
            {t('admin.projects.team.save')}
          </Button>
        </Group>
      </Stack>
    </Card>
  )
}

function DeleteModal({ p, onClose }: { p: Project; onClose(): void }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const act = useProjectAdminAction(p.id)
  const [reason, setReason] = useState('')
  const { message, fields } = useApiErrors(act.error)
  return (
    <Modal opened onClose={onClose} title={t('admin.projects.delete')} centered>
      <Stack gap="sm">
        <Text size="sm">{t(p.published ? 'admin.projects.deletePublished' : 'admin.projects.deleteDraft', { title: p.title })}</Text>
        {p.published && (
          <Textarea label={t('admin.projects.deleteReason')} value={reason} onChange={(e) => setReason(e.currentTarget.value)} required
            autosize minRows={2} maxLength={500} error={fields.reason} data-autofocus />
        )}
        {message && <Alert color="red">{message}</Alert>}
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
          <Button color="red" loading={act.isPending} disabled={p.published && reason.trim() === ''}
            onClick={() => act.mutate({ action: 'delete', reason }, { onSuccess: () => navigate('/admin/modules/projects') })}>
            {t('admin.projects.delete')}
          </Button>
        </Group>
      </Stack>
    </Modal>
  )
}

/** The admin's own card: who it is for, the progress, and publish / reopen / delete. */
function AdminCard({ p }: { p: Project }) {
  const { t } = useTranslation()
  const act = useProjectAdminAction(p.id)
  const [deleting, setDeleting] = useState(false)
  const mayDelete = useCan('projects.manage') // POST /admin/projects/{id}/delete
  return (
    <Card withBorder data-testid="project-admin-card">
      <Stack gap="sm">
        <Text size="sm">
          {[t('projects.forWhom', { scope: p.scopeText }), p.counted !== null ? t('projects.counted', { count: p.counted }) : ''].filter(Boolean).join(' · ')}
        </Text>
        {p.progress && <ProjectProgress progress={p.progress} size="sm" />}
        <Text size="sm" c="dimmed">{t('admin.projects.adminHint')}</Text>
        <Group gap="sm">
          {!p.published && (
            <ConfirmButton leftSection={<IconSend size={16} />} loading={act.isPending} message={t('admin.projects.publishConfirm')}
              onConfirm={() => act.mutate({ action: 'publish' })}>
              {t('admin.projects.publish')}
            </ConfirmButton>
          )}
          {isFinished(p.status) && (
            <Menu position="bottom-start">
              <Menu.Target>
                <Button variant="light" leftSection={<IconRefresh size={16} />} rightSection={<IconChevronDown size={14} />} loading={act.isPending}>
                  {t('admin.projects.reopen')}
                </Button>
              </Menu.Target>
              <Menu.Dropdown>
                {(['idea', 'preparation', 'execution'] as const).map((s) => (
                  <Menu.Item key={s} onClick={() => act.mutate({ action: 'reopen', status: s })}>{t('admin.projects.reopenAs', { status: t(`projects.status.${s}`) })}</Menu.Item>
                ))}
              </Menu.Dropdown>
            </Menu>
          )}
          {p.published && (
            <Button component={Link} to={`/my/projects/${p.id}`} variant="default" leftSection={<IconEye size={16} />}>{t('admin.projects.view')}</Button>
          )}
          {mayDelete && <Button variant="subtle" color="red" leftSection={<IconTrash size={16} />} onClick={() => setDeleting(true)}>{t('admin.projects.delete')}</Button>}
        </Group>
        {act.error && <Alert color="red">{errorText(t, act.error)}</Alert>}
      </Stack>
      {deleting && <DeleteModal p={p} onClose={() => setDeleting(false)} />}
    </Card>
  )
}

function Loaded({ p }: { p: Project }) {
  const { t } = useTranslation()
  const [params, setParams] = useSearchParams()
  const tab = params.get('tab') === 'report' && p.report ? 'report' : 'overview'
  const overview = (
    <Stack gap="lg">
      <AdminCard p={p} />
      <ProjectManageBlocks p={p} />
      <LinkedRequestsCard p={p} />
      <ProjectUpdates p={p} />
      <TeamCard p={p} />
    </Stack>
  )
  return (
    <Stack gap="lg">
      <PageHeader title={p.title} description={p.summary || undefined}
        actions={<Group gap={6}>{!p.published && <Badge variant="outline" color="gray">{t('projects.draft')}</Badge>}<ProjectStatusBadge status={p.status} /></Group>} />
      {p.report ? (
        <Tabs value={tab} onChange={(v) => setParams(v === 'report' ? { tab: 'report' } : {}, { replace: true })} keepMounted={false}>
          <Tabs.List mb="lg">
            <Tabs.Tab value="overview">{t('admin.projects.pageTabs.overview')}</Tabs.Tab>
            <Tabs.Tab value="report" data-testid="project-tab-report">{t('admin.projects.pageTabs.report')}</Tabs.Tab>
          </Tabs.List>
          <Tabs.Panel value="overview">{overview}</Tabs.Panel>
          <Tabs.Panel value="report"><ProjectReportPanel p={p} /></Tabs.Panel>
        </Tabs>
      ) : overview}
    </Stack>
  )
}

/**
 * One project for admins: everything about it, whether or not they are in its team (owner, 2026-12-03) — the
 * cabinet's management blocks through the admin API, plus publish, reopen, delete and the team.
 */
export function ProjectAdminPage() {
  const { t } = useTranslation()
  const { id } = useParams()
  const project = useAdminProject(Number(id))
  if (project.error instanceof ApiError && project.error.status === 404 && project.error.code === 'not_found') return <NotFoundPage />
  return (
    <ProjectsPlaceContext.Provider value="admin">
      <Stack>
        <BackLink to="/admin/modules/projects">{t('admin.projects.back')}</BackLink>
        <ModuleGate code="projects">
          {project.isPending ? <Loader /> : project.isError ? <Alert color="red">{errorText(t, project.error)}</Alert> : <Loaded p={project.data} />}
        </ModuleGate>
      </Stack>
    </ProjectsPlaceContext.Provider>
  )
}
