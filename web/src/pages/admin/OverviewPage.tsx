import { Alert, Anchor, Badge, Card, Group, List, Loader, Progress, SimpleGrid, Stack, Text, ThemeIcon, Title, UnstyledButton } from '@mantine/core'
import {
  IconBell,
  IconBuildingCommunity,
  IconCircleCheck,
  IconCircleDashed,
  IconEraser,
  IconFileCertificate,
  IconFileText,
  IconGavel,
  IconHammer,
  IconHourglass,
  IconInbox,
  IconLayoutDashboard,
  IconMessages,
  IconPlugConnectedX,
  IconRobot,
  IconShieldLock,
  IconUserCheck,
  IconWorld,
  type Icon,
} from '@tabler/icons-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useAdminCommunity, useEraseRequests, useHouses, useStatuses, useSummary, useUsers } from '../../api/admin'
import { useModuleEnabled } from '../../api/modules'
import { usePolls } from '../../api/polls'
import { useQuestionnaires } from '../../api/questionnaires'
import { useBackup } from '../../api/backup'
import { useConsentRenewals, useConsentsEnded, useRemindRenewals } from '../../api/privacy'
import { notifications } from '@mantine/notifications'
import { ConfirmButton } from '../../components/ConfirmButton'
import { useMe, useSite } from '../../api/public'
import { InviteLink } from '../../components/InviteLink'
import { OverviewModuleCards } from '../../components/modulePage/RecordSections'
import { PageHeader } from '../../components/PageHeader'
import { errorText, fieldErrors } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'
import { ApplicationList } from './ApplicationList'
import { CommunityLife } from './CommunityLife'
import { pollsPath, questionnairesPath } from './QuestionnairesAdminPage'
import { helpUrl } from '../../lib/help'
import { can, canOpen } from '../../lib/permissions'
import { PageLink } from '../../components/PageLink'

const latestCount = 5

/** A card that opens its page, or a plain card when the person may not open that page. */
function StatCard({ to, children }: { to: string; children: ReactNode }) {
  const me = useMe().data
  return canOpen(me, to) ? (
    <Card component={Link} to={to} padding="md" style={{ textDecoration: 'none', color: 'inherit' }}>{children}</Card>
  ) : (
    <Card padding="md">{children}</Card>
  )
}

function Stat({ to, icon: IconC, label, value, color }: { to: string; icon: Icon; label: string; value: number | undefined; color: string }) {
  return (
    <StatCard to={to}>
      <Group justify="space-between" align="flex-start" wrap="nowrap">
        <Stack gap={4}>
          <Text size="sm" c="dimmed">
            {label}
          </Text>
          <Text fz={28} fw={700} lh={1}>
            {value ?? '—'}
          </Text>
        </Stack>
        <ThemeIcon variant="light" color={color} size={38} radius="md" aria-hidden>
          <IconC size={22} stroke={1.6} />
        </ThemeIcon>
      </Group>
    </StatCard>
  )
}

function SetupChecklist() {
  const { t } = useTranslation()
  const houses = useHouses()
  const statuses = useStatuses()
  const site = useSite()
  const noHouse = houses.isSuccess && houses.data.length === 0
  const noStatus = statuses.isSuccess && !statuses.data.some((s) => !s.archived)
  const noName = site.isSuccess && !Object.values(site.data.communityName).some((v) => v?.trim())
  // Shown only while registration cannot open; the name is suggested alongside, never on its own.
  if (!noHouse && !noStatus) return null
  const items: { to: string; label: string }[] = []
  if (noHouse) items.push({ to: '/admin/houses', label: t('admin.overview.setup.house') })
  if (noStatus) items.push({ to: '/admin/statuses', label: t('admin.overview.setup.status') })
  if (noName) items.push({ to: '/admin/site', label: t('admin.overview.setup.community') })
  return (
    <Alert color="yellow" variant="light" title={t('admin.overview.setup.title')}>
      <Stack gap="xs">
        <Text size="sm">{t('admin.overview.setup.hint')}</Text>
        <List spacing={4} size="sm" icon={<IconCircleDashed size={16} />} center>
          {items.map((it) => (
            <List.Item key={it.to}>
              <Anchor component={Link} to={it.to} size="sm">
                {it.label}
              </Anchor>
            </List.Item>
          ))}
        </List>
      </Stack>
    </Alert>
  )
}

