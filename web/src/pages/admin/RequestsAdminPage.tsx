import { Alert, Badge, Button, Card, Checkbox, CloseButton, Group, Loader, Modal, Pagination, ScrollArea, SegmentedControl, Select, Stack, Table, Tabs, Text, TextInput, Tooltip } from '@mantine/core'
import { useDebouncedValue } from '@mantine/hooks'
import { IconBriefcase, IconColumns, IconCopy, IconList, IconPlus, IconSearch, IconSettings, IconTool, IconX } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate, useSearchParams } from 'react-router'
import { useBoardRequests, useRequestCatalog, type RequestCatalog, type RequestFilter, type RequestItem } from '../../api/requests'
import { EmptyState } from '../../components/EmptyState'
import { PageHeader } from '../../components/PageHeader'
import { PageLink } from '../../components/PageLink'
import { RequestForm } from '../../components/requests/RequestForm'
import { CategoryIcon, DueBadge, StateBadge, UrgencyBadge } from '../../components/requests/parts'
import { ProjectBadge, ProjectModals } from '../../components/requests/ProjectLink'
import { boardColumns, isFinal, placeText, processOf } from '../../lib/requests'
import { errorText } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'
import { useCan } from '../../lib/permissions'
import { ModuleGate } from './ModuleOff'
import { RequestSetupTab } from './RequestSetupTab'

const pageSize = 50

function useLookup(catalog: RequestCatalog | undefined) {
  const cat = (id: number) => catalog?.categories.find((c) => c.id === id)
  const urg = (id: number) => catalog?.urgencies.find((u) => u.id === id)
  return { cat, urg }
}

/** "+N": how many duplicates were merged into a request (they are not on the board themselves). */
function DuplicatesBadge({ n }: { n: number }) {
  const { t } = useTranslation()
  if (!n) return null
  return (
    <Tooltip label={t('requests.board.duplicatesHint', { count: n })}>
      <Badge size="sm" variant="light" color="grape" leftSection={<IconCopy size={12} />} style={{ flexShrink: 0 }} data-testid="duplicates-badge">
        {t('requests.board.duplicates', { count: n })}
      </Badge>
    </Tooltip>
  )
}

