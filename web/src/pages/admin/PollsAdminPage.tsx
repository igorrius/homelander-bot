import { Alert, Anchor, Badge, Button, Card, Divider, Group, Loader, Pagination, Stack, Tabs, Text } from '@mantine/core'
import { IconChartBar, IconPlus } from '@tabler/icons-react'
import { Fragment } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'
import { useModuleEnabled } from '../../api/modules'
import { pageSize, usePolls, type AdminPoll, type PollState, type PollTab } from '../../api/polls'
import { EmptyState } from '../../components/EmptyState'
import { PageHeader } from '../../components/PageHeader'
import { errorText } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'
import { ModuleGate } from './ModuleOff'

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
      <Group gap={6} justify="flex-end">
        <PollStateBadge state={poll.state} />
        {r && poll.state !== 'cancelled' && (
          <Badge variant="dot" color="teal">
            {t(`admin.polls.list.turnout.${poll.count}`, { voted: r.cast, eligible: r.eligible })}
          </Badge>
        )}
      </Group>
    </Group>
  )
}

function PollList({ tab }: { tab: PollTab }) {
  const { t } = useTranslation()
  const [params, setParams] = useSearchParams()
  const page = Number(params.get('page')) || 1
  const polls = usePolls(tab, page)
  if (polls.isPending) return <Loader />
  if (polls.isError) return <Alert color="red">{errorText(t, polls.error)}</Alert>
  if (polls.data.items.length === 0) {
    return (
      <Card withBorder>
        <EmptyState icon={IconChartBar} title={t(`admin.polls.list.empty.${tab}`)} hint={tab === 'drafts' ? t('admin.polls.list.emptyHint') : undefined} />
      </Card>
    )
  }
  const total = polls.data.total
  return (
    <Stack>
      <Card withBorder p={0}>
        {polls.data.items.map((p, i) => (
          <Fragment key={p.id}>
            {i > 0 && <Divider />}
            <PollRow poll={p} />
          </Fragment>
        ))}
      </Card>
      {total > pageSize && (
        <Pagination total={Math.ceil(total / pageSize)} value={page}
          onChange={(p) => setParams((prev) => {
            const next = new URLSearchParams(prev)
            next.set('page', String(p))
            return next
          })} />
      )}
    </Stack>
  )
}

const tabs: PollTab[] = ['open', 'drafts', 'finished']

/** The polls module's admin page: polls by tab, or the turned-off card. */
export function PollsAdminPage() {
  const { t } = useTranslation()
  const [params, setParams] = useSearchParams()
  const raw = params.get('tab')
  const tab: PollTab = tabs.includes(raw as PollTab) ? (raw as PollTab) : 'open'
  const on = useModuleEnabled('polls') === true
  return (
    <Stack>
      <PageHeader icon={IconChartBar} title={t('admin.polls.title')} description={t('admin.polls.description')}
        actions={on && (
          <Button component={Link} to="/admin/modules/polls/new" leftSection={<IconPlus size={16} />}>
            {t('admin.polls.newPoll')}
          </Button>
        )} />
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