/** Shown while PUBLIC_URL opens only on this computer: the bot's links don't reach residents. */
function LocalAddressWarning() {
  const { t, i18n } = useTranslation()
  const site = useSite()
  if (!site.data?.publicUrlLocal) return null
  const href = helpUrl({ page: 'no-domain' }, i18n.language)
  return (
    <Alert color="yellow" variant="light" title={t('admin.overview.localUrl.title')}>
      <Stack gap="xs">
        <Text size="sm">{t('admin.overview.localUrl.text')}</Text>
        <Anchor href={href} target="_blank" rel="noreferrer" size="sm">
          {t('admin.overview.localUrl.link')}
        </Anchor>
      </Stack>
    </Alert>
  )
}

/** Shown when backups are off or none succeeded lately, and when stored documents cannot be opened. */
function BackupWarning() {
  const { t } = useTranslation()
  const backup = useBackup()
  const st = backup.data
  if (!st) return null
  const off = !st.settings.enabled || st.disabledByEnv
  const docProblem = st.documentEncryption?.problem
  const backupTitle = off ? 'offTitle' : st.stale ? 'staleTitle' : st.partial ? 'partialTitle' : null
  if (!backupTitle && !docProblem) return null
  return (
    <>
      {docProblem && (
        <Alert color="red" variant="light"
          title={t(docProblem === 'unknown_key' ? 'admin.overview.backup.docEncTitle' : 'admin.overview.backup.docEncNoKey')}>
          <Anchor component={Link} to="/admin/backups?tab=encryption" size="sm">
            {t('admin.overview.backup.open')}
          </Anchor>
        </Alert>
      )}
      {backupTitle && (
        <Alert color={st.stale && !off ? 'red' : 'orange'} variant="light" title={t(`admin.overview.backup.${backupTitle}`)}>
          <Anchor component={Link} to="/admin/backups" size="sm">
            {t('admin.overview.backup.open')}
          </Anchor>
        </Alert>
      )}
    </>
  )
}

/** Shown while someone who withdrew (or let expire) a consent the community can't do without still has an open
 * account: the admins decide what to do with it, from the person's Consents tab. */
const endedShown = 5

function ConsentsEnded() {
  const { t, i18n } = useTranslation()
  const q = useConsentsEnded(i18n.language)
  const people = q.data?.people ?? []
  if (people.length === 0) return null
  return (
    <Alert color="orange" variant="light" icon={<IconShieldLock size={20} />} title={t('admin.overview.ended.title', { count: people.length })}
      data-testid="consents-ended">
      <Stack gap="xs">
        <Text size="sm">{t('admin.overview.ended.hint')}</Text>
        <List size="sm" spacing={2}>
          {people.slice(0, endedShown).map((p) => (
            <List.Item key={p.id}>
              <PageLink to={`/admin/users/${p.id}?tab=consents`} size="sm">{p.name}</PageLink>
              <Text span size="sm" c="dimmed">{' · '}{p.purposes.join(', ')}{' · '}{formatDateTime(p.at, i18n.language)}</Text>
            </List.Item>
          ))}
        </List>
        {people.length > endedShown && <Text size="xs" c="dimmed">{t('admin.overview.ended.more', { count: people.length - endedShown })}</Text>}
      </Stack>
    </Alert>
  )
}

/** Shown while people who asked to have their data erased wait for the admins (#394): they decide on the person's
 * card. */
function EraseRequests() {
  const { t, i18n } = useTranslation()
  const q = useEraseRequests()
  const people = q.data ?? []
  if (people.length === 0) return null
  return (
    <Alert color="yellow" variant="light" icon={<IconEraser size={20} />} title={t('admin.overview.erase.title', { count: people.length })}
      data-testid="erase-requests">
      <Stack gap="xs">
        <Text size="sm">{t('admin.overview.erase.hint')}</Text>
        <List size="sm" spacing={2}>
          {people.slice(0, endedShown).map((p) => (
            <List.Item key={p.id}>
              <PageLink to={`/admin/users/${p.id}`} size="sm">{p.name}</PageLink>
              <Text span size="sm" c="dimmed">{' · '}{formatDateTime(p.requestedAt, i18n.language)}</Text>
            </List.Item>
          ))}
        </List>
        {people.length > endedShown && <Text size="xs" c="dimmed">{t('admin.overview.ended.more', { count: people.length - endedShown })}</Text>}
      </Stack>
    </Alert>
  )
}

/** Shown while people must agree again to a consent text that changed: how many, and a button to remind them in
 * the bot (the bot already wrote to them when the text was published). */
