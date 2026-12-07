import { Alert, Anchor, Badge, Card, Group, Skeleton, Stack, Tabs, Text, Title, UnstyledButton } from '@mantine/core'
import { IconArrowRight, IconClipboardList } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'
import { ApiError } from '../../../api/client'
import { useMyModules } from '../../../api/modules'
import { unitWaits, useMyQuestionnaires, type CabinetQuestionnaire, type MyQTab } from '../../../api/questionnaires'
import { EmptyState } from '../../../components/EmptyState'
import { errorText } from '../../../lib/errors'
import { formatDateTime } from '../../../lib/format'
import { NotFoundPage } from '../../NotFoundPage'

/** One questionnaire in a list: title, until when, and whether it waits for this person's answers. */
export function QuestionnaireListCard({ q }: { q: CabinetQuestionnaire }) {
  const { t, i18n } = useTranslation()
  const open = q.state === 'open'
  const waiting = q.units.filter(unitWaits).length
  return (
    <UnstyledButton component={Link} to={`/my/questionnaires/${q.id}`} data-testid={`cabinet-questionnaire-${q.id}`}>
      <Card withBorder padding="md">
        <Stack gap={6}>
          <Group justify="space-between" align="flex-start" wrap="nowrap" gap="sm">
            <Text fw={600} style={{ minWidth: 0 }}>{q.title}</Text>
            {open && waiting > 0 && <Badge color="orange" variant="light" style={{ flex: 'none' }}>{t('cabinet.questionnaires.yourTurn')}</Badge>}
            {open && waiting === 0 && <Badge color="teal" variant="light" style={{ flex: 'none' }}>{t('cabinet.questionnaires.done')}</Badge>}
            {!open && <Badge color="gray" variant="light" style={{ flex: 'none' }}>{t('cabinet.questionnaires.closedBadge')}</Badge>}
          </Group>
          {(open ? q.endsAt : q.closedAt) && (
            <Text size="sm" c="dimmed">
              {open ? t('cabinet.questionnaires.until', { date: formatDateTime(q.endsAt, i18n.language) })
                : t('cabinet.questionnaires.closed', { date: formatDateTime(q.closedAt, i18n.language) })}
            </Text>
          )}
        </Stack>
      </Card>
    </UnstyledButton>
  )
}

function List({ tab }: { tab: MyQTab }) {
  const { t } = useTranslation()
  const list = useMyQuestionnaires(tab)
  if (list.error instanceof ApiError && list.error.status === 404) return <NotFoundPage />
  if (list.isPending) return <Skeleton h={90} radius="md" />
  if (list.isError) return <Alert color="red">{errorText(t, list.error)}</Alert>
  if (list.data.items.length === 0) {
    return (
      <Card>
        <EmptyState icon={IconClipboardList} title={t(`cabinet.questionnaires.empty.${tab}`)} />
      </Card>
    )
  }
  return <Stack>{list.data.items.map((q) => <QuestionnaireListCard key={q.id} q={q} />)}</Stack>
}

/** The questionnaires this person fills in: open ones and finished ones they answered. */
export function QuestionnairesPage() {
  const { t } = useTranslation()
  const [params, setParams] = useSearchParams()
  const tab: MyQTab = params.get('tab') === 'finished' ? 'finished' : 'open'
  return (
    <Stack gap="lg">
      <Stack gap={2}>
        <Title order={1} size="h2">{t('cabinet.questionnaires.title')}</Title>
        <Text c="dimmed">{t('cabinet.questionnaires.subtitle')}</Text>
      </Stack>
      <Tabs value={tab} onChange={(v) => setParams({ tab: v ?? 'open' }, { replace: true })} keepMounted={false}>
        <Tabs.List mb="md">
          <Tabs.Tab value="open">{t('cabinet.questionnaires.tabs.open')}</Tabs.Tab>
          <Tabs.Tab value="finished">{t('cabinet.questionnaires.tabs.finished')}</Tabs.Tab>
        </Tabs.List>
        <Tabs.Panel value="open"><List tab="open" /></Tabs.Panel>
        <Tabs.Panel value="finished"><List tab="finished" /></Tabs.Panel>
      </Tabs>
    </Stack>
  )
}

/** Open questionnaires still waiting for this person's answers, on the cabinet home; nothing otherwise. */
export function QuestionnairesHomeCard() {
  const { t } = useTranslation()
  const on = useMyModules().data?.some((m) => m.code === 'questionnaires') ?? false
  const waiting = (useMyQuestionnaires('open', on).data?.items ?? []).filter((q) => q.units.some(unitWaits))
  if (!on || waiting.length === 0) return null
  return (
    <Stack gap="sm" data-testid="cabinet-questionnaires">
      <Group justify="space-between" align="center" wrap="nowrap">
        <Group gap="xs" wrap="nowrap">
          <IconClipboardList size={20} stroke={1.7} color="var(--mantine-color-orange-filled)" aria-hidden />
          <Title order={2} size="h4">{t('cabinet.questionnaires.waiting')}</Title>
        </Group>
        <Anchor component={Link} to="/my/questionnaires" size="sm" fw={500} style={{ display: 'inline-flex', alignItems: 'center', gap: 4, flex: 'none' }}>
          {t('cabinet.questionnaires.all')}
          <IconArrowRight size={15} stroke={1.8} aria-hidden />
        </Anchor>
      </Group>
      {waiting.map((q) => <QuestionnaireListCard key={q.id} q={q} />)}
    </Stack>
  )
}
