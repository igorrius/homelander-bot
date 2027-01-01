import { Alert, Button, Card, Code, Group, Loader, SimpleGrid, Stack, Text, ThemeIcon, Title } from '@mantine/core'
import { IconBell, IconArrowRight, IconCar, IconPaw, IconDoorEnter, IconChartBar, IconFileCertificate, IconFileText, IconFolders, IconGavel, IconNews, IconPuzzle, IconRobot, IconTicket, type Icon } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { pickText, useInstalledModules, useRemovedData, type InstalledModule, type RemovedModule } from '../../api/installedModules'
import { useAdminModules } from '../../api/modules'
import type { AdminModule } from '../../api/types'
import { ConfirmButton } from '../../components/ConfirmButton'
import { EmptyState } from '../../components/EmptyState'
import { PageHeader } from '../../components/PageHeader'
import { errorText } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'
import { InstalledBadges } from './InstalledModulePage'
import { ModuleSwitch } from './ModuleSwitch'
import { LocalNetworkCard } from './LocalNetworkCard'

/** Modules with an admin page of their own, and their icons. */
const modulePages: Record<string, { icon: Icon; to: string }> = {
  feed: { icon: IconNews, to: '/admin/modules/feed' },
  penalties: { icon: IconGavel, to: '/admin/modules/penalties' },
  pages: { icon: IconFileText, to: '/admin/modules/pages' },
  polls: { icon: IconChartBar, to: '/admin/modules/polls' },
  property: { icon: IconFileCertificate, to: '/admin/property' },
  vehicles: { icon: IconCar, to: '/admin/modules/vehicles' },
  pets: { icon: IconPaw, to: '/admin/modules/pets' },
  doorbell: { icon: IconBell, to: '/admin/modules/doorbell' },
  guestpasses: { icon: IconTicket, to: '/admin/guests' },
  documents: { icon: IconFolders, to: '/admin/documents' },
  // The form for newcomers is switched on per group, in Chats.
  joinguard: { icon: IconDoorEnter, to: '/admin/chats' },
}

function LastChange({ module: m }: { module: AdminModule }) {
  const { t, i18n } = useTranslation()
  const date = formatDateTime(m.updatedAt, i18n.language)
  const text = !date
    ? t(m.defaultEnabled ? 'admin.modules.defaultOn' : 'admin.modules.defaultOff')
    : m.updatedBy
      ? t('admin.modules.changed', { date, name: m.updatedBy.name })
      : t('admin.modules.changedAt', { date })
  return (
    <Text size="xs" c="dimmed">
      {text}
    </Text>
  )
}

function ModuleCard({ module: m }: { module: AdminModule }) {
  const { t } = useTranslation()
  const page = modulePages[m.code]
  const IconC = page?.icon ?? IconPuzzle
  return (
    <Card withBorder padding="lg" h="100%" data-testid={`module-${m.code}`}>
      <Stack gap="md" flex={1}>
        <Group justify="space-between" align="center" gap="sm">
          <Group gap="sm" wrap="nowrap" align="center" style={{ minWidth: 0 }}>
            <ThemeIcon variant="light" size={40} radius="md" color={m.enabled ? 'teal' : 'gray'} aria-hidden>
              <IconC size={22} stroke={1.6} />
            </ThemeIcon>
            <Title order={3} size="h4">
              {t(m.nameKey)}
            </Title>
          </Group>
          <ModuleSwitch module={m} />
        </Group>
        <Text size="sm" c="dimmed" maw={620}>
          {t(m.descriptionKey)}
        </Text>
        <Group justify="space-between" align="center" gap="xs" mt="auto">
          <LastChange module={m} />
          {page && (
            <Button component={Link} to={page.to} variant="light" size="xs" rightSection={<IconArrowRight size={14} />}>
              {t('admin.modules.open')}
            </Button>
          )}
        </Group>
      </Stack>
    </Card>
  )
}

function InstalledCard({ module: m }: { module: InstalledModule }) {
  const { t, i18n } = useTranslation()
  return (
    <Card withBorder padding="lg" h="100%" data-testid={`installed-${m.code}`}>
      <Stack gap="md" flex={1}>
        <Group justify="space-between" align="center" gap="sm">
          <Group gap="sm" wrap="nowrap" align="center" style={{ minWidth: 0 }}>
            <ThemeIcon variant="light" size={40} radius="md" color={m.enabled ? 'teal' : 'gray'} aria-hidden>
              <IconRobot size={22} stroke={1.6} />
            </ThemeIcon>
            <Title order={3} size="h4">
              {pickText(m.name, i18n.language) || m.code}
            </Title>
          </Group>
          <InstalledBadges m={m} />
        </Group>
        <Text size="sm" c="dimmed" maw={620}>
          {pickText(m.description, i18n.language)}
        </Text>
        <Group justify="space-between" align="center" gap="xs" mt="auto">
          <Text size="xs" c="dimmed">
            {t('admin.installed.versionLine', { version: m.version, date: formatDateTime(m.updatedAt, i18n.language) })}
          </Text>
          <Button component={Link} to={`/admin/modules/installed/${m.code}`} variant="light" size="xs" rightSection={<IconArrowRight size={14} />}>
            {t('admin.modules.open')}
          </Button>
        </Group>
      </Stack>
    </Card>
  )
}