function ConsentRenewals() {
  const { t, i18n } = useTranslation()
  const q = useConsentRenewals()
  const remind = useRemindRenewals()
  const r = q.data
  if (!r || r.people === 0) return null
  return (
    <Alert color="yellow" variant="light" icon={<IconShieldLock size={20} />} title={t('admin.overview.renewals.title', { count: r.people })}
      data-testid="consent-renewals">
      <Stack gap="xs">
        <Text size="sm">{t('admin.overview.renewals.hint', { count: r.reachable })}</Text>
        {r.lastReminded && (
          <Text size="xs" c="dimmed">{t('admin.overview.renewals.last', { at: formatDateTime(r.lastReminded, i18n.language) })}</Text>
        )}
        <Group gap="sm">
          <ConfirmButton size="xs" variant="default" leftSection={<IconBell size={16} />} loading={remind.isPending}
            disabled={r.reachable === 0 || r.nextReminder !== null}
            message={t('admin.overview.renewals.confirm', { count: r.reachable })}
            onConfirm={() => remind.mutate(undefined, {
              onSuccess: (x) => notifications.show({ message: t('admin.overview.renewals.done', { count: x.people }), color: 'green' }),
              onError: (err) => notifications.show({ message: fieldErrors(t, err).remind ?? errorText(t, err), color: 'red' }),
            })}>
            {t('admin.overview.renewals.remind')}
          </ConfirmButton>
          {r.nextReminder && (
            <Text size="xs" c="dimmed">{t('admin.overview.renewals.next', { at: formatDateTime(r.nextReminder, i18n.language) })}</Text>
          )}
        </Group>
      </Stack>
    </Alert>
  )
}

function LatestApplications() {
  const { t } = useTranslation()
  const users = useUsers({ status: 'pending_approval', sort: 'newest', pageSize: latestCount })
  return (
    <Card>
      <Stack gap="sm">
        <Group justify="space-between">
          <Title order={3} size="h4">
            {t('admin.overview.latest')}
          </Title>
          <Anchor component={Link} to="/admin/applications" size="sm">
            {t('admin.overview.allApplications')}
          </Anchor>
        </Group>
        {users.isPending ? (
          <Loader size="sm" />
        ) : users.isError ? (
          <Alert color="red">{errorText(t, users.error)}</Alert>
        ) : users.data.items.length === 0 ? (
          <Text size="sm" c="dimmed">
            {t('admin.applications.empty')}
          </Text>
        ) : (
          <ApplicationList users={users.data.items} />
        )}
      </Stack>
    </Card>
  )
}

interface AttentionRow {
  to: string
  icon: Icon
  label: string
  n: number | undefined
}

/** Every queue that waits for an admin, one row each; the empty ones (and those of modules that are off) are left out. */
function NeedsAttention() {
  const { t } = useTranslation()
  const me = useMe().data
  const summary = useSummary()
  const s = summary.data
  const rows: AttentionRow[] = [
    { to: '/admin/applications', icon: IconInbox, label: t('admin.overview.stats.pending'), n: s?.pendingApplications },
    { to: '/admin/chats', icon: IconMessages, label: t('admin.overview.attention.chats'), n: s?.newChats },
    { to: '/admin/property', icon: IconFileCertificate, label: t('admin.overview.attention.property'), n: s?.pendingProperty },
    { to: '/admin/modules/penalties', icon: IconGavel, label: t('admin.overview.attention.appeals'), n: s?.openAppeals },
    { to: '/admin/modules/projects', icon: IconHammer, label: t('admin.overview.attention.contributions'), n: s?.pendingContributions },
    { to: '/admin/proposals', icon: IconRobot, label: t('admin.overview.attention.proposals'), n: s?.pendingProposals },
    { to: '/admin/site', icon: IconWorld, label: t('admin.overview.attention.siteDrafts'), n: s?.agentSiteDrafts },
    { to: '/admin/modules/pages', icon: IconFileText, label: t('admin.overview.attention.pageDrafts'), n: s?.agentPageDrafts },
    { to: '/admin/modules', icon: IconPlugConnectedX, label: t('admin.overview.attention.paused'), n: s?.pausedModules },
  ].filter((r) => (r.n ?? 0) > 0 && canOpen(me, r.to))
  return (
    <Card>
      <Stack gap="sm">
        <Title order={3} size="h4">
          {t('admin.overview.attention.title')}
        </Title>
        {summary.isPending ? (
          <Loader size="sm" />
        ) : summary.isError ? (
          <Alert color="red">{errorText(t, summary.error)}</Alert>
        ) : rows.length === 0 ? (
          <Group gap="xs" wrap="nowrap">
            <ThemeIcon variant="light" color="teal" size={28} radius="xl" aria-hidden>
              <IconCircleCheck size={18} />
            </ThemeIcon>
            <Text size="sm" c="dimmed">
              {t('admin.overview.attention.none')}
            </Text>
          </Group>
        ) : (
          <Stack gap={4}>
            {rows.map((r) => (
              <UnstyledButton key={r.to} component={Link} to={r.to} p={6} style={{ borderRadius: 'var(--mantine-radius-sm)' }}>
                <Group justify="space-between" wrap="nowrap">
                  <Group gap="sm" wrap="nowrap">
                    <ThemeIcon variant="light" color="orange" size={30} radius="md" aria-hidden>
                      <r.icon size={18} stroke={1.6} />
                    </ThemeIcon>
                    <Text size="sm">{r.label}</Text>
                  </Group>
                  <Badge color="orange" variant="filled" size="lg" circle={(r.n ?? 0) < 10}>
                    {r.n}
                  </Badge>
                </Group>
              </UnstyledButton>
            ))}
          </Stack>
        )}
      </Stack>
    </Card>
  )
}

