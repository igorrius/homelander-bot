import { Accordion, Alert, Badge, Button, Card, Checkbox, Drawer, Grid, Group, Loader, Menu, Modal, Select, Stack, Table, Text } from '@mantine/core'
import { useHotkeys, useMediaQuery } from '@mantine/hooks'
import { IconArrowRight, IconChevronDown, IconDeviceFloppy, IconHistory, IconPlus, IconRoute, IconSend, IconTrash } from '@tabler/icons-react'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate, useParams } from 'react-router'
import { pickText } from '../../api/installedModules'
import {
  useDiscardDraft, useDraftFromVersion, useProcess, usePublishPreview, usePublishProcess, useRequestSetup, useSaveProcess, useValidateProcess,
  type Process, type ProcessInfo, type ProcessProblem,
} from '../../api/requests'
import { useRoles } from '../../api/roles'
import { BackLink } from '../../components/BackLink'
import { PageHeader } from '../../components/PageHeader'
import { CanvasLegend, ProcessCanvas } from '../../components/requests/process/ProcessCanvas'
import { EdgeForm, NodeForm, ProblemText } from '../../components/requests/process/ProcessForms'
import { autoLayout } from '../../components/requests/process/layout'
import { freshId, removeEdge, removeNode, renameNode, setKind, updateEdge, updateNode } from '../../components/requests/process/graph'
import { errorText } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'
import { ModuleGate } from './ModuleOff'

type Sel = { node?: string; edge?: string } | null

/** The side panel (or, on a phone, the drawer): the selected step's or transition's form. */
function Inspector({ g, sel, problems, onChange, onSelect }: {
  g: Process; sel: Sel; problems: ProcessProblem[]; onChange(g: Process): void; onSelect(s: Sel): void
}) {
  const { t } = useTranslation()
  const roles = useRoles()
  const setup = useRequestSetup()
  const node = sel?.node ? g.nodes.find((n) => n.id === sel.node) : undefined
  const edge = sel?.edge ? g.edges.find((e) => e.id === sel.edge) : undefined
  if (node) {
    return (
      <NodeForm key={node.id} g={g} node={node} problems={problems}
        onChange={(patch) => onChange('kind' in patch ? setKind(g, node.id, patch.kind) : updateNode(g, node.id, patch))}
        onRename={(id) => { onChange(renameNode(g, node.id, id)); onSelect({ node: id }) }}
        onRemove={() => { onChange(removeNode(g, node.id)); onSelect(null) }} />
    )
  }
  if (edge) {
    return (
      <EdgeForm key={edge.id} g={g} edge={edge} problems={problems} roles={roles.data ?? []}
        categories={setup.data?.categories ?? []} urgencies={setup.data?.urgencies ?? []}
        onChange={(patch) => onChange(updateEdge(g, edge.id, patch))}
        onRemove={() => { onChange(removeEdge(g, edge.id)); onSelect(null) }} />
    )
  }
  return <Text size="sm" c="dimmed">{t('requests.process.selectHint')}</Text>
}

/** What stops publishing, each line leading to its step or transition. Lives in the side panel so the canvas never moves. */
function ProblemList({ g, problems, onSelect }: { g: Process; problems: ProcessProblem[]; onSelect(s: Sel): void }) {
  const { t, i18n } = useTranslation()
  if (problems.length === 0) return null
  return (
    <Alert color="orange" title={t('requests.process.problemsTitle', { count: problems.length })} data-testid="problems">
      <Stack gap={2}>
        {problems.map((p, i) => (
          <Text key={i} size="sm" style={{ cursor: p.node || p.edge ? 'pointer' : undefined }}
            onClick={() => (p.node || p.edge) && onSelect(p.node ? { node: p.node } : { edge: p.edge })}>
            {p.node || p.edge ? <b>{pickText(g.nodes.find((n) => n.id === p.node)?.name, i18n.language) || pickText(g.edges.find((e) => e.id === p.edge)?.label, i18n.language) || p.node || p.edge}: </b> : null}
            <ProblemText p={p} />
          </Text>
        ))}
      </Stack>
    </Alert>
  )
}

