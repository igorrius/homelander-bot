import { ActionIcon, Badge, Button, Group, Text, Tooltip, useComputedColorScheme } from '@mantine/core'
import { IconArrowBackUp, IconArrowForwardUp, IconLayoutDistributeVertical, IconPlus } from '@tabler/icons-react'
import {
  Background, Controls, Handle, MarkerType, NodeChangeset, Panel, Position, ReactFlow, ReactFlowProvider, useReactFlow,
  type Connection, type Edge, type Node, type NodeProps, type OnConnectEnd, type OnNodesChange,
} from '@xyflow/react'
import '@xyflow/react/dist/style.css'
import { useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { pickText } from '../../../api/installedModules'
import type { Process, ProcessProblem } from '../../../api/requests'
import { anyNodePos } from './layout'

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
      {!data.isAny && sides.map((side) => <Handle key={`t-${side}`} id={`t-${side}`} type="target" position={side} className={`h-${side}`} />)}
      <Text size="sm" fw={600} ta="center" c={data.isAny ? 'dimmed' : undefined}>{data.label}</Text>
      {data.kindLabel && <Text size="xs" c="dimmed" ta="center">{data.kindLabel}</Text>}
      {data.kind !== 'final' && sides.map((side) => <Handle key={`s-${side}`} id={`s-${side}`} type="source" position={side} className={`h-${side}`} />)}
    </div>
  )
}

const nodeTypes = { step: StepNode }

// Every side has a handle, so a move can leave and arrive on the sides that face each other, whatever the layout.
const sides = [Position.Top, Position.Right, Position.Bottom, Position.Left]

/** The sides a move between two boxes uses: left/right when they sit side by side, top/bottom when one is above. */
function facing(a: { x: number; y: number }, b: { x: number; y: number }): [Position, Position] {
  const dx = b.x - a.x
  const dy = b.y - a.y
  if (Math.abs(dx) >= Math.abs(dy) * 1.2) return dx >= 0 ? [Position.Right, Position.Left] : [Position.Left, Position.Right]
  return dy >= 0 ? [Position.Bottom, Position.Top] : [Position.Top, Position.Bottom]
}

// The right-hand handle always shows (it is where a new move starts); the others appear on hover.
const handleCss = `
.process-flow .react-flow__handle { width: 9px; height: 9px; }
.process-flow .react-flow__handle:not(.h-right) { opacity: 0; transition: opacity .15s; }
.process-flow .react-flow__node:hover .react-flow__handle, .process-flow .react-flow__node.selected .react-flow__handle { opacity: 1; }
`

type Sel = { node?: string; edge?: string } | null

export type CanvasProps = {
  g: Process; problems: ProcessProblem[]; selected: Sel
  onSelect(s: Sel): void
  /** Positions changed while dragging (not recorded for undo: onDragStart records once). */
  onMove(g: Process): void
  onDragStart(): void
  onConnect(from: string, to: string): void
  /** A new step at a canvas position; with from, also a transition to it from that step. */
  onAddNode(at: { x: number; y: number }, from?: string): void
  /** Tidy up, for a canvas of this aspect (width / height). */
  onLayout(aspect: number): void
  onUndo(): void; onRedo(): void; canUndo: boolean; canRedo: boolean
  /** Bumped after a layout or a restore: the canvas fits the whole process in view again. */
  fitKey: number
}

/**
 * The process on a canvas: drag steps, draw a transition from a step's right handle to another step (or to an empty
 * spot, for a new step), click a step or a transition to edit it in the side panel. Positions go back into the graph.
 */
export function ProcessCanvas(props: CanvasProps) {
  return <ReactFlowProvider><Canvas {...props} /></ReactFlowProvider>
}

