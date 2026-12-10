import { Anchor, Button, Card, Center, Container, Group, Image, Loader, SimpleGrid, Stack, Text, Title } from '@mantine/core'
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Link, useParams } from 'react-router'
import { api, ApiError } from '../../api/client'
import type { PayWay, ProjectStatus } from '../../api/projects'
import { useMe, useSite } from '../../api/public'
import { useMyData, type PublicItem } from '../../api/publicData'
import { BackLink } from '../../components/BackLink'
import { CollectedBar, PayWays, ProjectProgress, ProjectStatusBadge } from '../../components/ProjectParts'
import { rowProgress, useDays } from '../../lib/projects'
import { SiteHeader } from '../../components/SiteHeader'
import { VersionFooter } from '../../components/VersionFooter'
import { useLocalized } from '../../lib/localized'
import { formatMoney, toMinor } from '../../lib/money'
import { NotFoundPage } from '../NotFoundPage'
import { SitePageRoute } from '../SitePageRoute'

/** One row of projects.list as the site reads it: amounts in currency units, stages and ways to pay as JSON text. */
export interface PublicProject {
  id: number
  title: string
  summary: string
  description: string
  status: ProjectStatus
  scope: string
  cover?: string
  planned_start?: string
  planned_end?: string
  actual_end?: string
  /** The project collects money from residents; the money columns are empty otherwise (§4.3). */
  collection?: boolean
  expenses?: boolean
  /** 0–100: from the stages (stages_done of stages_total) or the team's percentage; empty: the status alone. */
  progress?: number | null
  stages_done?: number | null
  stages_total?: number | null
  currency: string
  target?: number | null
  collected?: number | null
  other_sources?: number | null
  contributed?: number | null
  counted?: number | null
  /** Spent on expenses while the project keeps them (expenses = true): the total only, never lines (§6). */
  spent?: number | null
  /** Collected − spent: only for a project that shows it to residents (allowed in the module's settings). */
  balance?: number | null
  stages: string
  pay_ways?: string | null
  page: string
}

interface PublicStage {
  title: string
  status: ProjectStatus
  target: number | null
  collected?: number | null
  contributed?: number | null
  spent?: number | null
}

const parse = <T,>(s: string | null | undefined, fallback: T): T => {
  try {
    return s ? (JSON.parse(s) as T) : fallback
  } catch {
    return fallback
  }
}

/**
 * projects.list as this visitor may read it: public items for anyone, residents items for signed-in residents
 * (§10). undefined while loading, null when the visitor may not read it.
 */
function useProjectsList(): { rows: PublicProject[] | null | undefined; signedIn: boolean } {
  const me = useMe()
  const signedIn = !!me.data
  const mine = useMyData(me.data?.id)
  const guest = useQuery({
    queryKey: ['publicData', 'projects.list'],
    queryFn: async () => {
      try {
        return await api<PublicItem>('/public/data/projects.list')
      } catch (err) {
        if (err instanceof ApiError && err.status === 404) return null
        throw err
      }
    },
    enabled: me.isSuccess && !signedIn,
    staleTime: 60_000,
  })
  if (me.isPending) return { rows: undefined, signedIn }
  const item = signedIn ? (mine.data ? (mine.data['projects.list'] ?? null) : mine.isError ? null : undefined)
    : guest.data !== undefined ? guest.data : guest.isError ? null : undefined
  if (item === undefined || item === null) return { rows: item, signedIn }
  return { rows: item.kind === 'table' ? (item.rows as unknown as PublicProject[]) : null, signedIn }
}

const finished = (s: ProjectStatus) => s === 'done' || s === 'cancelled'

function Frame({ children }: { children: React.ReactNode }) {
  const { t } = useTranslation()
  const site = useSite()
  const text = useLocalized()
  return (
    <>
      <SiteHeader title={text(site.data?.communityName) || t('home.title')} />
      <Container size="lg" py="xl">
        {children}
        <Center mt="xl"><VersionFooter /></Center>
      </Container>
    </>
  )
}

/** Why the list is not here: residents only (with a login link), or not shown at all. */
function Unavailable({ signedIn }: { signedIn: boolean }) {
  const { t } = useTranslation()
  if (signedIn) return <NotFoundPage />
  return (
    <Frame>
      <Card withBorder maw={560}>
        <Stack gap="sm">
          <Text>{t('projects.site.residentsOnly')}</Text>
          <Group><Button component={Link} to={`/login?next=${encodeURIComponent(location.pathname)}`}>{t('projects.site.login')}</Button></Group>
        </Stack>
      </Card>
    </Frame>
  )
}

