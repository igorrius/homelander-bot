import { Alert, Anchor, Badge, Button, Card, Divider, Group, Loader, Menu, Pagination, Stack, Tabs, Text } from '@mantine/core'
import { IconChartBar, IconChevronDown, IconClipboardList, IconPlus } from '@tabler/icons-react'
import { Fragment } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'
import { useModuleEnabled } from '../../api/modules'
import { pageSize, usePolls, type AdminPoll, type PollState, type PollTab } from '../../api/polls'
import { qPageSize, useQuestionnaires } from '../../api/questionnaires'
import { EmptyState } from '../../components/EmptyState'
import { PageHeader } from '../../components/PageHeader'
import { errorText } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'
import { ModuleGate } from './ModuleOff'
import { PollShareLinks } from '../../components/PollShareLinks'
import { QuestionnaireRow, questionnairesPath } from './QuestionnairesAdminPage'
import { useCan } from '../../lib/permissions'

const stateColors: Record<PollState, string> = { draft: 'gray', open: 'teal', closed: 'blue', cancelled: 'red' }

/** Draft, open, closed or cancelled as a badge. */
export function PollStateBadge({ state }: { state: PollState }) {
  const { t } = useTranslation()
  return (
    <Badge variant="light" color={stateColors[state]}>
      {t(`admin.polls.state.${state}`)}
    </Badge>
  )
}

function PollRow({ poll }: { poll: AdminPoll }) {
  const { t, i18n } = useTranslation()
  const r = poll.result
  return (
    <Group justify="space-between" align="flex-start" gap="sm" p="md" data-testid={`poll-${poll.id}`}>
      <Stack gap={4} style={{ flex: '1 1 260px', minWidth: 0 }}>
        <Anchor component={Link} to={`/admin/modules/polls/${poll.id}`} fw={500} c="inherit" lineClamp={2}>
          {poll.question}
        </Anchor>
        <Text size="xs" c="dimmed">
          {poll.state === 'draft'
            ? t('admin.polls.list.created', { date: formatDateTime(poll.createdAt, i18n.language) })
            : t('admin.polls.list.ends', { date: formatDateTime(poll.closedAt ?? poll.endsAt, i18n.language) })}
          {poll.createdBy && ` · ${poll.createdBy.name}`}
        </Text>
      </Stack>
      <Stack gap={8} align="flex-end">
        <Group gap={6} justify="flex-end">
          <Badge variant="outline" color="gray">{t('admin.polls.kind.simple')}</Badge>
          <PollStateBadge state={poll.state} />
          {r && poll.state !== 'cancelled' && (
            <Badge variant="dot" color="teal">
              {t(`admin.polls.list.turnout.${poll.count}`, { voted: r.cast, eligible: r.eligible })}
            </Badge>
          )}
        </Group>
        {poll.state !== 'draft' && poll.state !== 'cancelled' && <PollShareLinks start={`poll_${poll.id}`} path={`/my/polls/${poll.id}`} />}
      </Stack>
    </Group>
  )
}

/** A page switcher kept in the address under its own parameter, so the two lists page on their own. */
function Pages({ total, size, param }: { total: number; size: number; param: string }) {
  const [params, setParams] = useSearchParams()
  if (total <= size) return null
  return (
    <Pagination total={Math.ceil(total / size)} value={Number(params.get(param)) || 1}
      onChange={(p) => setParams((prev) => {
        const next = new URLSearchParams(prev)
        next.set(param, String(p))
        return next
      })} />
  )
}

