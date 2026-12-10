import { Badge, Group, Stack, Text } from '@mantine/core'
import { IconKey } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import type { Label } from '../../api/types'
import { grantName, grantsOf } from '../../lib/access'

/** The names of the labels with these ids, or `empty` when there are none. */
export function LabelBadges({ ids, labels, empty }: { ids: number[]; labels: Label[]; empty: string }) {
  if (ids.length === 0) return <Text size="xs" c="dimmed">{empty}</Text>
  return (
    <Group gap={4}>
      {ids.map((id) => (
        <Badge key={id} variant="light" radius="sm" tt="none">
          {labels.find((l) => l.id === id)?.name ?? `#${id}`}
        </Badge>
      ))}
    </Group>
  )
}

/** The module functions a person may use through these labels (only while active), or nothing when none. */
export function LabelGrants({ ids, labels, active }: { ids: number[]; labels: Label[]; active: boolean }) {
  const { t, i18n } = useTranslation()
  const grants = grantsOf(ids, labels)
  if (grants.length === 0) return null
  return (
    <Stack gap={4} data-testid="label-grants">
      <Text size="sm" fw={500}>{t('admin.user.grants')}</Text>
      <Group gap={4}>
        {grants.map((g) => (
          <Badge key={`${g.module}.${g.field}`} color="orange" variant="light" radius="sm" tt="none" leftSection={<IconKey size={12} />}>
            {grantName(g, i18n.language)}
          </Badge>
        ))}
      </Group>
      {!active && <Text size="xs" c="orange">{t('admin.user.grantsInactive')}</Text>}
    </Stack>
  )
}