/** On a phone: the steps as a list, each with the transitions that leave it; tapping one opens its form. */
function StepList({ g, problems, onSelect, onAddEdge }: { g: Process; problems: ProcessProblem[]; onSelect(s: Sel): void; onAddEdge(from: string): void }) {
  const { t, i18n } = useTranslation()
  const name = (id: string) => (id === '*' ? t('requests.process.anyNode') : pickText(g.nodes.find((n) => n.id === id)?.name, i18n.language) || id)
  const froms = [...g.nodes.map((n) => n.id), ...(g.edges.some((e) => e.from === '*') ? ['*'] : [])]
  return (
    <Accordion variant="contained" multiple data-testid="step-list">
      {froms.map((id) => {
        const n = g.nodes.find((x) => x.id === id)
        const bad = problems.some((p) => p.node === id || g.edges.some((e) => e.from === id && p.edge === e.id))
        return (
          <Accordion.Item key={id} value={id}>
            <Accordion.Control>
              <Group gap="xs">
                <Text size="sm" fw={600}>{name(id)}</Text>
                {n?.kind === 'start' && <Badge size="xs" color="teal" variant="light">{t('requests.process.kinds.start')}</Badge>}
                {n?.kind === 'final' && <Badge size="xs" color="gray" variant="light">{t('requests.process.kinds.final')}</Badge>}
                {bad && <Badge size="xs" color="orange">{t('requests.process.hasProblems')}</Badge>}
              </Group>
            </Accordion.Control>
            <Accordion.Panel>
              <Stack gap={6}>
                {n && <Button size="xs" variant="subtle" justify="flex-start" onClick={() => onSelect({ node: id })}>{t('requests.process.editNode')}</Button>}
                {g.edges.filter((e) => e.from === id).map((e) => (
                  <Card key={e.id} withBorder p="xs" style={{ cursor: 'pointer' }} onClick={() => onSelect({ edge: e.id })}>
                    <Group gap={6} wrap="nowrap">
                      <Text size="sm" fw={500}>{(e.approvals ? '⚖ ' : '') + (e.when?.length ? '⑂ ' : '') + (pickText(e.label, i18n.language) || e.id)}</Text>
                      <IconArrowRight size={14} /><Text size="sm" c="dimmed">{name(e.to)}</Text>
                    </Group>
                  </Card>
                ))}
                {n?.kind !== 'final' && <Button size="xs" variant="light" leftSection={<IconPlus size={14} />} onClick={() => onAddEdge(id)}>{t('requests.process.addEdge')}</Button>}
              </Stack>
            </Accordion.Panel>
          </Accordion.Item>
        )
      })}
    </Accordion>
  )
}