function Canvas({ g, problems, selected, onSelect, onMove, onDragStart, onConnect, onAddNode, onLayout, onUndo, onRedo, canUndo, canRedo, fitKey }: CanvasProps) {
  const { t, i18n } = useTranslation()
  const scheme = useComputedColorScheme('light')
  const flow = useReactFlow()
  const wrap = useRef<HTMLDivElement>(null)
  // The boxes' measured sizes, kept across renders: a node handed back without them is measured again and blinks.
  const [measured, setMeasured] = useState<Record<string, { width: number; height: number }>>({})
  const lang = i18n.language
  const hasAny = g.edges.some((e) => e.from === '*')
  const anyPos = useMemo(() => anyNodePos(g), [g])
  useEffect(() => {
    if (fitKey === 0) return
    const id = window.setTimeout(() => void flow.fitView({ padding: 0.08, maxZoom: 1, duration: 300 }), 50)
    return () => window.clearTimeout(id)
  }, [fitKey, flow])
  const nodes: Node<StepData>[] = [
    ...g.nodes.map((n) => ({
      id: n.id, type: 'step', position: { x: n.x ?? 0, y: n.y ?? 0 }, selected: selected?.node === n.id, measured: measured[n.id],
      data: { label: pickText(n.name, lang) || n.id, kind: n.kind || 'normal', problem: problems.some((p) => p.node === n.id),
        kindLabel: n.kind === 'start' || n.kind === 'final' ? t(`requests.process.kinds.${n.kind}`) : '' },
    })),
    ...(hasAny ? [{ id: anyNode, type: 'step', position: anyPos, draggable: false, selectable: false, measured: measured[anyNode],
      data: { label: t('requests.process.anyNode'), kind: 'normal', problem: false, isAny: true, kindLabel: '' } }] : []),
  ]
  const centre0 = (id: string) => {
    const n = nodes.find((x) => x.id === id)
    const m = measured[id] ?? { width: 150, height: 50 }
    return n ? { x: n.position.x + m.width / 2, y: n.position.y + m.height / 2 } : { x: 0, y: 0 }
  }
  const edges: Edge[] = g.edges.map((e) => {
    const src = e.from === '*' ? anyNode : e.from
    const [out, into] = facing(centre0(src), centre0(e.to))
    const bad = problems.some((p) => p.edge === e.id)
    const color = bad ? 'var(--mantine-color-orange-6)' : e.approvals ? 'var(--mantine-color-violet-6)' : e.from === '*' ? 'var(--mantine-color-gray-5)' : undefined
    return {
      id: e.id, source: src, target: e.to, sourceHandle: `s-${out}`, targetHandle: `t-${into}`, selected: selected?.edge === e.id, type: 'smoothstep',
      label: (e.approvals ? '⚖ ' : '') + (e.when?.length ? '⑂ ' : '') + (pickText(e.label, lang) || e.id),
      markerEnd: { type: MarkerType.ArrowClosed, color }, animated: !!e.approvals,
      style: { stroke: color, strokeWidth: selected?.edge === e.id ? 3 : 1.5, strokeDasharray: e.from === '*' ? '6 4' : undefined },
      labelStyle: { fontSize: 12, fontWeight: 500 }, labelBgPadding: [6, 3] as [number, number], labelBgBorderRadius: 4,
    }
  })
  const onNodesChange: OnNodesChange<Node<StepData>> = (changes) => {
    const sizes = changes.getByType('dimensions').flatMap((c) => (c.dimensions ? [[c.id, c.dimensions] as const] : []))
    if (sizes.length > 0) {
      setMeasured((m) => {
        const next = { ...m }
        for (const [id, d] of sizes) next[id] = d
        return next
      })
    }
    const positions = changes.getByType('position')
    if (positions.length === 0) return
    const moved = new NodeChangeset<Node<StepData>>(positions).applyTo(nodes)
    onMove({ ...g, nodes: g.nodes.map((n) => {
      const m = moved.find((x) => x.id === n.id)
      return m ? { ...n, x: Math.round(m.position.x), y: Math.round(m.position.y) } : n
    }) })
  }
  /** Where a new step goes: the middle of what the canvas shows now. */
  const centre = () => {
    const r = wrap.current?.getBoundingClientRect()
    const p = flow.screenToFlowPosition(r ? { x: r.left + r.width / 2, y: r.top + r.height / 2 } : { x: 0, y: 0 })
    return { x: Math.round(p.x - 75), y: Math.round(p.y - 25) }
  }
  const onConnectEnd: OnConnectEnd = (event, state) => {
    if (state.isValid || !state.fromNode) return
    const pt = 'changedTouches' in event ? event.changedTouches[0] : event
    const p = flow.screenToFlowPosition({ x: pt.clientX, y: pt.clientY })
    const from = state.fromNode.id === anyNode ? '*' : state.fromNode.id
    onAddNode({ x: Math.round(p.x), y: Math.round(p.y - 25) }, from)
  }
  return (
    <div ref={wrap} style={{ height: '100%', width: '100%' }} data-testid="process-canvas">
      <style>{handleCss}</style>
      <ReactFlow className="process-flow" nodes={nodes} edges={edges} nodeTypes={nodeTypes} onNodesChange={onNodesChange} fitView
        fitViewOptions={{ padding: 0.08, maxZoom: 1 }} forceColorMode={scheme} minZoom={0.2}
        onNodeDragStart={onDragStart}
        onNodeClick={(_, n) => n.id !== anyNode && onSelect({ node: n.id })} onEdgeClick={(_, e) => onSelect({ edge: e.id })}
        onPaneClick={() => onSelect(null)} deleteKeyCode={null} onConnectEnd={onConnectEnd}
        onConnect={(c: Connection) => c.source && c.target && c.source !== c.target && onConnect(c.source === anyNode ? '*' : c.source, c.target)}>
        <Background gap={20} />
        <Controls showInteractive={false} />
        <Panel position="top-left">
          <Group gap={6}>
            <Button size="xs" leftSection={<IconPlus size={14} />} onClick={() => onAddNode(centre())} data-testid="add-node">
              {t('requests.process.addNodeShort')}</Button>
            <Tooltip label={t('requests.process.autoLayoutHint')}>
              <Button size="xs" variant="default" leftSection={<IconLayoutDistributeVertical size={14} />} onClick={() => { const r = wrap.current?.getBoundingClientRect(); onLayout(r && r.height > 0 ? r.width / r.height : 16 / 9) }} data-testid="auto-layout">
                {t('requests.process.autoLayout')}</Button>
            </Tooltip>
            <Tooltip label={t('requests.process.undo')}>
              <ActionIcon variant="default" size="md" disabled={!canUndo} onClick={onUndo} aria-label={t('requests.process.undo')} data-testid="undo">
                <IconArrowBackUp size={16} /></ActionIcon>
            </Tooltip>
            <Tooltip label={t('requests.process.redo')}>
              <ActionIcon variant="default" size="md" disabled={!canRedo} onClick={onRedo} aria-label={t('requests.process.redo')} data-testid="redo">
                <IconArrowForwardUp size={16} /></ActionIcon>
            </Tooltip>
          </Group>
        </Panel>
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
