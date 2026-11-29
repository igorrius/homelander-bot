import { Anchor, Badge, Card, Group, Stack, Text, Title } from '@mantine/core'
import { IconArrowRight, IconGavel } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useMyModules } from '../../api/modules'
import { useMyPenalties } from '../../api/myPenalties'
import { formatDate } from '../../lib/format'
import { showPenaltiesCard, usePenaltyStatus } from '../../lib/penalties'

const shown = 2

/** The person's latest penalties on the cabinet home, while there is something recent or still open. */
export function PenaltiesCard() {
  const { t, i18n } = useTranslation()
  const on = useMyModules().data?.some((m) => m.code === 'penalties') ?? false
  const q = useMyPenalties(on)
  const status = usePenaltyStatus()
  const [now] = useState(() => new Date())
  const items = q.data?.items ?? []
  if (!on || !showPenaltiesCard(items, now)) return null
  return (
    <Card data-testid="cabinet-penalties">
      <Stack gap="sm">
        <Group justify="space-between" align="center" wrap="nowrap">
          <Group gap="xs" wrap="nowrap">
            <IconGavel size={20} stroke={1.7} color="var(--mantine-color-red-filled)" aria-hidden />
            <Title order={2} size="h4">{t('cabinet.penalties.card')}</Title>
          </Group>
          <Anchor component={Link} to="/my/penalties" size="sm" fw={500} style={{ display: 'inline-flex', alignItems: 'center', gap: 4, flex: 'none' }}>
            {t('cabinet.penalties.open')}
            <IconArrowRight size={15} stroke={1.8} aria-hidden />
          </Anchor>
        </Group>
        {items.slice(0, shown).map((p) => {
          const s = status(p)
          return (
            <Group key={p.id} justify="space-between" align="flex-start" gap="xs" wrap="nowrap">
              <Stack gap={0} style={{ minWidth: 0 }}>
                <Text size="sm" fw={500}>{t(`admin.penalties.kind.${p.kind}`)}</Text>
                <Text size="xs" c="dimmed" truncate>
                  {p.chats.map((c) => c.title).join(', ')} · {formatDate(p.startsAt, i18n.language)}
                </Text>
              </Stack>
              <Badge variant="light" color={s.color} style={{ flexShrink: 0, maxWidth: 'none' }}>{s.label}</Badge>
            </Group>
          )
        })}
      </Stack>
    </Card>
  )
}
