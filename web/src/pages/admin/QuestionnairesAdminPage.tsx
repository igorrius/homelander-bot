import { Alert, Anchor, Badge, Button, Card, Divider, Group, Loader, Pagination, Stack, Tabs, Text } from '@mantine/core'
import { IconClipboardList, IconPlus } from '@tabler/icons-react'
import { Fragment } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'
import { useModuleEnabled } from '../../api/modules'
import { qPageSize, useQuestionnaires, type AdminQuestionnaire, type QState, type QTab } from '../../api/questionnaires'
import { EmptyState } from '../../components/EmptyState'
import { PageHeader } from '../../components/PageHeader'
import { errorText } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'
import { ModuleGate } from './ModuleOff'

const stateColors: Record<QState, string> = { draft: 'gray', open: 'teal', closed: 'blue', cancelled: 'red' }
export const questionnairesPath = '/admin/modules/questionnaires'

/** Draft, open, closed or cancelled as a badge. */
export function QuestionnaireStateBadge({ state }: { state: QState }) {
  const { t } = useTranslation()
  return <Badge variant="light" color={stateColors[state]}>{t(`admin.questionnaires.state.${state}`)}</Badge>
}

function Row({ q }: { q: AdminQuestionnaire }) {
  const { t, i18n } = useTranslation()
  const when = q.state === 'draft' ? q.createdAt : (q.closedAt ?? q.endsAt)
  return (
    <Group justify="space-between" align="flex-start" gap="sm" p="md" data-testid={`questionnaire-${q.id}`}>
      <Stack gap={4} style={{ flex: '1 1 260px', minWidth: 0 }}>
        <Anchor component={Link} to={`${questionnairesPath}/${q.id}`} fw={500} c="inherit" lineClamp={2}>{q.title}</Anchor>
        <Text size="xs" c="dimmed">
          {t(`admin.questionnaires.audience.${q.audience}`)}
          {when && ` · ${t(q.state === 'draft' ? 'admin.questionnaires.list.created' : 'admin.questionnaires.list.ends', { date: formatDateTime(when, i18n.language) })}`}
          {q.createdBy && ` · ${q.createdBy.name}`}
        </Text>
      </Stack>
      <Group gap={6} justify="flex-end">
        <QuestionnaireStateBadge state={q.state} />
        {q.state !== 'draft' && (
          <Badge variant="dot" color="teal">{t('admin.questionnaires.list.answered', { done: q.stats.submitted, of: q.stats.audience })}</Badge>
        )}
      </Group>
    </Group>
  )
}

function List({ tab }: { tab: QTab }) {
  const { t } = useTranslation()
  const [params, setParams] = useSearchParams()
  const page = Number(params.get('page')) || 1
  const list = useQuestionnaires(tab, page)
  if (list.isPending) return <Loader />
  if (list.isError) return <Alert color="red">{errorText(t, list.error)}</Alert>
  if (list.data.items.length === 0) {
    return (
      <Card withBorder>
        <EmptyState icon={IconClipboardList} title={t(`admin.questionnaires.list.empty.${tab}`)}
          hint={tab === 'drafts' ? t('admin.questionnaires.list.emptyHint') : undefined} />
      </Card>
    )
  }
  const total = list.data.total
  return (
    <Stack>
      <Card withBorder p={0}>
        {list.data.items.map((q, i) => (
          <Fragment key={q.id}>
            {i > 0 && <Divider />}
            <Row q={q} />
          </Fragment>
        ))}
      </Card>
      {total > qPageSize && (
        <Pagination total={Math.ceil(total / qPageSize)} value={page} onChange={(p) => setParams((prev) => {
          const next = new URLSearchParams(prev)
          next.set('page', String(p))
          return next
        })} />
      )}
    </Stack>
  )
}

const tabs: QTab[] = ['open', 'drafts', 'finished']

/** The questionnaires module's admin page: questionnaires by tab, or the turned-off card. */
export function QuestionnairesAdminPage() {
  const { t } = useTranslation()
  const [params, setParams] = useSearchParams()
  const raw = params.get('tab')
  const tab: QTab = tabs.includes(raw as QTab) ? (raw as QTab) : 'open'
  const on = useModuleEnabled('questionnaires') === true
  return (
    <Stack>
      <PageHeader icon={IconClipboardList} title={t('admin.questionnaires.title')} description={t('admin.questionnaires.description')}
        actions={on && (
          <Button component={Link} to={`${questionnairesPath}/new`} leftSection={<IconPlus size={16} />}>{t('admin.questionnaires.new')}</Button>
        )} />
      <ModuleGate code="questionnaires">
        <Tabs value={tab} onChange={(v) => setParams({ tab: v ?? 'open' }, { replace: true })} keepMounted={false}>
          <Tabs.List mb="lg">
            {tabs.map((x) => <Tabs.Tab key={x} value={x}>{t(`admin.questionnaires.tabs.${x}`)}</Tabs.Tab>)}
          </Tabs.List>
          {tabs.map((x) => (
            <Tabs.Panel key={x} value={x}><List tab={x} /></Tabs.Panel>
          ))}
        </Tabs>
      </ModuleGate>
    </Stack>
  )
}
