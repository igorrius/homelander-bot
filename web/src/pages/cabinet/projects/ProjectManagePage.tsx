import { Alert, Group, Skeleton, Stack, Text, Title } from '@mantine/core'
import { useTranslation } from 'react-i18next'
import { Navigate, useParams } from 'react-router'
import { ApiError } from '../../../api/client'
import { isFinished, useProject, type Project } from '../../../api/projects'
import { BackLink } from '../../../components/BackLink'
import { ProjectManageBlocks } from '../../../components/projects/ProjectManage'
import { ProjectStatusBadge } from '../../../components/ProjectParts'
import { errorText } from '../../../lib/errors'
import { NotFoundPage } from '../../NotFoundPage'

function Loaded({ p }: { p: Project }) {
  const { t } = useTranslation()
  if (!p.can.manage) return <Navigate to={`/my/projects/${p.id}`} replace />
  const locked = isFinished(p.status) && !p.can.admin
  return (
    <Stack gap="lg">
      <Stack gap={4}>
        <Group justify="space-between" align="flex-start" gap="sm">
          <Title order={1} size="h2" style={{ minWidth: 0, flex: '1 1 240px' }}>{p.title}</Title>
          <ProjectStatusBadge status={p.status} />
        </Group>
        <Text size="sm" c="dimmed">{t(p.published ? 'manage.subtitlePublished' : 'manage.subtitle')}</Text>
      </Stack>
      {locked && <Alert color="gray">{t('manage.locked')}</Alert>}
      <ProjectManageBlocks p={p} />
    </Stack>
  )
}

/** Running a project from the cabinet: the parts the person's ticks allow (§8). Admins manage in the admin panel. */
export function ProjectManagePage() {
  const { t } = useTranslation()
  const { id } = useParams()
  const project = useProject(Number(id))
  if (project.error instanceof ApiError && project.error.status === 404) return <NotFoundPage />
  return (
    <Stack>
      <BackLink to={`/my/projects/${id}`}>{t('manage.back')}</BackLink>
      {project.isPending ? <Skeleton h={300} radius="md" /> : project.isError ? <Alert color="red">{errorText(t, project.error)}</Alert>
        : <Loaded p={project.data} />}
    </Stack>
  )
}
