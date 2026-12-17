import { Anchor, Group, Text } from '@mantine/core'
import { IconPuzzle } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { pickText } from '../../api/installedModules'
import { useMe } from '../../api/public'
import { canOpen } from '../../lib/permissions'

/**
 * A quiet line under what a module drew: which module, at which version, made it, for staff to tell it from the core
 * (and find its card, log and versions). The server sends the version to staff only, so without it nothing is shown:
 * residents never see this.
 */
export function ModuleSource({ code, name, version }: { code: string; name?: Record<string, string>; version?: string }) {
  const { t, i18n } = useTranslation()
  const me = useMe().data
  if (!version) return null
  const card = `/admin/modules/installed/${encodeURIComponent(code)}`
  const label = t('admin.moduleMark.source', { name: pickText(name, i18n.language) || code, version })
  return (
    <Group gap={4} wrap="nowrap" c="dimmed" data-testid="module-source">
      <IconPuzzle size={14} stroke={1.6} />
      {canOpen(me, card) ? (
        <Anchor component={Link} to={card} size="xs" c="dimmed" underline="hover">{label}</Anchor>
      ) : (
        <Text size="xs">{label}</Text>
      )}
    </Group>
  )
}
