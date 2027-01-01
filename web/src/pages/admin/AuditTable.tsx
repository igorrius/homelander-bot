import { Group, Table, Text } from '@mantine/core'
import { IconHistory, IconRobot } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { useModuleName } from '../../api/modules'
import type { AuditEntry } from '../../api/types'
import { EmptyState } from '../../components/EmptyState'
import { useAuditAction } from '../../lib/audit'
import { formatDateTime } from '../../lib/format'
import { useLocalized } from '../../lib/localized'
import { PageLink } from '../../components/PageLink'

/**
 * An entry's target by name, linked to its page; a deleted one by the name it had, marked as deleted; otherwise the
 * raw target. People's names are not unique (residents choose their own), so their number stays visible.
 */
function Target({ target, name: given, path, gone }: { target: string; name: string; path?: string; gone?: boolean }) {
  const { t } = useTranslation()
  const moduleCode = /^module:(.+)$/.exec(target)?.[1] ?? ''
  const moduleName = useModuleName(moduleCode)
  const name = given || (moduleCode ? moduleName : '') || (path ? target : '')
  if (gone) {
    return (
      <Text span size="sm" c="dimmed">
        {name || target} {t('admin.audit.deleted')}
      </Text>
    )
  }
  if (!name || !path) return <>{name || target}</>
  const user = /^user:(\d+)$/.exec(target)
  return (
    <>
      <PageLink to={path}>{name}</PageLink>
      {user && (
        <Text span size="xs" c="dimmed" ml={4}>
          #{user[1]}
        </Text>
      )}
    </>
  )
}

/** A module that acted by itself: its own name (a module an agent built) or the built-in module's, linked to its page. */
function ModuleActor({ code, names }: { code: string; names?: Record<string, string> }) {
  const { t, i18n } = useTranslation()
  const looked = useModuleName(code, names)
  // A built-in module is named by the app; one an agent built by its own name.
  const name = !names && i18n.exists(`modules.${code}.name`) ? t(`modules.${code}.name`) : looked
  const builtIn: Record<string, string> = {
    feed: '/admin/modules/feed', penalties: '/admin/modules/penalties', polls: '/admin/modules/polls',
    questionnaires: '/admin/modules/questionnaires', projects: '/admin/modules/projects', vehicles: '/admin/modules/vehicles', pets: '/admin/modules/pets', doorbell: '/admin/modules/doorbell',
    pages: '/admin/modules/pages', requests: '/admin/requests', property: '/admin/property', signatures: '/admin/signatures',
    meetings: '/admin/meetings', documents: '/admin/documents',
  }
  const path = builtIn[code] ?? (names ? `/admin/modules/installed/${encodeURIComponent(code)}` : '')
  const label = t('admin.audit.moduleActor', { name })
  return (
    <Group gap={4} wrap="nowrap">
      <IconRobot size={16} />
      {path ? <PageLink to={path}>{label}</PageLink> : <Text span size="sm">{label}</Text>}
    </Group>
  )
}

export function AuditTable({ entries }: { entries: AuditEntry[] }) {
  const { t, i18n } = useTranslation()
  const action = useAuditAction()
  const text = useLocalized()
  if (entries.length === 0) return <EmptyState icon={IconHistory} title={t('admin.audit.empty')} />
  return (
    <Table.ScrollContainer minWidth={640}>
      <Table striped>
        <Table.Thead>
          <Table.Tr>
            <Table.Th>{t('admin.audit.at')}</Table.Th>
            <Table.Th>{t('admin.audit.action')}</Table.Th>
            <Table.Th>{t('admin.audit.target')}</Table.Th>
            <Table.Th>{t('admin.audit.actor')}</Table.Th>
            <Table.Th>{t('admin.audit.ip')}</Table.Th>
          </Table.Tr>
        </Table.Thead>
        <Table.Tbody>
          {entries.map((e) => (
            <Table.Tr key={e.id}>
              <Table.Td>{formatDateTime(e.at, i18n.language)}</Table.Td>
              <Table.Td>{action(e.action)}</Table.Td>
              <Table.Td>
                <Target target={e.target} name={text(e.targetNames ?? {}) || e.targetName} path={e.targetPath} gone={e.targetGone} />
              </Table.Td>
              <Table.Td>
                {e.actorService ? <ModuleActor code={e.actorService} names={e.actorServiceNames} /> : null}
                {e.actorUserId ? <Target target={`user:${e.actorUserId}`} name={e.actorName} path={e.actorName ? `/admin/users/${e.actorUserId}` : ''} /> : null}
                {e.details?.via === 'bot_link' && (
                  <Text span size="xs" c="dimmed" ml={4}>
                    {` · ${t('admin.audit.viaBotLink')}`}
                  </Text>
                )}
                {e.details?.via === 'mcp' && (
                  <Text span size="xs" c="grape" ml={4}>
                    {` · ${t('admin.audit.viaMcp', { client: String(e.details.client ?? '') })}`}
                  </Text>
                )}
              </Table.Td>
              <Table.Td>{e.ip}</Table.Td>
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
    </Table.ScrollContainer>
  )
}
