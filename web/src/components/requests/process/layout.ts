import { Graph, layout } from '@dagrejs/dagre'
import { pickText } from '../../../api/installedModules'
import type { Process } from '../../../api/requests'

/** A step box's size on the canvas, near enough for laying out: the box grows with its name. */
export function stepSize(label: string): { width: number; height: number } {
  return { width: Math.max(150, label.length * 8 + 32), height: 56 }
}

/** Steps reached only by moves "from any step" (like Rejected): they sit in a row beside that stand-in node. */
export function anyOnlyIds(g: Process): Set<string> {
  const ids = new Set<string>()
  for (const n of g.nodes) {
    const ins = g.edges.filter((e) => e.to === n.id)
    if (ins.length > 0 && ins.every((e) => e.from === '*') && !g.edges.some((e) => e.from === n.id)) ids.add(n.id)
  }
  return ids
}

/** Where the "from any step" stand-in sits: under the other steps, at the left. */
export function anyNodePos(g: Process): { x: number; y: number } {
  const side = anyOnlyIds(g)
  const rest = g.nodes.filter((n) => !side.has(n.id))
  const xs = rest.map((n) => n.x ?? 0)
  const ys = rest.map((n) => n.y ?? 0)
  return { x: Math.min(0, ...xs), y: Math.max(0, ...ys) + 120 }
}

/**
 * Lays the steps out left to right along the moves (dagre), leaving room for the moves' labels. Moves "from any step"
 * ("*") are left out: their stand-in node sits under the graph. Returns the process with new positions only.
 */
export function autoLayout(g: Process, lang: string, aspect = 16 / 9): Process {
  // Left to right reads best, but a long chain gets too wide to read on screen: then top to bottom.
  const lr = layoutDir(g, lang, 'LR')
  const tb = layoutDir(g, lang, 'TB')
  return besideAny(fitScale(tb, aspect) > fitScale(lr, aspect) * 1.15 ? tb.g : lr.g, lang)
}

/** Puts the steps reached only "from any step" in a row to the right of the stand-in node. */
function besideAny(g: Process, lang: string): Process {
  const side = anyOnlyIds(g)
  if (side.size === 0) return g
  const at = anyNodePos(g)
  let x = at.x + 280
  return {
    ...g,
    nodes: g.nodes.map((n) => {
      if (!side.has(n.id)) return n
      const out = { ...n, x, y: at.y }
      x += stepSize(pickText(n.name, lang) || n.id).width + 60
      return out
    }),
  }
}

type Laid = { g: Process; width: number; height: number }

/** How large the laid-out process shows in a box of the given aspect (width / height), relative to a 1-high box. */
function fitScale(l: Laid, aspect: number): number {
  return Math.min(aspect / Math.max(l.width, 1), 1 / Math.max(l.height, 1))
}

function layoutDir(g: Process, lang: string, rankdir: 'LR' | 'TB'): Laid {
  const d = new Graph({ multigraph: true })
  d.setGraph({ rankdir, nodesep: rankdir === 'LR' ? 50 : 130, ranksep: rankdir === 'LR' ? 60 : 50, edgesep: 20, ranker: 'network-simplex' })
  d.setDefaultEdgeLabel(() => ({}))
  const side = anyOnlyIds(g)
  for (const n of g.nodes) if (!side.has(n.id)) d.setNode(n.id, stepSize(pickText(n.name, lang) || n.id))
  for (const e of g.edges) {
    if (e.from === '*' || e.from === e.to || !d.hasNode(e.from) || !d.hasNode(e.to)) continue
    const label = (e.approvals || e.when?.length ? '⚖ ' : '') + (pickText(e.label, lang) || e.id)
    d.setEdge(e.from, e.to, { width: label.length * 7 + 16, height: 22, labelpos: 'c' }, e.id)
  }
  layout(d)
  const out = {
    ...g,
    nodes: g.nodes.map((n) => {
      const p = d.node(n.id)
      // dagre gives centres; the canvas places boxes by their top-left corner.
      return p ? { ...n, x: Math.round(p.x - p.width / 2), y: Math.round(p.y - p.height / 2) } : n
    }),
  }
  return { g: out, width: d.graph().width ?? 0, height: d.graph().height ?? 0 }
}
