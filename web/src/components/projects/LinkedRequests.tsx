import { ActionIcon, Alert, Badge, Button, Card, Group, Select, Stack, Text, Title, Tooltip } from '@mantine/core'
import { useDebouncedValue } from '@mantine/hooks'
import { IconBriefcaseOff, IconPlus, IconTool } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { isFinished, type LinkedRequest, type Project } from '../../api/projects'
import { useLinkRequests, useUnlinkProject } from '../../api/requestProjects'
import { useBoardRequests, useRequestCatalog } from '../../api/requests'
import { errorText } from '../../lib/errors'
import { isFinal, placeText, processOf } from '../../lib/requests'
import { CountBadge } from '../CountBadge'
import { PageLink } from '../PageLink'
import { StateBadge } from '../requests/parts'

// A project's side of #459: the residents' requests it leads. The team that works requests sees the list, links more
// and takes one out; everyone else sees only how many there are (ProjectRequestsCount).

function Row({ r, p, stage }: { r: LinkedRequest; p: Project; stage?: string }) {
  const { t } = useTranslation()
  const catalog = useRequestCatalog()
  const unlink = useUnlinkProject(r.id)
  return (
    <Stack gap={2} py={6} style={{ borderTop: '1px solid var(--mantine-color-default-border)' }} data-testid={`linked-${r.id}`}>
      <Group justify="space-between" gap="xs" wrap="nowrap">
        <Group gap={8} wrap="nowrap" style={{ minWidth: 0 }}>
          <Text size="sm" c="dimmed">№{r.number}</Text>
          <PageLink to={`/admin/requests/${r.id}`} size="sm" fw={500} lineClamp={1}>{r.title}</PageLink>
          {r.duplicates > 0 && <Badge size="sm" variant="light" color="grape" tt="none">+{r.duplicates}</Badge>}
        </Group>
        <Group gap={6} wrap="nowrap">
          <StateBadge p={processOf(catalog.data, r)} state={r.state} />
          {!isFinished(p.status) && (
            <Tooltip label={t('projects.requests.unlink', { number: r.number })}>
              <ActionIcon variant="subtle" color="gray" size="sm" aria-label={t('projects.requests.unlink', { number: r.number })}
                loading={unlink.isPending} onClick={() => unlink.mutate()}><IconBriefcaseOff size={14} /></ActionIcon>
            </Tooltip>
          )}
        </Group>
      </Group>
      <Text size="xs" c="dimmed">{[placeText(t, r.place), stage].filter(Boolean).join(' · ')}</Text>
      {unlink.error && <Alert color="red">{errorText(t, unlink.error)}</Alert>}
    </Stack>
  )
}

/** Pick an open request by number or words and move it into the project. */
function AddRequest({ p, onDone }: { p: Project; onDone(): void }) {
  const { t } = useTranslation()
  const [typed, setTyped] = useState('')
  const [q] = useDebouncedValue(typed.trim(), 250)
  const list = useBoardRequests(q ? { q, open: true, limit: 20 } : { open: true, limit: 50 })
  const catalog = useRequestCatalog()
  const link = useLinkRequests()
  const linked = new Set((p.requests?.items ?? []).map((r) => r.id))
  const items = (list.data?.items ?? []).filter((r) => !linked.has(r.id) && !r.duplicateOf && !isFinal(processOf(catalog.data, r), r.state))
  return (
    <Stack gap="xs">
      <Select placeholder={t('requests.merge.search')} searchable data-autofocus searchValue={typed} onSearchChange={setTyped} value={null}
        filter={({ options }) => options} nothingFoundMessage={list.isFetching ? t('common.loading') : t('requests.merge.none')}
        data={items.map((r) => ({ value: String(r.id), label: `№${r.number} · ${r.title} · ${placeText(t, r.place)}` }))}
        onChange={(v) => v && link.mutate({ projectId: p.id, stageId: null, requestIds: [Number(v)] }, { onSuccess: onDone })} />
      {link.error && <Alert color="red">{errorText(t, link.error)}</Alert>}
    </Stack>
  )
}

/** On the project's page in the panel: the requests it leads, for those who work requests. */
export function LinkedRequestsCard({ p }: { p: Project }) {
  const { t } = useTranslation()
  const [adding, setAdding] = useState(false)
  const items = p.requests?.items
  if (!items) return null
  const stageTitle = (id: number | null) => (id ? p.stages.find((s) => s.id === id)?.title : undefined)
  return (
    <Card withBorder data-testid="project-requests">
      <Stack gap="sm">
        <Group justify="space-between" gap="xs">
          <Group gap={8}><IconTool size={18} /><Title order={3} size="h4">{t('projects.requests.title')}</Title><CountBadge n={items.length} size="sm" variant="light" /></Group>
          {!isFinished(p.status) && !adding && (
            <Button size="xs" variant="light" leftSection={<IconPlus size={14} />} onClick={() => setAdding(true)}>{t('projects.requests.add')}</Button>
          )}
        </Group>
        <Text size="sm" c="dimmed">{t('projects.requests.hint')}</Text>
        {adding && <AddRequest p={p} onDone={() => setAdding(false)} />}
        {items.length === 0 ? <Text size="sm" c="dimmed">{t('projects.requests.none')}</Text> : (
          <Stack gap={0}>{items.map((r) => <Row key={r.id} r={r} p={p} stage={stageTitle(r.stageId)} />)}</Stack>
        )}
      </Stack>
    </Card>
  )
}