/** A share of a whole as "done / of" with a bar, e.g. apartments with residents. */
function ShareStat({ to, label, done, of }: { to: string; label: string; done: number; of: number }) {
  const pct = of > 0 ? Math.round((done * 100) / of) : 0
  return (
    <StatCard to={to}>
      <Stack gap={6}>
        <Text size="sm" c="dimmed">
          {label}
        </Text>
        <Group gap={6} align="baseline">
          <Text fz={28} fw={700} lh={1}>
            {pct}%
          </Text>
          <Text size="sm" c="dimmed">
            {done} / {of}
          </Text>
        </Group>
        <Progress value={pct} size="sm" aria-hidden />
      </Stack>
    </StatCard>
  )
}

/** The community at a glance: people, houses, apartments with residents and confirmed ownership. */
function CommunityNow() {
  const { t } = useTranslation()
  const s = useSummary().data
  const houses = useHouses()
  const c = useAdminCommunity().data
  const cov = c?.coverage
  const own = c?.ownership
  return (
    <Stack gap="xs">
      <Title order={3} size="h4">
        {t('admin.overview.community.title')}
      </Title>
      <SimpleGrid cols={{ base: 2, md: 3, lg: 5 }}>
        <Stat to="/admin/users?status=active" icon={IconUserCheck} color="blue" label={t('admin.overview.stats.active')} value={s?.activeUsers} />
        <Stat to="/admin/users?status=awaiting_activation" icon={IconHourglass} color="yellow" label={t('admin.overview.stats.awaiting')} value={s?.awaitingActivation} />
        <Stat to="/admin/houses" icon={IconBuildingCommunity} color="grape" label={t('admin.overview.stats.houses')} value={houses.data?.length} />
        {!!cov?.premises && (
          <ShareStat
            to="/admin/stock/reports"
            label={t(cov.apartments ? 'admin.overview.community.coverage' : 'admin.overview.community.coveragePremises')}
            done={cov.covered}
            of={cov.premises}
          />
        )}
        {!!own?.premises && <ShareStat to="/admin/property/report" label={t('admin.overview.community.ownership')} done={own.verified} of={own.premises} />}
      </SimpleGrid>
    </Stack>
  )
}

/** A running vote or questionnaire: its title, when it ends and how many took part. */
function RunningRow({ to, title, ends, done, of, count }: { to: string; title: string; ends: string; done: number; of: number; count: string }) {
  const pct = of > 0 ? Math.round((done * 100) / of) : 0
  return (
    <Stack gap={4}>
      <Group justify="space-between" wrap="nowrap" align="flex-start">
        <Anchor component={Link} to={to} size="sm" fw={500} c="inherit" lineClamp={2}>
          {title}
        </Anchor>
        <Text size="xs" c="dimmed" style={{ whiteSpace: 'nowrap' }}>
          {count}
        </Text>
      </Group>
      <Progress value={pct} size="xs" color="teal" aria-hidden />
      <Text size="xs" c="dimmed">
        {ends}
      </Text>
    </Stack>
  )
}

function RunningCard({ title, all, children }: { title: string; all: string; children: ReactNode }) {
  const { t } = useTranslation()
  return (
    <Card>
      <Stack gap="sm">
        <Group justify="space-between">
          <Title order={3} size="h4">
            {title}
          </Title>
          <Anchor component={Link} to={all} size="sm">
            {t('admin.overview.running.all')}
          </Anchor>
        </Group>
        {children}
      </Stack>
    </Card>
  )
}

