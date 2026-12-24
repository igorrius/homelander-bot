import { Alert, Anchor, Badge, Button, Card, Group, Image, Skeleton, Stack, Text, Title } from '@mantine/core'
import { IconExternalLink, IconSettings } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { Link, useParams } from 'react-router'
import { ApiError } from '../../../api/client'
import { useProject, type Project } from '../../../api/projects'
import { BackLink } from '../../../components/BackLink'
import { PayWays, ProjectProgress, ProjectStatusBadge, StageList } from '../../../components/ProjectParts'
import { permWords, useDays } from '../../../lib/projects'
import { errorText } from '../../../lib/errors'
import { NotFoundPage } from '../../NotFoundPage'
import { CollectionCard, Contributors, ExpensesCard } from './ProjectMoney'
import { EstimateCard } from '../../../components/projects/EstimateBlock'
import { FinishHint } from '../../../components/projects/FinishHint'
import { ProjectReportButton } from '../../../components/projects/ProjectReport'
import { ProjectUpdates } from '../../../components/projects/ProjectUpdates'

/** A card with a small heading. */
export function Section({ title, children, testId }: { title: string; children: React.ReactNode; testId?: string }) {
  return (
    <Card withBorder data-testid={testId}>
      <Stack gap="sm">
        <Text fw={600}>{title}</Text>
        {children}
      </Stack>
    </Card>
  )
}

/**
 * What residents see of a project (§6): what is being done, then how far it is, then the money if the project
 * collects any (§4.3); the team's names with their part, never more.
 */
function Loaded({ project: p }: { project: Project }) {
  const { t } = useTranslation()
  const { range, day } = useDays()
  const planned = range(p.plannedStart, p.plannedEnd)
  return (
    <Stack gap="lg">
      <Stack gap="xs">
        <Group justify="space-between" align="flex-start" gap="sm">
          <Title order={1} size="h2" style={{ minWidth: 0, flex: '1 1 240px' }}>{p.title}</Title>
          <Group gap={6}>
            {!p.published && <Badge variant="outline" color="gray">{t('projects.draft')}</Badge>}
            <ProjectStatusBadge status={p.status} />
          </Group>
        </Group>
        {p.summary && <Text>{p.summary}</Text>}
        <Text size="sm" c="dimmed">
          {[t('projects.forWhom', { scope: p.scopeText }), planned && t('projects.dates.planned', { dates: planned }),
            p.actualEnd && t('projects.dates.finished', { date: day(p.actualEnd) }),
            (p.requests?.count ?? 0) > 0 && t('projects.requests.count', { count: p.requests?.count })].filter(Boolean).join(' · ')}
        </Text>
        {(p.can.manage || p.report) && (
          <Group align="flex-start">
            {p.can.manage && (
              <Button component={Link} to={`/my/projects/${p.id}/manage`} variant="light" leftSection={<IconSettings size={16} />} data-testid="manage">
                {t('cabinet.projects.manage')}
              </Button>
            )}
            <ProjectReportButton p={p} />
          </Group>
        )}
      </Stack>
      <FinishHint p={p} />
      {p.coverUrl && <Image src={p.coverUrl} radius="md" mah={280} fit="cover" alt="" />}
      {p.description && (
        <Section title={t('projects.about')}>
          <Text style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>{p.description}</Text>
        </Section>
      )}
      {(p.progress || p.stages.length > 0) && (
        <Section title={t(p.stages.length > 0 ? 'projects.stages' : 'projects.work.title')} testId="project-progress">
          {p.progress && <ProjectProgress progress={p.progress} />}
          {p.stages.length > 0 && <StageList stages={p.stages} currency={p.currency} />}
        </Section>
      )}
      <CollectionCard p={p} />
      <EstimateCard p={p} />
      <ExpensesCard p={p} />
      {p.payWays.length > 0 && (
        <Section title={t('projects.howToPay')} testId="project-pay">
          <PayWays ways={p.payWays} />
        </Section>
      )}
      {p.contributors && (
        <Section title={t('projects.money.contributors')} testId="project-contributors">
          <Text size="sm" c="dimmed">{t(p.showContributors ? 'projects.money.contributorsHint' : 'projects.money.contributorsTeam')}</Text>
          <Contributors premises={p.contributors} canBeListed={p.showContributors && p.mine.length > 0} />
        </Section>
      )}
      <ProjectUpdates p={p} />
      {p.polls.length > 0 && (
        <Section title={t('projects.polls')}>
          <Stack gap={4}>
            {p.polls.map((poll) => <Anchor key={poll.id} component={Link} to={`/my/polls/${poll.id}`}>{poll.question}</Anchor>)}
          </Stack>
        </Section>
      )}
      {p.team.length > 0 && (
        <Section title={t('projects.team')} testId="project-team">
          <Stack gap={4}>
            {p.team.map((m, i) => (
              <Text key={i} size="sm">{m.name || <Text span c="dimmed" size="sm" fs="italic">{t('projects.teamHidden')}</Text>} <Text span c="dimmed" size="sm">· {permWords(t, m)}</Text></Text>
            ))}
          </Stack>
        </Section>
      )}
      {p.sitePage && (
        <Anchor href={p.sitePage} target={p.sitePage.startsWith('/') ? undefined : '_blank'} rel="noopener noreferrer">
          <Group gap={4}><IconExternalLink size={16} />{t('projects.sitePage')}</Group>
        </Anchor>
      )}
    </Stack>
  )
}

/** One project in the cabinet: read-only, with Manage for the team. */
export function ProjectPage() {
  const { t } = useTranslation()
  const { id } = useParams()
  const project = useProject(Number(id))
  if (project.error instanceof ApiError && project.error.status === 404) return <NotFoundPage />
  return (
    <Stack>
      <BackLink to="/my/projects">{t('cabinet.projects.back')}</BackLink>
      {project.isPending ? <Skeleton h={200} radius="md" /> : project.isError ? <Alert color="red">{errorText(t, project.error)}</Alert> : <Loaded project={project.data} />}
    </Stack>
  )
}