/** A removed module whose data waits: keep it as the admins' own, or delete it now. */
function RemovedCard({ module: m }: { module: RemovedModule }) {
  const { t, i18n } = useTranslation()
  const keep = useRemovedData(m.code, true)
  const drop = useRemovedData(m.code, false)
  const name = pickText(m.name, i18n.language) || m.code
  const error = keep.error ?? drop.error
  return (
    <Alert color="gray" variant="light" title={t('admin.installed.removedTitle', { name })} data-testid={`removed-${m.code}`}>
      <Stack gap="xs" align="flex-start">
        <Text size="sm">
          {t('admin.installed.removedText', { date: formatDateTime(m.removedAt, i18n.language), until: formatDateTime(m.deleteAt, i18n.language) })}
        </Text>
        <Group gap={6}>{m.data.map((k) => <Code key={k}>{k}</Code>)}</Group>
        {error && <Text size="sm" c="red">{errorText(t, error)}</Text>}
        <Group gap="xs">
          <ConfirmButton size="xs" variant="default" loading={keep.isPending} disabled={drop.isPending}
            message={t('admin.installed.keepConfirm', { name })} onConfirm={() => keep.mutate()}>
            {t('admin.installed.keepData')}
          </ConfirmButton>
          <ConfirmButton size="xs" variant="light" color="red" loading={drop.isPending} disabled={keep.isPending}
            message={t('admin.installed.deleteDataConfirm', { name })} onConfirm={() => drop.mutate()}>
            {t('admin.installed.deleteData')}
          </ConfirmButton>
        </Group>
      </Stack>
    </Alert>
  )
}

/** Modules AI agents built and admins installed; nothing while there are none. */
function InstalledModules() {
  const { t } = useTranslation()
  const q = useInstalledModules()
  const list = q.data?.items ?? []
  const removed = q.data?.removed ?? []
  if (list.length === 0 && removed.length === 0) return null
  return (
    <Stack gap="sm" mt="lg">
      <Group justify="space-between" align="flex-start">
        <Title order={2} size="h3">{t('admin.installed.title')}</Title>
        <Group gap="xs">
          <Button component={Link} to="/admin/modules/map" variant="default" size="xs">{t('admin.map.title')}</Button>
          <Button component={Link} to="/admin/modules/trace" variant="default" size="xs">{t('admin.trace.title')}</Button>
          <Button component={Link} to="/admin/service-accounts" variant="default" size="xs">{t('admin.services.title')}</Button>
        </Group>
      </Group>
      <Text size="sm" c="dimmed" maw={720}>{t('admin.installed.description')}</Text>
      <SimpleGrid type="container" cols={{ base: 1, '720px': 2 }} spacing="md" maw={1280} data-testid="installed-grid">
        {list.map((m) => (
          <InstalledCard key={m.code} module={m} />
        ))}
      </SimpleGrid>
      {removed.map((m) => (
        <RemovedCard key={m.code} module={m} />
      ))}
    </Stack>
  )
}

/** Built-in modules: one card each with its switch and a link to its page. */
export function ModulesPage() {
  const { t } = useTranslation()
  const modules = useAdminModules()
  return (
    <Stack>
      <PageHeader icon={IconPuzzle} title={t('admin.modules.title')} description={t('admin.modules.description')} />
      {modules.isPending ? (
        <Loader />
      ) : modules.isError ? (
        <Alert color="red">{errorText(t, modules.error)}</Alert>
      ) : modules.data.length === 0 ? (
        <EmptyState icon={IconPuzzle} title={t('admin.modules.empty')} />
      ) : (
        // Two cards a row once the content area (not the window: the menu takes room) is wide enough.
        <SimpleGrid type="container" cols={{ base: 1, '720px': 2 }} spacing="md" maw={1280} data-testid="modules-grid">
          {modules.data.map((m) => (
            <ModuleCard key={m.code} module={m} />
          ))}
        </SimpleGrid>
      )}
      <InstalledModules />
      <LocalNetworkCard />
    </Stack>
  )
}