function PageLink({ p, children }: { p: PublicProject; children: React.ReactNode }) {
  return p.page.startsWith('/') ? <Anchor component={Link} to={p.page} c="inherit" underline="never">{children}</Anchor>
    : <Anchor href={p.page} target="_blank" rel="noopener noreferrer" c="inherit" underline="never">{children}</Anchor>
}

/** Whether a row carries money: the project collects and something is there to show. */
const hasMoney = (p: PublicProject) => p.collection !== false && (!!p.target || (p.collected ?? 0) > 0)

function PublicCard({ p }: { p: PublicProject }) {
  const progress = rowProgress(p)
  return (
    <PageLink p={p}>
      <Card withBorder h="100%" data-testid={`public-project-${p.id}`}>
        {p.cover && <Card.Section mb="sm"><Image src={p.cover} h={160} alt="" fit="cover" /></Card.Section>}
        <Stack gap={6}>
          <Group justify="space-between" align="flex-start" wrap="nowrap" gap="sm">
            <Text fw={600} style={{ minWidth: 0 }}>{p.title}</Text>
            <ProjectStatusBadge status={p.status} />
          </Group>
          {p.summary && <Text size="sm" lineClamp={3}>{p.summary}</Text>}
          <Text size="xs" c="dimmed">{p.scope}</Text>
          {progress && <ProjectProgress progress={progress} size="sm" />}
          {hasMoney(p) && (
            <CollectedBar collected={toMinor(p.collected ?? 0)} target={p.target ? toMinor(p.target) : null} currency={p.currency} size="sm" />
          )}
        </Stack>
      </Card>
    </PageLink>
  )
}

function Group2({ title, rows }: { title: string; rows: PublicProject[] }) {
  if (rows.length === 0) return null
  return (
    <Stack gap="sm">
      <Title order={2} size="h3">{title}</Title>
      <SimpleGrid cols={{ base: 1, sm: 2, md: 3 }} spacing="md">
        {rows.map((p) => <PublicCard key={p.id} p={p} />)}
      </SimpleGrid>
    </Stack>
  )
}

/** /projects: the site's own page of that name, else our default list (§10). */
export function ProjectsSiteRoute() {
  const site = useSite()
  if (site.data?.pages?.includes('/projects')) return <SitePageRoute page="projects" />
  return <ProjectsList />
}

function ProjectsList() {
  const { t } = useTranslation()
  const { rows, signedIn } = useProjectsList()
  if (rows === null) return <Unavailable signedIn={signedIn} />
  return (
    <Frame>
      <Stack gap="xl">
        <Stack gap={4}>
          <Title order={1}>{t('projects.site.title')}</Title>
          <Text c="dimmed">{t('projects.site.subtitle')}</Text>
        </Stack>
        {rows === undefined ? <Loader /> : rows.length === 0 ? <Text c="dimmed">{t('projects.site.none')}</Text> : (
          <>
            <Group2 title={t('cabinet.projects.tabs.active')} rows={rows.filter((p) => !finished(p.status))} />
            <Group2 title={t('cabinet.projects.tabs.finished')} rows={rows.filter((p) => finished(p.status))} />
          </>
        )}
      </Stack>
    </Frame>
  )
}

