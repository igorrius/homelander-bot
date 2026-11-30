import { Anchor, Group, Stack, Title } from '@mantine/core'
import { IconArrowRight, IconChartBar } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useMyModules } from '../../api/modules'
import { useCabinetPolls } from '../../api/polls'
import { PollListCard } from './PollsPage'

/** Open polls this person has not voted in yet, on the cabinet home; nothing otherwise. */
export function PollsHomeCard() {
  const { t } = useTranslation()
  const on = useMyModules().data?.some((m) => m.code === 'polls') ?? false
  const waiting = (useCabinetPolls('open', 1, on).data?.items ?? []).filter((p) => p.myTurn)
  if (!on || waiting.length === 0) return null
  return (
    <Stack gap="sm" data-testid="cabinet-polls">
      <Group justify="space-between" align="center" wrap="nowrap">
        <Group gap="xs" wrap="nowrap">
          <IconChartBar size={20} stroke={1.7} color="var(--mantine-color-orange-filled)" aria-hidden />
          <Title order={2} size="h4">{t('cabinet.polls.waiting')}</Title>
        </Group>
        <Anchor component={Link} to="/my/polls" size="sm" fw={500} style={{ display: 'inline-flex', alignItems: 'center', gap: 4, flex: 'none' }}>
          {t('cabinet.polls.all')}
          <IconArrowRight size={15} stroke={1.8} aria-hidden />
        </Anchor>
      </Group>
      {waiting.map((p) => <PollListCard key={p.id} poll={p} />)}
    </Stack>
  )
}