/** Open polls with their turnout; nothing while none is open. */
function OpenPolls() {
  const { t, i18n } = useTranslation()
  const polls = usePolls('open', 1)
  const list = polls.data?.items.slice(0, latestCount) ?? []
  if (list.length === 0) return null
  return (
    <RunningCard title={t('admin.overview.running.polls')} all="/admin/modules/polls">
      {list.map((p) => (
        <RunningRow
          key={p.id}
          to={`/admin/modules/polls/${p.id}`}
          title={p.question}
          ends={t('admin.polls.list.ends', { date: formatDateTime(p.endsAt, i18n.language) })}
          done={p.result?.cast ?? 0}
          of={p.result?.eligible ?? 0}
          count={t(`admin.polls.list.turnout.${p.count}`, { voted: p.result?.cast ?? 0, eligible: p.result?.eligible ?? 0 })}
        />
      ))}
    </RunningCard>
  )
}

/** Open questionnaires with how many answered; nothing while none is open. */
function OpenQuestionnaires() {
  const { t, i18n } = useTranslation()
  const qs = useQuestionnaires('open', 1)
  const list = qs.data?.items.slice(0, latestCount) ?? []
  if (list.length === 0) return null
  return (
    <RunningCard title={t('admin.overview.running.questionnaires')} all={pollsPath}>
      {list.map((q) => (
        <RunningRow
          key={q.id}
          to={`${questionnairesPath}/${q.id}`}
          title={q.title}
          ends={q.endsAt ? t('admin.questionnaires.list.ends', { date: formatDateTime(q.endsAt, i18n.language) }) : t('admin.overview.running.noEnd')}
          done={q.stats.submitted}
          of={q.stats.audience}
          count={t('admin.questionnaires.list.answered', { done: q.stats.submitted, of: q.stats.audience })}
        />
      ))}
    </RunningCard>
  )
}

/** Admin home: setup reminders, what waits for an admin beside the registration link, the community at a glance and
 * how it goes, what is running and the latest applications. */
export function OverviewPage() {
  const { t } = useTranslation()
  const summary = useSummary()
  const site = useSite()
  const pollsOn = useModuleEnabled('polls') === true
  // Each card shows for whoever may use what it reads and links to (the server's access table).
  const me = useMe().data
  const s = summary.data
  return (
    <Stack>
      <PageHeader icon={IconLayoutDashboard} title={t('admin.overview.title')} description={t('admin.overview.hint')} />
      <LocalAddressWarning />
      {can(me, 'stock.manage') && can(me, 'labels.manage') && <SetupChecklist />}
      {can(me, 'backups.manage') && <BackupWarning />}
      {can(me, 'privacy.manage') && s?.privacyNoController && (
        <Alert color="yellow" variant="light" icon={<IconShieldLock size={20} />} title={t('admin.overview.privacy.title')}>
          <Stack gap="xs">
            <Text size="sm">{t('admin.overview.privacy.hint')}</Text>
            <Anchor component={Link} to="/admin/privacy" size="sm">
              {t('admin.overview.privacy.open')}
            </Anchor>
          </Stack>
        </Alert>
      )}
      {can(me, 'privacy.manage') && <EraseRequests />}
      {can(me, 'privacy.manage') && <ConsentsEnded />}
      {can(me, 'privacy.manage') && <ConsentRenewals />}
      <SimpleGrid cols={{ base: 1, lg: 2 }}>
        <NeedsAttention />
        <Card data-testid="overview-invite">
          <Stack gap="sm">
            <Title order={3} size="h4">
              {t('admin.invite.title')}
            </Title>
            {site.data ? <InviteLink url={site.data.registerUrl} sendToChats compact /> : site.isError ? <Alert color="red">{errorText(t, site.error)}</Alert> : <Loader size="sm" />}
          </Stack>
        </Card>
      </SimpleGrid>
      <CommunityNow />
      <CommunityLife />
      <OverviewModuleCards />
      {pollsOn && (can(me, 'polls.results.view') || can(me, 'questionnaires.manage')) && (
        <SimpleGrid cols={{ base: 1, lg: 2 }}>
          {can(me, 'polls.results.view') && <OpenPolls />}
          {can(me, 'questionnaires.manage') && <OpenQuestionnaires />}
        </SimpleGrid>
      )}
      {can(me, 'applications.review') && <LatestApplications />}
    </Stack>
  )
}