/** Both kinds of poll of one tab: advanced ones (several questions) first, then simple ones; one empty state for both. */
function PollList({ tab }: { tab: PollTab }) {
  const { t } = useTranslation()
  const [params] = useSearchParams()
  // Each list shows for whoever may read it: polls.results.view and questionnaires.manage are separate permissions.
  const mayPolls = useCan('polls.results.view')
  const mayQs = useCan('questionnaires.manage')
  const polls = usePolls(tab, Number(params.get('page')) || 1, mayPolls)
  const qs = useQuestionnaires(tab, Number(params.get('qpage')) || 1, mayQs)
  if ((mayPolls && polls.isPending) || (mayQs && qs.isPending)) return <Loader />
  if (polls.isError) return <Alert color="red">{errorText(t, polls.error)}</Alert>
  if (qs.isError) return <Alert color="red">{errorText(t, qs.error)}</Alert>
  const pollPage = polls.data ?? { items: [], total: 0 }
  const qPage = qs.data ?? { items: [], total: 0 }
  if (pollPage.total === 0 && qPage.total === 0) {
    return (
      <Card withBorder>
        <EmptyState icon={IconChartBar} title={t(`admin.polls.list.empty.${tab}`)} hint={tab === 'drafts' ? t('admin.polls.list.emptyHint') : undefined} />
      </Card>
    )
  }
  return (
    <Stack>
      {qPage.items.length > 0 && (
        <Card withBorder p={0}>
          {qPage.items.map((q, i) => (
            <Fragment key={`q${q.id}`}>
              {i > 0 && <Divider />}
              <QuestionnaireRow q={q} />
            </Fragment>
          ))}
        </Card>
      )}
      <Pages total={qPage.total} size={qPageSize} param="qpage" />
      {pollPage.items.length > 0 && (
        <Card withBorder p={0}>
          {pollPage.items.map((p, i) => (
            <Fragment key={p.id}>
              {i > 0 && <Divider />}
              <PollRow poll={p} />
            </Fragment>
          ))}
        </Card>
      )}
      <Pages total={pollPage.total} size={pageSize} param="page" />
    </Stack>
  )
}

/** "New poll": the admin picks the kind, simple (one question, a vote in the bot) or advanced (a form). */
function NewPollButton() {
  const { t } = useTranslation()
  const mayPoll = useCan('polls.manage')
  const mayQ = useCan('questionnaires.manage')
  if (!mayPoll && !mayQ) return null
  return (
    <Menu position="bottom-start" width={300}>
      <Menu.Target>
        <Button leftSection={<IconPlus size={16} />} rightSection={<IconChevronDown size={14} />}>{t('admin.polls.newPoll')}</Button>
      </Menu.Target>
      <Menu.Dropdown>
        {mayPoll && (
          <Menu.Item component={Link} to="/admin/modules/polls/new" leftSection={<IconChartBar size={18} />}>
            <Text size="sm" fw={500}>{t('admin.polls.kind.simple')}</Text>
            <Text size="xs" c="dimmed">{t('admin.polls.kind.simpleHint')}</Text>
          </Menu.Item>
        )}
        {mayQ && (
          <Menu.Item component={Link} to={`${questionnairesPath}/new`} leftSection={<IconClipboardList size={18} />}>
            <Text size="sm" fw={500}>{t('admin.polls.kind.advanced')}</Text>
            <Text size="xs" c="dimmed">{t('admin.polls.kind.advancedHint')}</Text>
          </Menu.Item>
        )}
      </Menu.Dropdown>
    </Menu>
  )
}

const tabs: PollTab[] = ['open', 'drafts', 'finished']

/** The polls module's admin page: both kinds of poll by tab, or the turned-off card. */
export function PollsAdminPage() {
  const { t } = useTranslation()
  const [params, setParams] = useSearchParams()
  const raw = params.get('tab')
  const tab: PollTab = tabs.includes(raw as PollTab) ? (raw as PollTab) : 'open'
  const on = useModuleEnabled('polls') === true
  return (
    <Stack>
      <PageHeader icon={IconChartBar} title={t('admin.polls.title')} description={t('admin.polls.description')}
        actions={on && <NewPollButton />} />
      <ModuleGate code="polls">
        <Tabs value={tab} onChange={(v) => setParams({ tab: v ?? 'open' }, { replace: true })} keepMounted={false}>
          <Tabs.List mb="lg">
            {tabs.map((x) => (
              <Tabs.Tab key={x} value={x}>{t(`admin.polls.tabs.${x}`)}</Tabs.Tab>
            ))}
          </Tabs.List>
          {tabs.map((x) => (
            <Tabs.Panel key={x} value={x}>
              <PollList tab={x} />
            </Tabs.Panel>
          ))}
        </Tabs>
      </ModuleGate>
    </Stack>
  )
}
