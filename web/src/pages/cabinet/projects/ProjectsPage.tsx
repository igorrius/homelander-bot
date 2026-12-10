import { Alert, Badge, Card, Group, Image, Pagination, Skeleton, Stack, Tabs, Text, Title, UnstyledButton } from '@mantine/core'
import { IconHammer } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'
import { ApiError } from '../../../api/client'
import { useMe } from '../../../api/public'
import { pageSize, useProjects, useQueue, type CabinetTab, type Project } from '../../../api/projects'
import { EmptyState } from '../../../components/EmptyState'
import { CollectedBar, ProjectProgress, ProjectStatusBadge } from '../../../components/ProjectParts'
import { errorText } from '../../../lib/errors'
import { permWords } from '../../../lib/projects'
import { isStaff } from '../../../lib/roles'
import { NotFoundPage } from '../../NotFoundPage'
import { QueueList } from '../../../components/projects/ContributionsBlock'

/** One project in a list: cover, title, status, summary, who it is for, progress and — when it collects — the money. */
export function ProjectCard({ project: p, mine }: { project: Project; mine?: boolean }) {
  const { t } = useTranslation()
  const to = mine && p.can.manage ? `/my/projects/${p.id}/manage` : `/my/projects/${p.id}`
  const perms = permWords(t, p.myPerms)
  return (
    <UnstyledButton component={Link} to={to} data-testid={`project-${p.id}`}>
      <Card withBorder padding="md">
        {p.coverUrl && (
          <Card.Section mb="sm">
            <Image src={p.coverUrl} h={120} alt="" fit="cover" />
          </Card.Section>
        )}
        <Stack gap={6}>
          <Group justify="space-between" align="flex-start" wrap="nowrap" gap="sm">
            <Text fw={600} style={{ minWidth: 0 }}>{p.title}</Text>
            <Group gap={4} wrap="nowrap" style={{ flex: 'none' }}>
              {!p.published && <Badge variant="outline" color="gray">{t('projects.draft')}</Badge>}
              <ProjectStatusBadge status={p.status} />
            </Group>
          </Group>
          {p.summary && <Text size="sm" lineClamp={2}>{p.summary}</Text>}
          <Text size="xs" c="dimmed">{p.scopeText}{mine && perms ? ` · ${t('projects.yourPart', { perms })}` : ''}</Text>
          {p.progress && <ProjectProgress progress={p.progress} size="sm" />}
          {p.totals && (p.totals.target || p.totals.collected > 0) && (
            <CollectedBar collected={p.totals.collected} target={p.totals.target} currency={p.currency} size="sm" />
          )}
        </Stack>
      </Card>
    </UnstyledButton>
  )
}

function List({ tab }: { tab: CabinetTab }) {
  const { t } = useTranslation()
  const [page, setPage] = useState(1)
  const list = useProjects(tab, page)
  if (list.error instanceof ApiError && list.error.status === 404) return <NotFoundPage />
  if (list.isPending) return <Skeleton h={120} radius="md" />
  if (list.isError) return <Alert color="red">{errorText(t, list.error)}</Alert>
  if (list.data.items.length === 0) {
    return (
      <Card>
        <EmptyState icon={IconHammer} title={t(`cabinet.projects.empty.${tab}`)} />
      </Card>
    )
  }
  return (
    <Stack>
      {list.data.items.map((p) => <ProjectCard key={p.id} project={p} mine={tab === 'mine'} />)}
      {tab !== 'mine' && list.data.total > pageSize && (
        <Pagination total={Math.ceil(list.data.total / pageSize)} value={page} onChange={setPage} style={{ alignSelf: 'center' }} />
      )}
    </Stack>
  )
}

/** The community's projects: active and finished, and the ones the person runs. */
export function ProjectsPage() {
  const { t } = useTranslation()
  const me = useMe()
  const [params, setParams] = useSearchParams()
  // "My projects" shows once the answer says the person manages one.
  const mine = useProjects('mine')
  const managesAny = mine.data?.managesAny === true
  // "To confirm" shows for whoever has the Money tick in a running project; admins confirm in the admin panel.
  const queue = useQueue()
  const canConfirm = queue.data?.canConfirm === true
  const waiting = queue.data?.items.length ?? 0
  // A team member who is neither a resident nor an admin sees only the projects of their teams (an admin counts as a
  // resident here: they manage in the admin panel).
  const onlyMine = me.data ? !me.data.isResident && !isStaff(me.data) : false
  const raw = params.get('tab')
  const tab: CabinetTab | 'queue' = raw === 'finished' || (raw === 'mine' && managesAny) || (raw === 'queue' && canConfirm) ? raw : 'active'
  return (
    <Stack gap="lg">
      <Stack gap={2}>
        <Title order={1} size="h2">{t(onlyMine ? 'cabinet.projects.tabs.mine' : 'cabinet.projects.title')}</Title>
        <Text c="dimmed">{t('cabinet.projects.subtitle')}</Text>
      </Stack>
      {(raw === 'mine' && mine.isPending) || (raw === 'queue' && queue.isPending) ? <Skeleton h={120} radius="md" /> : onlyMine ? (
        canConfirm ? (
          <Tabs value={tab === 'queue' ? 'queue' : 'mine'} onChange={(v) => setParams({ tab: v ?? 'mine' }, { replace: true })} keepMounted={false}>
            <Tabs.List mb="md">
              <Tabs.Tab value="mine">{t('cabinet.projects.tabs.mine')}</Tabs.Tab>
              <Tabs.Tab value="queue" data-testid="tab-queue">{t('cabinet.projects.tabs.queue')}{waiting > 0 ? ` · ${waiting}` : ''}</Tabs.Tab>
            </Tabs.List>
            <Tabs.Panel value="mine"><List tab="mine" /></Tabs.Panel>
            <Tabs.Panel value="queue"><QueueList /></Tabs.Panel>
          </Tabs>
        ) : <List tab="mine" />
      ) : (
        <Tabs value={tab} onChange={(v) => setParams({ tab: v ?? 'active' }, { replace: true })} keepMounted={false}>
          <Tabs.List mb="md">
            <Tabs.Tab value="active">{t('cabinet.projects.tabs.active')}</Tabs.Tab>
            <Tabs.Tab value="finished">{t('cabinet.projects.tabs.finished')}</Tabs.Tab>
            {managesAny && <Tabs.Tab value="mine" data-testid="tab-mine">{t('cabinet.projects.tabs.mine')}</Tabs.Tab>}
            {canConfirm && <Tabs.Tab value="queue" data-testid="tab-queue">{t('cabinet.projects.tabs.queue')}{waiting > 0 ? ` · ${waiting}` : ''}</Tabs.Tab>}
          </Tabs.List>
          <Tabs.Panel value="active"><List tab="active" /></Tabs.Panel>
          <Tabs.Panel value="finished"><List tab="finished" /></Tabs.Panel>
          {managesAny && <Tabs.Panel value="mine"><List tab="mine" /></Tabs.Panel>}
          {canConfirm && <Tabs.Panel value="queue"><QueueList /></Tabs.Panel>}
        </Tabs>
      )}
    </Stack>
  )
}
