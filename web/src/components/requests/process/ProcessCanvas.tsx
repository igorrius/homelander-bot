import { Badge, Group, Text, useComputedColorScheme } from '@mantine/core'
import {
  Background, Controls, Handle, MarkerType, Position, ReactFlow, applyNodeChanges,
  type Connection, type Edge, type Node, type NodeChange, type NodeProps,
} from '@xyflow/react'
import '@xyflow/react/dist/style.css'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { pickText } from '../../../api/installedModules'
import type { Process, ProcessProblem } from '../../../api/requests'

/** The canvas's stand-in for "from any step that is not final" ("*"): a small node edges start from. */
export const anyNode = '__any'

type StepData = { label: string; kind: string; problem: boolean; isAny?: boolean; kindLabel: string }

function StepNode({ data, selected }: NodeProps<Node<StepData>>) {
  const border = data.problem ? 'var(--mantine-color-orange-6)' : selected ? 'var(--mantine-color-blue-6)'
    : data.kind === 'start' ? 'var(--mantine-color-teal-6)' : 'var(--mantine-color-default-border)'
  return (
    <div style={{
      minWidth: data.isAny ? 120 : 150, padding: '8px 12px', borderRadius: data.kind === 'final' ? 24 : 8,
      border: `2px ${data.isAny ? 'dashed' : 'solid'} ${border}`, background: data.isAny ? 'transparent' : 'var(--mantine-color-body)',
      boxShadow: selected ? '0 0 0 3px var(--mantine-color-blue-light)' : undefined,
    }}>
      {!data.isAny && <Handle type="target" position={Position.Left} />}
      <Text size="sm" fw={600} ta="center" c={data.isAny ? 'dimmed' : undefined}>{data.label}</Text>
      {data.kindLabel && <Text size="xs" c="dimmed" ta="center">{data.kindLabel}</Text>}
      {data.kind !== 'final' && <Handle type="source" position={Position.Right} />}
    </div>
  )
}

const nodeTypes = { step: StepNode }

/**
 * The process on a canvas: drag steps, draw a transition from a step's right handle to another step, click a step or a
 * transition to edit it in the side panel. Positions go back into the graph.
 */
export function ProcessCanvas({ g, problems, selected, onSelect, onChange, onConnect }: {
  g: Process; problems: ProcessProblem[]; selected: { node?: string; edge?: string } | null
  onSelect(s: { node?: string; edge?: string } | null): void; onChange(g: Process): void; onConnect(from: string, to: string): void
}) {
  const { t, i18n } = useTranslation()
  const scheme = useComputedColorScheme('light')
  const lang = i18n.language
  const hasAny = g.edges.some((e) => e.from === '*')
  const anyPos = useMemo(() => {
    const ys = g.nodes.map((n) => n.y ?? 0)
    const xs = g.nodes.map((n) => n.x ?? 0)
    return { x: Math.min(0, ...xs), y: Math.max(0, ...ys) + 160 }
  }, [g.nodes])
  const nodes: Node<StepData>[] = [
    ...g.nodes.map((n) => ({
      id: n.id, type: 'step', position: { x: n.x ?? 0, y: n.y ?? 0 }, selected: selected?.node === n.id,
      data: { label: pickText(n.name, lang) || n.id, kind: n.kind || 'normal', problem: problems.some((p) => p.node === n.id),
        kindLabel: n.kind === 'start' || n.kind === 'final' ? t(`requests.process.kinds.${n.kind}`) : '' },
    })),
    ...(hasAny ? [{ id: anyNode, type: 'step', position: anyPos, draggable: false, selectable: false,
      data: { label: t('requests.process.anyNode'), kind: 'normal', problem: false, isAny: true, kindLabel: '' } }] : []),
  ]
  const edges: Edge[] = g.edges.map((e) => {
    const bad = problems.some((p) => p.edge === e.id)
    const color = bad ? 'var(--mantine-color-orange-6)' : e.approvals ? 'var(--mantine-color-violet-6)' : e.from === '*' ? 'var(--mantine-color-gray-5)' : undefined
    return {
      id: e.id, source: e.from === '*' ? anyNode : e.from, target: e.to, selected: selected?.edge === e.id, type: 'smoothstep',
      label: (e.approvals ? '⚖ ' : '') + (e.when?.length ? '⑂ ' : '') + (pickText(e.label, lang) || e.id),
      markerEnd: { type: MarkerType.ArrowClosed, color }, animated: !!e.approvals,
      style: { stroke: color, strokeWidth: selected?.edge === e.id ? 3 : 1.5, strokeDasharray: e.from === '*' ? '6 4' : undefined },
      labelStyle: { fontSize: 12, fontWeight: 500 }, labelBgPadding: [6, 3] as [number, number], labelBgBorderRadius: 4,
    }
  })
  const onNodesChange = (changes: NodeChange<Node<StepData>>[]) => {
    const moved = applyNodeChanges(changes.filter((c) => c.type === 'position'), nodes)
    if (!changes.some((c) => c.type === 'position')) return
    onChange({ ...g, nodes: g.nodes.map((n) => {
      const m = moved.find((x) => x.id === n.id)
      return m ? { ...n, x: Math.round(m.position.x), y: Math.round(m.position.y) } : n
    }) })
  }
  return (
    <div style={{ height: '100%', width: '100%' }} data-testid="process-canvas">
      <ReactFlow nodes={nodes} edges={edges} nodeTypes={nodeTypes} onNodesChange={onNodesChange} fitView fitViewOptions={{ padding: 0.08, maxZoom: 1 }} colorMode={scheme}
        onNodeClick={(_, n) => n.id !== anyNode && onSelect({ node: n.id })} onEdgeClick={(_, e) => onSelect({ edge: e.id })}
        onPaneClick={() => onSelect(null)} deleteKeyCode={null}
        onConnect={(c: Connection) => c.source && c.target && c.source !== c.target && onConnect(c.source === anyNode ? '*' : c.source, c.target)}>
        <Background gap={20} />
        <Controls showInteractive={false} />
      </ReactFlow>
    </div>
  )
}

/** The canvas's legend: what the edge marks mean. */
export function CanvasLegend() {
  const { t } = useTranslation()
  return (
    <Group gap="md">
      <Text size="xs" c="dimmed">⚖ {t('requests.process.legendVote')}</Text>
      <Text size="xs" c="dimmed">⑂ {t('requests.process.legendCondition')}</Text>
      <Badge size="xs" variant="outline" color="gray">{t('requests.process.legendAny')}</Badge>
    </Group>
  )
}
