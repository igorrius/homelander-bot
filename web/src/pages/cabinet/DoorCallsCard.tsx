import { Anchor, Card, Group, Stack, Title } from '@mantine/core'
import { IconArrowRight, IconBell } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useMyDoorbell } from '../../api/doorbell'
import { DoorCallCard } from '../../components/doorbell/DoorCallCard'

/** On the cabinet home, the rings that wait for an answer; nothing while there are none. */
export function DoorCallsCard() {
  const { t } = useTranslation()
  const calls = (useMyDoorbell().data?.calls ?? []).filter((c) => c.answers.length > 0)
  if (calls.length === 0) return null
  return (
    <Card data-testid="cabinet-door-calls">
      <Stack gap="sm">
        <Group justify="space-between" align="center" wrap="nowrap">
          <Group gap="xs" wrap="nowrap">
            <IconBell size={20} stroke={1.7} color="var(--mantine-color-teal-filled)" aria-hidden />
            <Title order={2} size="h4">{t('doorbell.calls.now')}</Title>
          </Group>
          <Anchor component={Link} to="/my/doorbell" size="sm" fw={500} style={{ display: 'inline-flex', alignItems: 'center', gap: 4, flex: 'none' }}>
            {t('doorbell.title')}
            <IconArrowRight size={15} stroke={1.8} aria-hidden />
          </Anchor>
        </Group>
        {calls.map((c) => <DoorCallCard key={c.id} c={c} />)}
      </Stack>
    </Card>
  )
}
