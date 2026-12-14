import { Alert, Button, Card, Code, Group, List, Loader, Stack, Tabs, Text } from '@mantine/core'
import { IconGavel, IconHistory, IconMessageReport, IconPlus, IconSettings, IconShieldCheck } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'
import { useModuleEnabled } from '../../api/modules'
import { useState } from 'react'
import { useAppealCount, usePenalties } from '../../api/penalties'
import { CountBadge } from '../../components/CountBadge'
import { EmptyState } from '../../components/EmptyState'
import { PageHeader } from '../../components/PageHeader'
import { errorText } from '../../lib/errors'
import { ModuleGate } from './ModuleOff'
import { PenaltiesSettings } from './PenaltiesSettings'
import { PenaltyAppeals } from './PenaltyAppeals'
import { PenaltyPager } from './PenaltyPager'
import { PenaltyTable } from './PenaltyTable'
import { useCan } from '../../lib/permissions'

type Tab = 'active' | 'history' | 'appeals' | 'settings'

const tabs: readonly Tab[] = ['active', 'history', 'appeals', 'settings']

const commands = ['/mute 24h', '/media 2h', '/ban 7d', '/kick', '/warn', '/del', '/purge 6', '/lift']

/** How penalties are given in phase 1: by replying in the chat. */
function HowTo() {
  const { t } = useTranslation()
  return (
    <Card withBorder padding="md" maw={720}>
      <Stack gap="xs">
        <Text fw={600}>{t('admin.penalties.howTo.title')}</Text>
        <Text size="sm">{t('admin.penalties.howTo.text')}</Text>
        <List size="sm" spacing={4}>
          {commands.map((c) => (
            <List.Item key={c}>
              <Code>{c}</Code> — {t(`admin.penalties.howTo.cmd.${c.slice(1).split(' ')[0]}`)}
            </List.Item>
          ))}
        </List>
        <Text size="xs" c="dimmed">{t('admin.penalties.howTo.rights')}</Text>
      </Stack>
    </Card>
  )
}

function ListTab({ active }: { active: boolean }) {
  const { t } = useTranslation()
  const [page, setPage] = useState(1)
  const q = usePenalties(active, page)
  if (q.isPending) return <Loader />
  if (q.isError) return <Alert color="red">{errorText(t, q.error)}</Alert>
  if (q.data.items.length === 0) {
    return (
      <Stack>
        <EmptyState icon={IconShieldCheck} title={t(active ? 'admin.penalties.empty.title' : 'admin.penalties.empty.history')} />
        {active && <HowTo />}
      </Stack>
    )
  }
  return (
    <Stack gap={0}>
      <PenaltyTable items={q.data.items} canLift />
      <PenaltyPager total={q.data.total} page={page} onChange={setPage} />
    </Stack>
  )
}

/** The Active tab label, with how many penalties are in force now (page 1 of the list, shared with the tab). */
function ActiveLabel() {
  const { t } = useTranslation()
  const n = usePenalties(true, 1).data?.total ?? 0
  return (
    <Group gap={6} wrap="nowrap">
      {t('admin.penalties.tabs.active')}
      {n > 0 && <CountBadge size="sm" variant="light" n={n} data-testid="penalties-active-count" />}
    </Group>
  )
}

/** The Appeals tab label, with how many wait for a decision. */
function AppealsLabel() {
  const { t } = useTranslation()
  const open = useAppealCount().data ?? 0
  return (
    <Group gap={6} wrap="nowrap">
      {t('admin.penalties.tabs.appeals')}
      {open > 0 && <CountBadge size="sm" color="yellow" variant="filled" n={open} />}
    </Group>
  )
}

/** The penalties module's admin page: active penalties, the history, appeals and settings. */
export function PenaltiesPage() {
  const { t } = useTranslation()
  const [params, setParams] = useSearchParams()
  const raw = params.get('tab')
  const maySettings = useCan('penalties.manage') // GET/PUT /admin/penalties/settings
  const tab: Tab = tabs.find((x) => x === raw && (maySettings || x !== 'settings')) ?? 'active'
  const on = useModuleEnabled('penalties') === true
  return (
    <Stack>
      <PageHeader icon={IconGavel} title={t('admin.penalties.title')} description={t('admin.penalties.description')}
        actions={on && (
          <Button component={Link} to="/admin/modules/penalties/new" leftSection={<IconPlus size={16} />}>
            {t('admin.penalties.issue.new')}
          </Button>
        )} />
      <ModuleGate code="penalties">
        <Tabs value={tab} onChange={(v) => setParams({ tab: v ?? 'active' }, { replace: true })} keepMounted={false}>
          <Tabs.List mb="lg">
            <Tabs.Tab value="active" leftSection={<IconGavel size={16} />}><ActiveLabel /></Tabs.Tab>
            <Tabs.Tab value="history" leftSection={<IconHistory size={16} />}>{t('admin.penalties.tabs.history')}</Tabs.Tab>
            <Tabs.Tab value="appeals" leftSection={<IconMessageReport size={16} />}><AppealsLabel /></Tabs.Tab>
            {maySettings && <Tabs.Tab value="settings" leftSection={<IconSettings size={16} />}>{t('admin.penalties.settings.tab')}</Tabs.Tab>}
          </Tabs.List>
          <Tabs.Panel value="active">
            <ListTab active />
          </Tabs.Panel>
          <Tabs.Panel value="history">
            <ListTab active={false} />
          </Tabs.Panel>
          <Tabs.Panel value="appeals">
            <PenaltyAppeals />
          </Tabs.Panel>
          <Tabs.Panel value="settings">
            <PenaltiesSettings />
          </Tabs.Panel>
        </Tabs>
      </ModuleGate>
    </Stack>
  )
}