/** The board as a table: newest first, each row opens the request. */
function RequestTable({ items, catalog, selected, onSelect }: {
  items: RequestItem[]; catalog: RequestCatalog | undefined
  /** The dispatcher's selection for "Move to a project" and "Create a project"; absent: no checkboxes. */
  selected?: Map<number, RequestItem>; onSelect?(s: Map<number, RequestItem>): void
}) {
  const { t, i18n } = useTranslation()
  const { cat, urg } = useLookup(catalog)
  const selectable = items.filter((r) => !isFinal(processOf(catalog, r), r.state))
  const all = selectable.length > 0 && selectable.every((r) => selected?.has(r.id))
  const toggle = (r: RequestItem, on: boolean) => {
    if (!selected || !onSelect) return
    const next = new Map(selected)
    if (on) next.set(r.id, r)
    else next.delete(r.id)
    onSelect(next)
  }
  return (
    <Card withBorder p={0}>
      <Table.ScrollContainer minWidth={760}>
        <Table striped highlightOnHover>
          <Table.Thead>
            <Table.Tr>
              {selected && (
                <Table.Th w={36}>
                  <Checkbox aria-label={t('requests.board.selectAll')} checked={all} indeterminate={!all && selected.size > 0}
                    onChange={(e) => onSelect?.(e.currentTarget.checked ? new Map(selectable.map((r) => [r.id, r])) : new Map())} />
                </Table.Th>
              )}
              <Table.Th>№</Table.Th>
              <Table.Th>{t('requests.board.request')}</Table.Th>
              <Table.Th>{t('requests.board.place')}</Table.Th>
              <Table.Th>{t('requests.board.urgency')}</Table.Th>
              <Table.Th>{t('requests.board.state')}</Table.Th>
              <Table.Th>{t('requests.board.filed')}</Table.Th>
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {items.map((r) => (
              <Table.Tr key={r.id} data-testid={`request-${r.id}`} bg={selected?.has(r.id) ? 'var(--mantine-primary-color-light)' : undefined}>
                {selected && (
                  <Table.Td>
                    {!isFinal(processOf(catalog, r), r.state) && (
                      <Checkbox aria-label={t('requests.board.select', { number: r.number })} checked={selected.has(r.id)} onChange={(e) => toggle(r, e.currentTarget.checked)} />
                    )}
                  </Table.Td>
                )}
                <Table.Td><Text size="sm" c="dimmed">{r.number}</Text></Table.Td>
                <Table.Td>
                  <Group gap={8} wrap="nowrap">
                    <CategoryIcon icon={cat(r.categoryId)?.icon ?? 'other'} />
                    <Stack gap={0} style={{ minWidth: 0 }}>
                      <Group gap={6} wrap="nowrap">
                        <PageLink to={`/admin/requests/${r.id}`} fw={500}>{r.title}</PageLink>
                        <DuplicatesBadge n={r.duplicates} />
                        <ProjectBadge project={r.project} />
                      </Group>
                      <Text size="xs" c="dimmed">{cat(r.categoryId)?.name}{r.callerName ? ` · ${t('requests.board.call')}` : ''}</Text>
                    </Stack>
                  </Group>
                </Table.Td>
                <Table.Td><Text size="sm">{placeText(t, r.place)}</Text></Table.Td>
                <Table.Td><UrgencyBadge u={urg(r.urgencyId)} /></Table.Td>
                <Table.Td><Stack gap={4} align="flex-start"><StateBadge p={processOf(catalog, r)} state={r.state} /><DueBadge due={r.due} /></Stack></Table.Td>
                <Table.Td><Text size="sm" style={{ whiteSpace: 'nowrap' }}>{formatDateTime(r.createdAt, i18n.language)}</Text></Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
    </Card>
  )
}

/** The board as columns, one per open step of the process. */
function RequestColumns({ items, catalog }: { items: RequestItem[]; catalog: RequestCatalog }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { cat, urg } = useLookup(catalog)
  const columns = boardColumns(catalog)
  return (
    <ScrollArea type="auto" offsetScrollbars>
      <Group align="flex-start" wrap="nowrap" gap="sm">
        {columns.map((n) => {
          const list = items.filter((r) => r.state === n.id)
          return (
            <Card key={n.id} withBorder bg="var(--mantine-color-default-hover)" w={240} p="xs" style={{ flex: '0 0 240px' }} data-testid={`column-${n.id}`}>
              <Group justify="space-between" mb="xs" px={4}>
                <StateBadge p={n.p} state={n.id} />
                <Badge variant="default" size="sm">{list.length}</Badge>
              </Group>
              <Stack gap="xs">
                {list.map((r) => (
                  <Card key={r.id} withBorder p="xs" data-clickable onClick={() => void navigate(`/admin/requests/${r.id}`)}>
                    <Group gap={6} wrap="nowrap" mb={4}>
                      <CategoryIcon icon={cat(r.categoryId)?.icon ?? 'other'} size={16} />
                      <Text size="xs" c="dimmed">№{r.number} · {cat(r.categoryId)?.name}</Text>
                    </Group>
                    <Text size="sm" fw={500} lineClamp={2}>{r.title}</Text>
                    <Text size="xs" c="dimmed" mt={2}>{placeText(t, r.place)}</Text>
                    <Group gap={4} mt={6}><UrgencyBadge u={urg(r.urgencyId)} /><DueBadge due={r.due} /><DuplicatesBadge n={r.duplicates} /><ProjectBadge project={r.project} />
                      {r.assignees.length > 0 && <Badge size="sm" variant="default">{t('requests.board.assigned', { count: r.assignees.length })}</Badge>}
                    </Group>
                  </Card>
                ))}
                {list.length === 0 && <Text size="xs" c="dimmed" ta="center" py="sm">{t('requests.board.columnEmpty')}</Text>}
              </Stack>
            </Card>
          )
        })}
      </Group>
    </ScrollArea>
  )
}

/** What the dispatcher does with the selected requests: move them into a project, or make a new one of them. */
function SelectionBar({ selected, onClear }: { selected: Map<number, RequestItem>; onClear(): void }) {
  const { t } = useTranslation()
  const [mode, setMode] = useState<'link' | 'new' | null>(null)
  if (selected.size === 0) return null
  const requests = [...selected.values()]
  return (
    <Card withBorder p="xs" bg="var(--mantine-primary-color-light)" data-testid="selection-bar" style={{ position: 'sticky', top: 0, zIndex: 2 }}>
      <Group justify="space-between" gap="xs">
        <Text size="sm" fw={600} px={4}>{t('requests.board.selected', { count: selected.size })}</Text>
        <Group gap="xs">
          <Button size="xs" leftSection={<IconBriefcase size={14} />} onClick={() => setMode('link')} data-testid="selection-to-project">{t('requests.project.button')}</Button>
          <Button size="xs" variant="default" leftSection={<IconPlus size={14} />} onClick={() => setMode('new')} data-testid="selection-new-project">{t('requests.board.newProject')}</Button>
          <Button size="xs" variant="subtle" color="gray" leftSection={<IconX size={14} />} onClick={onClear}>{t('requests.board.clear')}</Button>
        </Group>
      </Group>
      <ProjectModals requests={requests} mode={mode} onClose={() => setMode(null)} onDone={onClear} />
    </Card>
  )
}

function Board() {
  const { t } = useTranslation()
  const mayDispatch = useCan('requests.dispatch')
  const [selected, setSelected] = useState<Map<number, RequestItem>>(new Map())
  const catalog = useRequestCatalog()
  const [typed, setTyped] = useState('')
  const [q] = useDebouncedValue(typed.trim(), 250)
  const [view, setView] = useState<'list' | 'columns'>('list')
  const [open, setOpen] = useState<'open' | 'closed' | 'all'>('open')
  const [categoryId, setCategoryId] = useState<string | null>(null)
  const [urgencyId, setUrgencyId] = useState<string | null>(null)
  const [mine, setMine] = useState(false)
  const [overdue, setOverdue] = useState(false)
  const [page, setPage] = useState(1)
  const columns = view === 'columns'
  const f: RequestFilter = {
    q: q || undefined, open: columns || overdue ? true : open === 'all' ? undefined : open === 'open',
    categoryId: categoryId ? Number(categoryId) : undefined, urgencyId: urgencyId ? Number(urgencyId) : undefined,
    assignee: mine ? 'me' : undefined, overdue: overdue || undefined, limit: columns ? 200 : pageSize, offset: columns ? 0 : (page - 1) * pageSize,
  }
  const list = useBoardRequests(f)
  const late = useBoardRequests({ open: true, overdue: true, limit: 1 }).data?.total ?? 0
  const total = list.data?.total ?? 0
  const reset = () => setPage(1)
  return (
    <Stack>
      <Group justify="space-between" wrap="wrap" gap="xs">
        <Group gap="xs" wrap="wrap">
          <SegmentedControl value={view} onChange={(v) => setView(v as typeof view)} aria-label={t('requests.board.view')}
            data={[{ value: 'list', label: <IconList size={16} aria-label={t('requests.board.list')} /> },
              { value: 'columns', label: <IconColumns size={16} aria-label={t('requests.board.columns')} /> }]} />
          <TextInput leftSection={<IconSearch size={16} />} placeholder={t('requests.board.search')} value={typed} w={200}
            onChange={(e) => { setTyped(e.currentTarget.value); reset() }}
            rightSection={typed && <CloseButton size="sm" aria-label={t('common.close')} onClick={() => setTyped('')} />} />
          {!columns && !overdue && <SegmentedControl value={open} onChange={(v) => { setOpen(v as typeof open); reset() }}
            data={[{ value: 'open', label: t('requests.board.open') }, { value: 'closed', label: t('requests.board.closed') }, { value: 'all', label: t('requests.board.all') }]} />}
          <Select placeholder={t('requests.board.category')} clearable value={categoryId} onChange={(v) => { setCategoryId(v); reset() }} w={180}
            data={(catalog.data?.categories ?? []).map((c) => ({ value: String(c.id), label: c.name }))} />
          <Select placeholder={t('requests.board.urgency')} clearable value={urgencyId} onChange={(v) => { setUrgencyId(v); reset() }} w={150}
            data={(catalog.data?.urgencies ?? []).map((u) => ({ value: String(u.id), label: u.name }))} />
          <Checkbox label={t('requests.board.mine')} checked={mine} onChange={(e) => { setMine(e.currentTarget.checked); reset() }} />
          {(late > 0 || overdue) && <Checkbox color="red" checked={overdue} onChange={(e) => { setOverdue(e.currentTarget.checked); reset() }} data-testid="overdue-filter"
            label={<Group gap={6} wrap="nowrap">{t('requests.board.overdue')}<Badge size="sm" color="red" variant={late > 0 ? 'filled' : 'default'}>{late}</Badge></Group>} />}
        </Group>
      </Group>
      {!columns && <SelectionBar selected={selected} onClear={() => setSelected(new Map())} />}
      {(list.isPending || catalog.isPending) && <Loader />}
      {list.isError && <Alert color="red">{errorText(t, list.error)}</Alert>}
      {list.data && catalog.data && (columns ? <RequestColumns items={list.data.items.filter((r) => !isFinal(processOf(catalog.data, r), r.state))} catalog={catalog.data} />
        : list.data.items.length === 0 ? <EmptyState icon={IconTool} title={q ? t('requests.board.noMatch') : t('requests.board.empty')} hint={t('requests.board.emptyHint')} />
          : <RequestTable items={list.data.items} catalog={catalog.data} selected={mayDispatch ? selected : undefined} onSelect={setSelected} />)}
      {!columns && total > pageSize && <Pagination total={Math.ceil(total / pageSize)} value={page} onChange={setPage} />}
    </Stack>
  )
}

const tabs = ['board', 'setup'] as const
type Tab = (typeof tabs)[number]

/** Requests in the panel: the board, the dispatcher's intake, and the setup. */
export function RequestsAdminPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [params, setParams] = useSearchParams()
  const mayWork = useCan('requests.work')
  const maySetup = useCan('requests.manage')
  const mayFile = useCan('requests.file_for')
  const allowed = tabs.filter((x) => (x === 'board' ? mayWork : maySetup))
  const tab: Tab = allowed.find((x) => x === params.get('tab')) ?? allowed[0] ?? 'board'
  const [intake, setIntake] = useState(false)
  const catalog = useRequestCatalog(mayFile)
  return (
    <Stack>
      <PageHeader icon={IconTool} title={t('requests.admin.title')} description={t('requests.admin.description')}
        actions={mayFile && <Button leftSection={<IconPlus size={16} />} onClick={() => setIntake(true)} data-testid="intake">{t('requests.admin.intake')}</Button>} />
      <ModuleGate code="requests">
        <Tabs value={tab} onChange={(v) => setParams({ tab: v ?? 'board' }, { replace: true })} keepMounted={false}>
          <Tabs.List mb="lg">
            {mayWork && <Tabs.Tab value="board" leftSection={<IconList size={16} />}>{t('requests.admin.tabs.board')}</Tabs.Tab>}
            {maySetup && <Tabs.Tab value="setup" leftSection={<IconSettings size={16} />}>{t('requests.admin.tabs.setup')}</Tabs.Tab>}
          </Tabs.List>
          <Tabs.Panel value="board"><Board /></Tabs.Panel>
          <Tabs.Panel value="setup"><RequestSetupTab /></Tabs.Panel>
        </Tabs>
      </ModuleGate>
      <Modal opened={intake} onClose={() => setIntake(false)} title={t('requests.admin.intakeTitle')} size="lg">
        {intake && catalog.data && <RequestForm catalog={catalog.data} staff onCancel={() => setIntake(false)}
          onDone={(r) => { setIntake(false); void navigate(`/admin/requests/${r.id}`) }} />}
        {intake && catalog.isPending && <Loader />}
      </Modal>
    </Stack>
  )
}
