import { Anchor, Badge, Group, Stack, Text } from '@mantine/core'
import { useTranslation } from 'react-i18next'
import { Link, Navigate, useSearchParams } from 'react-router'
import { type AdminQuestionnaire, type QState } from '../../api/questionnaires'
import { PollShareLinks } from '../../components/PollShareLinks'
import { formatDateTime } from '../../lib/format'

const stateColors: Record<QState, string> = { draft: 'gray', open: 'teal', closed: 'blue', cancelled: 'red' }
export const questionnairesPath = '/admin/modules/questionnaires'
/** The polls section, where both kinds of poll are listed. */
export const pollsPath = '/admin/modules/polls'

/** Draft, open, closed or cancelled as a badge. */
export function QuestionnaireStateBadge({ state }: { state: QState }) {
  const { t } = useTranslation()
  return <Badge variant="light" color={stateColors[state]}>{t(`admin.questionnaires.state.${state}`)}</Badge>
}

/** One advanced poll in the admin list of the polls section. */
export function QuestionnaireRow({ q }: { q: AdminQuestionnaire }) {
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
      <Stack gap={8} align="flex-end">
        <Group gap={6} justify="flex-end">
          <Badge variant="outline" color="gray">{t('admin.polls.kind.advanced')}</Badge>
          <QuestionnaireStateBadge state={q.state} />
          {q.state !== 'draft' && (
            <Badge variant="dot" color="teal">{t('admin.questionnaires.list.answered', { done: q.stats.submitted, of: q.stats.audience })}</Badge>
          )}
        </Group>
        {q.state === 'open' && <PollShareLinks start={`q_${q.id}`} path={`/my/questionnaires/${q.id}`} />}
      </Stack>
    </Group>
  )
}

/** The old address of the questionnaires list: advanced polls live in the polls section now. */
export function QuestionnairesAdminPage() {
  const [params] = useSearchParams()
  const tab = params.get('tab')
  return <Navigate to={tab ? `${pollsPath}?tab=${tab}` : pollsPath} replace />
}
