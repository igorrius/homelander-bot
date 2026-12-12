import { Badge, Card, Group, Stack, Text, UnstyledButton } from '@mantine/core'
import { useTranslation } from 'react-i18next'
import { Link, Navigate, useSearchParams } from 'react-router'
import { unitWaits, type CabinetQuestionnaire } from '../../../api/questionnaires'
import { formatDateTime } from '../../../lib/format'

/** One advanced poll (a questionnaire) in a list: title, until when, and whether it waits for this person's answers. */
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

/** The old address of the questionnaires list: every kind of poll is in the polls section now. */
export function QuestionnairesPage() {
  const [params] = useSearchParams()
  return <Navigate to={params.get('tab') === 'finished' ? '/my/polls?tab=finished' : '/my/polls'} replace />
}