/** /projects/<id>: one project from projects.list, only what the public may see (§6). */
export function PublicProjectPage() {
  const { t, i18n } = useTranslation()
  const { id } = useParams()
  const { rows, signedIn } = useProjectsList()
  const { range, day } = useDays()
  if (rows === null) return <Unavailable signedIn={signedIn} />
  if (rows === undefined) return <Frame><Loader /></Frame>
  const p = rows.find((r) => String(r.id) === id)
  if (!p) return <NotFoundPage />
  const stages = parse<PublicStage[]>(p.stages, [])
  const ways = parse<PayWay[]>(p.pay_ways, [])
  const progress = rowProgress(p)
  const money = p.collection !== false && p.collected !== null && p.collected !== undefined
  const spent = p.expenses && p.spent !== null && p.spent !== undefined ? toMinor(p.spent) : null
  const balance = money && spent !== null && p.balance !== null && p.balance !== undefined ? toMinor(p.balance) : null
  const planned = range(p.planned_start ?? '', p.planned_end ?? '')
  return (
    <Frame>
      <Stack gap="lg" maw={760}>
        <BackLink to="/projects">{t('projects.site.back')}</BackLink>
        <Stack gap="xs">
          <Group justify="space-between" align="flex-start" gap="sm">
            <Title order={1} style={{ minWidth: 0, flex: '1 1 240px' }}>{p.title}</Title>
            <ProjectStatusBadge status={p.status} />
          </Group>
          {p.summary && <Text size="lg">{p.summary}</Text>}
          <Text size="sm" c="dimmed">
            {[t('projects.forWhom', { scope: p.scope }), planned && t('projects.dates.planned', { dates: planned }),
              p.actual_end && t('projects.dates.finished', { date: day(p.actual_end) })].filter(Boolean).join(' · ')}
          </Text>
        </Stack>
        {p.cover && <Image src={p.cover} radius="md" mah={320} fit="cover" alt="" />}
        {p.description && <Text style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>{p.description}</Text>}
        {(progress || stages.length > 0) && (
          <Card withBorder data-testid="public-stages">
            <Stack gap="sm">
              <Text fw={600}>{t(stages.length > 0 ? 'projects.stages' : 'projects.work.title')}</Text>
              {progress && <ProjectProgress progress={progress} />}
              {stages.map((s, i) => (
                <Group key={i} justify="space-between" gap="sm" wrap="nowrap" align="flex-start">
                  <Stack gap={0} style={{ minWidth: 0 }}>
                    <Text>{i + 1}. {s.title}</Text>
                    {(money && (s.target || s.collected)) || (spent !== null && s.spent) ? (
                      <Text size="xs" c="dimmed">
                        {[money && (s.target || s.collected) ? t('projects.money.stageCollected', { amount: formatMoney(toMinor(s.collected ?? 0), p.currency, i18n.language) }) : '',
                          money && s.target ? t('projects.target', { amount: formatMoney(toMinor(s.target), p.currency, i18n.language) }) : '',
                          spent !== null && s.spent ? t('projects.expenses.stageSpent', { amount: formatMoney(toMinor(s.spent), p.currency, i18n.language) }) : '',
                        ].filter(Boolean).join(' · ')}
                      </Text>
                    ) : null}
                  </Stack>
                  <ProjectStatusBadge status={s.status} size="sm" />
                </Group>
              ))}
            </Stack>
          </Card>
        )}
        {money && (
          <Card withBorder data-testid="public-money">
            <Stack gap="sm">
              <Text fw={600}>{t('projects.money.title')}</Text>
              <CollectedBar collected={toMinor(p.collected ?? 0)} target={p.target ? toMinor(p.target) : null} currency={p.currency} />
              {p.other_sources ? (
                <Text size="sm" c="dimmed">{t('projects.money.ofWhichOther', { amount: formatMoney(toMinor(p.other_sources), p.currency, i18n.language) })}</Text>
              ) : null}
              {p.counted ? (
                <Text size="sm" c="dimmed" data-testid="public-contributed">
                  {t('projects.money.contributed', { contributed: p.contributed ?? 0, counted: p.counted })}
                </Text>
              ) : null}
              {spent !== null && (
                <Text size="sm" data-testid="public-spent">
                  {t('projects.expenses.spent', { amount: formatMoney(spent, p.currency, i18n.language) })}
                  {balance !== null && (
                    <Text span c={balance < 0 ? 'red' : 'dimmed'} size="sm" data-testid="public-balance">
                      {' · '}{t('projects.expenses.balance', { amount: formatMoney(balance, p.currency, i18n.language) })}
                    </Text>
                  )}
                </Text>
              )}
            </Stack>
          </Card>
        )}
        {!money && spent !== null && (
          <Card withBorder data-testid="public-expenses">
            <Stack gap="sm">
              <Text fw={600}>{t('projects.expenses.title')}</Text>
              <Text size="sm" data-testid="public-spent">{t('projects.expenses.spent', { amount: formatMoney(spent, p.currency, i18n.language) })}</Text>
            </Stack>
          </Card>
        )}
        {ways.length > 0 && (
          <Card withBorder>
            <Stack gap="sm">
              <Text fw={600}>{t('projects.howToPay')}</Text>
              <PayWays ways={ways} />
            </Stack>
          </Card>
        )}
        {signedIn && <Anchor component={Link} to={`/my/projects/${p.id}`}>{t('projects.site.openInCabinet')}</Anchor>}
      </Stack>
    </Frame>
  )
}