/** Publishing: the draft's problems, or where the open requests stand and whether to move them to the new version. */
function PublishForm({ info, onDone }: { info: ProcessInfo; onDone(): void }) {
  const { t, i18n } = useTranslation()
  const pv = usePublishPreview(info.key, true)
  const publish = usePublishProcess(info.key)
  const [migrate, setMigrate] = useState(true)
  const [mapping, setMapping] = useState<Record<string, string>>({})
  if (pv.isPending) return <Loader />
  if (pv.isError) return <Alert color="red">{errorText(t, pv.error)}</Alert>
  const p = pv.data
  const older = p.open.filter((o) => o.version !== p.version)
  const missing = [...new Set(older.filter((o) => o.missing).map((o) => o.state))]
  const draft = info.draft!
  const nodes = draft.nodes.map((n) => ({ value: n.id, label: pickText(n.name, i18n.language) || n.id }))
  const ready = p.problems.length === 0 && (!migrate || missing.every((s) => mapping[s]))
  return (
    <Stack>
      {p.problems.length > 0 ? (
        <Alert color="orange" title={t('requests.process.cantPublish')}>
          <Stack gap={2}>{p.problems.map((x, i) => <Text key={i} size="sm"><ProblemText p={x} /> {x.node || x.edge ? `(${x.node ?? x.edge})` : ''}</Text>)}</Stack>
        </Alert>
      ) : <Text size="sm">{t('requests.process.publishAs', { version: p.version })}</Text>}
      {older.length > 0 && p.problems.length === 0 && (
        <Stack gap="xs">
          <Checkbox label={t('requests.process.migrate', { count: older.reduce((a, o) => a + o.count, 0) })} description={t('requests.process.migrateHint')}
            checked={migrate} onChange={(e) => setMigrate(e.currentTarget.checked)} data-testid="migrate" />
          {migrate && (
            <Table withTableBorder>
              <Table.Thead><Table.Tr><Table.Th>{t('requests.process.oldStep')}</Table.Th><Table.Th>{t('requests.process.openCount')}</Table.Th><Table.Th>{t('requests.process.newStep')}</Table.Th></Table.Tr></Table.Thead>
              <Table.Tbody>
                {older.map((o) => (
                  <Table.Tr key={`${o.version}-${o.state}`}>
                    <Table.Td><Text size="sm">{o.state} <Text span size="xs" c="dimmed">v{o.version}</Text></Text></Table.Td>
                    <Table.Td>{o.count}</Table.Td>
                    <Table.Td>{o.missing ? (
                      <Select size="xs" required placeholder={t('requests.process.pickStep')} data={nodes} value={mapping[o.state] ?? null}
                        onChange={(x) => setMapping((m) => ({ ...m, [o.state]: x ?? '' }))} />
                    ) : <Text size="sm" c="dimmed">{t('requests.process.sameStep')}</Text>}</Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          )}
        </Stack>
      )}
      {publish.error && <Alert color="red">{errorText(t, publish.error)}</Alert>}
      <Group justify="flex-end">
        <Button variant="default" onClick={onDone}>{t('common.cancel')}</Button>
        <Button disabled={!ready} loading={publish.isPending} leftSection={<IconSend size={16} />} data-testid="publish-submit"
          onClick={() => publish.mutate({ migrate: migrate && older.length > 0, mapping }, { onSuccess: onDone })}>{t('requests.process.publish')}</Button>
      </Group>
    </Stack>
  )
}

function Editor({ info }: { info: ProcessInfo }) {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const narrow = useMediaQuery('(max-width: 62em)', false, { getInitialValueInEffect: false })
  const base = info.draft ?? info.published ?? { nodes: [], edges: [] }
  const [g, setG] = useState<Process>(base)
  // Undo and redo: whole graphs, at most 50 back.
  const [past, setPast] = useState<Process[]>([])
  const [future, setFuture] = useState<Process[]>([])
  const [fitKey, setFitKey] = useState(0)
  const [dirty, setDirty] = useState(false)
  const [sel, setSel] = useState<Sel>(null)
  const [problems, setProblems] = useState<ProcessProblem[]>([])
  const [publishing, setPublishing] = useState(false)
  const save = useSaveProcess()
  const discard = useDiscardDraft(info.key)
  const restore = useDraftFromVersion(info.key)
  const validate = useValidateProcess()
  const { mutate: check } = validate
  // The problems of what the editor opens with show at once.
  useEffect(() => {
    check(base, { onSuccess: (r) => setProblems(r.problems) })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [check])
  /** Replaces the canvas with a copy from the server (a restored version, or the published one after a discard). */
  const reset = (x: Process) => {
    setG(x); setDirty(false); setSel(null); setPast([]); setFuture([]); setFitKey((k) => k + 1)
    check(x, { onSuccess: (r) => setProblems(r.problems) })
  }
  // Typing a name is one step back, not one per letter: changes closer than a second apart share one undo step.
  const lastChange = useRef(0)
  const remember = (always = false) => {
    const now = Date.now()
    const merge = !always && now - lastChange.current < 1000
    lastChange.current = now
    if (merge) return
    setPast((p) => [...p.slice(-49), g]); setFuture([])
  }
  const change = (x: Process, always = false) => { remember(always); setG(x); setDirty(true) }
  const undo = () => {
    const prev = past.at(-1)
    if (!prev) return
    setPast(past.slice(0, -1)); setFuture((f) => [g, ...f]); setG(prev); setDirty(true)
  }
  const redo = () => {
    const next = future[0]
    if (!next) return
    setFuture(future.slice(1)); setPast((p) => [...p, g]); setG(next); setDirty(true)
  }
  useHotkeys([['mod+Z', undo], ['mod+shift+Z', redo], ['mod+Y', redo]])
  const tidy = (aspect: number) => { remember(true); setG(autoLayout(g, i18n.language, aspect)); setDirty(true); setFitKey((k) => k + 1) }
  const doSave = (then?: () => void) => save.mutate({ key: info.key, graph: g }, {
    onSuccess: (r) => { setProblems(r.problems); setDirty(false); then?.() },
  })
  /** A new step: where it was asked for on the canvas (on a phone, after the others), with a transition from `from`. */
  const addNode = (at?: { x: number; y: number }, from?: string) => {
    const id = freshId('step', g.nodes.map((n) => n.id))
    const pos = at ?? { x: Math.max(0, ...g.nodes.map((n) => n.x ?? 0)) + 300, y: 0 }
    const label = t('requests.process.newNode')
    let next: Process = { ...g, nodes: [...g.nodes, { id, name: { [i18n.language]: label }, x: pos.x, y: pos.y }] }
    if (from) {
      const eid = freshId('step', g.edges.map((e) => e.id))
      next = { ...next, edges: [...next.edges, { id: eid, from, to: id, who: ['permission:requests.dispatch'], label: { [i18n.language]: label } }] }
    }
    change(next, true)
    setSel({ node: id })
  }
  const addEdge = (from: string, to?: string) => {
    const id = freshId('step', g.edges.map((e) => e.id))
    const target = to ?? g.nodes.find((n) => n.id !== from)?.id ?? from
    const toName = pickText(g.nodes.find((n) => n.id === target)?.name, i18n.language)
    change({ ...g, edges: [...g.edges, { id, from, to: target, who: ['permission:requests.dispatch'], label: { [i18n.language]: toName || t('requests.process.newEdge') } }] }, true)
    setSel({ edge: id })
  }
  const name = pickText(info.name, i18n.language) || info.key
  const version = info.published?.version ?? 0
  return (
    <Stack>
      <PageHeader icon={IconRoute} title={name} description={t('requests.process.editorHint')}
        actions={
          <Group gap="xs">
            {narrow && <Button variant="default" leftSection={<IconPlus size={16} />} onClick={() => addNode()} data-testid="add-node">{t('requests.process.addNode')}</Button>}
            <Button variant="default" leftSection={<IconDeviceFloppy size={16} />} loading={save.isPending} disabled={!dirty} onClick={() => doSave()} data-testid="save-draft">
              {t('requests.process.saveDraft')}</Button>
            <Button leftSection={<IconSend size={16} />} disabled={!info.draft && !dirty} loading={save.isPending && publishing}
              onClick={() => (dirty ? doSave(() => setPublishing(true)) : setPublishing(true))} data-testid="publish">{t('requests.process.publish')}</Button>
            <Menu position="bottom-end">
              <Menu.Target><Button variant="subtle" rightSection={<IconChevronDown size={14} />} leftSection={<IconHistory size={16} />}>{t('requests.process.versions')}</Button></Menu.Target>
              <Menu.Dropdown>
                {info.versions.slice().reverse().map((v) => (
                  <Menu.Item key={v.version} onClick={() => restore.mutate(v.version, { onSuccess: (p) => p.draft && reset(p.draft) })} disabled={dirty}>
                    {t('requests.process.restore', { version: v.version })}{v.publishedAt ? ` · ${formatDateTime(v.publishedAt, i18n.language)}` : ''}
                  </Menu.Item>
                ))}
                {info.draft && <Menu.Divider />}
                {info.draft && <Menu.Item color="red" leftSection={<IconTrash size={14} />}
                  onClick={() => discard.mutate(undefined, { onSuccess: () => { if (!info.published) void navigate('/admin/requests?tab=setup'); else reset(info.published) } })}>
                  {info.published ? t('requests.process.discard') : t('requests.process.deleteNew')}</Menu.Item>}
              </Menu.Dropdown>
            </Menu>
          </Group>
        } />
      <Group gap="xs">
        {version > 0 ? <Badge variant="light" color="teal">{t('requests.process.publishedVersion', { version })}</Badge>
          : <Badge variant="light" color="gray">{t('requests.process.notPublished')}</Badge>}
        {(info.draft || dirty) && <Badge variant="light" color="yellow">{dirty ? t('requests.process.unsaved') : t('requests.process.draft')}</Badge>}
        {info.categories.length > 0 && <Text size="xs" c="dimmed">{t('requests.process.usedBy', { count: info.categories.length })}</Text>}
        {problems.length > 0 && (
          <Badge variant="light" color="orange" style={{ cursor: 'pointer' }} onClick={() => setSel(null)} data-testid="problems-badge">
            {t('requests.process.problemsShort', { count: problems.length })}</Badge>
        )}
      </Group>
      {(save.error || discard.error || restore.error) && <Alert color="red">{errorText(t, (save.error ?? discard.error ?? restore.error)!)}</Alert>}
      {narrow ? (
        <>
          <ProblemList g={g} problems={problems} onSelect={setSel} />
          <StepList g={g} problems={problems} onSelect={setSel} onAddEdge={(from) => addEdge(from)} />
          <Drawer opened={sel !== null} onClose={() => setSel(null)} position="bottom" size="90%" title={name}>
            <Inspector g={g} sel={sel} problems={problems} onChange={change} onSelect={setSel} />
          </Drawer>
        </>
      ) : (
        // One screen: the canvas and the side panel fill the window's height and scroll inside, so the page never jumps.
        <Grid gap="md">
          <Grid.Col span={8}>
            <Card withBorder p={0} h="calc(100dvh - 356px)" mih={480}>
              <ProcessCanvas g={g} problems={problems} selected={sel} onSelect={setSel}
                onMove={(x) => { setG(x); setDirty(true) }} onDragStart={() => remember(true)}
                onConnect={(a, b) => addEdge(a, b)} onAddNode={addNode} onLayout={tidy}
                onUndo={undo} onRedo={redo} canUndo={past.length > 0} canRedo={future.length > 0} fitKey={fitKey} />
            </Card>
            <Group mt={6} justify="space-between" wrap="nowrap" align="flex-start"><CanvasLegend /><Text size="xs" c="dimmed" ta="right">{t('requests.process.canvasHint')}</Text></Group>
          </Grid.Col>
          <Grid.Col span={4}>
            <Card withBorder h="calc(100dvh - 356px)" mih={480} style={{ overflowY: 'auto' }} data-testid="inspector">
              {sel ? <Inspector g={g} sel={sel} problems={problems} onChange={change} onSelect={setSel} /> : (
                <Stack>
                  <ProblemList g={g} problems={problems} onSelect={setSel} />
                  <Inspector g={g} sel={sel} problems={problems} onChange={change} onSelect={setSel} />
                </Stack>
              )}
            </Card>
          </Grid.Col>
        </Grid>
      )}
      <Modal opened={publishing} onClose={() => setPublishing(false)} title={t('requests.process.publishTitle', { name })} size="lg">
        {publishing && <PublishForm info={info} onDone={() => setPublishing(false)} />}
      </Modal>
    </Stack>
  )
}

/** A requests process on a canvas (a list on phones): its draft, publishing and versions. */
export function ProcessEditorPage() {
  const { t } = useTranslation()
  const key = useParams().key ?? ''
  const q = useProcess(key)
  return (
    <Stack>
      <BackLink to="/admin/requests?tab=setup">{t('requests.admin.tabs.setup')}</BackLink>
      <ModuleGate code="requests">
        {q.isPending ? <Loader /> : q.isError ? <Alert color="red">{errorText(t, q.error)}</Alert> : <Editor key={q.data.key} info={q.data} />}
      </ModuleGate>
    </Stack>
  )
}
