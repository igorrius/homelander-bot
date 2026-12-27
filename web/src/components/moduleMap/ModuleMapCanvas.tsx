import { Group, Text, ThemeIcon, useComputedColorScheme } from '@mantine/core'
import { Background, Controls, Handle, MarkerType, Position, ReactFlow, type Edge, type Node, type NodeProps } from '@xyflow/react'
import '@xyflow/react/dist/style.css'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { layout, type MapArrow, type MapNode } from './graph'
import { linkLook, nodeIcon } from './look'

type Data = MapNode & { on: boolean; dim: boolean }

function MapBox({ data: d }: NodeProps<Node<Data>>) {
  const Icon = nodeIcon[d.kind]
  const color = d.kind === 'none' ? 'orange' : d.kind === 'module' && d.running ? 'teal' : 'gray'
  const border = d.on ? 'var(--mantine-color-teal-6)' : d.kind === 'none' ? 'var(--mantine-color-orange-6)' : 'var(--mantine-color-default-border)'
  return (
    <div style={{
      width: 190, padding: '10px 12px', borderRadius: 8, background: 'var(--mantine-color-body)', opacity: d.dim ? 0.45 : 1,
      border: `${d.on ? 2 : 1}px ${d.kind === 'module' ? 'solid' : 'dashed'} ${border}`, boxShadow: d.on ? '0 0 0 3px var(--mantine-color-teal-light)' : undefined,
    }}>
      <Handle id="left" type="target" position={Position.Left} isConnectable={false} style={{ opacity: 0 }} />
      <Handle id="top" type="target" position={Position.Top} isConnectable={false} style={{ opacity: 0 }} />
      <Group gap={10} wrap="nowrap">
        <ThemeIcon variant="light" color={color} size={32} aria-hidden><Icon size={18} stroke={1.6} /></ThemeIcon>
        <div style={{ minWidth: 0, overflowWrap: 'anywhere' }}>
          <Text size="sm" fw={600} lh={1.3} lineClamp={2}>{d.label}</Text>
          <Text size="xs" c="dimmed" lineClamp={2}>{d.sub}</Text>
        </div>
      </Group>
      <Handle id="right" type="source" position={Position.Right} isConnectable={false} style={{ opacity: 0 }} />
      <Handle id="bottom" type="source" position={Position.Bottom} isConnectable={false} style={{ opacity: 0 }} />
    </div>
  )
}

const nodeTypes = { box: MapBox }

/** The map on a canvas: the selected module and what it is linked with stand out. */
export function ModuleMapCanvas({ nodes, arrows, selected, onSelect }: { nodes: MapNode[]; arrows: MapArrow[]; selected: string; onSelect(id: string): void }) {
  const { t } = useTranslation()
  const scheme = useComputedColorScheme('light')
  const at = useMemo(() => layout(nodes, arrows), [nodes, arrows])
  const near = new Set([selected, ...arrows.filter((a) => a.from === selected || a.to === selected || a.look === 'broken').flatMap((a) => [a.from, a.to])])
  const boxes: Node<Data>[] = nodes.map((n) => ({
    id: n.id, type: 'box', position: at.get(n.id)!, selectable: n.kind === 'module', focusable: n.kind === 'module',
    data: { ...n, on: n.id === selected, dim: !near.has(n.id) },
  }))
  const edges: Edge[] = arrows.map((a) => {
    const look = linkLook[a.look]
    const color = `var(--mantine-color-${look.color}-6)`
    const mine = a.from === selected || a.to === selected || a.look === 'broken'
    return {
      id: a.id, source: a.from, target: a.to, sourceHandle: a.look === 'http' ? 'bottom' : 'right', targetHandle: a.look === 'http' ? 'top' : 'left', focusable: false, selectable: false,
      label: a.on.length > 1 ? t('admin.map.more', { list: a.on[0], n: a.on.length - 1 }) : a.on[0],
      style: { stroke: color, strokeWidth: mine ? 2 : 1.5, strokeDasharray: look.dash, opacity: mine ? 1 : 0.45 },
      markerEnd: { type: MarkerType.ArrowClosed, color }, labelStyle: { fontSize: 12, fontWeight: 500, opacity: mine ? 1 : 0.6 },
      labelBgPadding: [6, 3] as [number, number], labelBgBorderRadius: 4,
    }
  })
  return (
    <div style={{ height: '100%', width: '100%' }} data-testid="module-map-canvas">
      <ReactFlow nodes={boxes} edges={edges} nodeTypes={nodeTypes} fitView fitViewOptions={{ padding: '28px', maxZoom: 1 }} minZoom={0.2}
        forceColorMode={scheme} nodesDraggable={false} nodesConnectable={false} deleteKeyCode={null}
        onNodeClick={(_, n) => n.data.kind === 'module' && onSelect(n.id)}
        onSelectionChange={({ nodes: picked }) => { if (picked[0] && picked[0].id !== selected) onSelect(picked[0].id) }}>
        <Background gap={20} />
        <Controls showInteractive={false} />
      </ReactFlow>
    </div>
  )
}
