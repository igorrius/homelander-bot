import type { TFunction } from 'i18next'
import { pickText, type ModuleMap, type ModuleMapLink } from '../../api/installedModules'

export type NodeKind = 'module' | 'core' | 'rule' | 'outside' | 'none'
export type LinkLook = 'event' | 'call' | 'data' | 'http' | 'broken'

export type MapNode = { id: string; kind: NodeKind; label: string; sub: string; running: boolean }
/** An arrow: all the links of one look between two nodes, with what they carry. */
export type MapArrow = { id: string; from: string; to: string; look: LinkLook; on: string[] }

export const moduleId = (code: string) => `module:${code}`

/** The end a link depends on and the end that depends on it: a caller needs the module it calls. */
export function ends(l: ModuleMapLink): { needed: string; by: string } {
  return l.kind === 'call' ? { needed: l.to, by: l.from } : { needed: l.from, by: l.to }
}

/** Whether a link's end is the system itself or a built-in part of it ("core:requests"). */
const isCore = (end: string) => end === 'core' || end.startsWith('core:')

/** The name of a link's end: a module's, a rule's, the system's or that of its part. */
export function nameOf(m: ModuleMap, end: string, t: TFunction, lang: string): string {
  if (end === 'core') return t('admin.map.core')
  if (isCore(end)) {
    const part = end.slice('core:'.length)
    return t([`admin.map.part.${part}`, `modules.${part}.name`])
  }
  const rule = m.rules.find((r) => r.id === end)
  if (rule) return rule.name
  return pickText(m.modules.find((x) => x.code === end)?.name, lang) || end
}

/** The map as nodes and arrows. What nobody offers is a node of its own, so a broken link has somewhere to start. */
export function graphOf(m: ModuleMap, t: TFunction, lang: string): { nodes: MapNode[]; arrows: MapArrow[] } {
  const nodes = new Map<string, MapNode>()
  const arrows = new Map<string, MapArrow>()
  const node = (n: MapNode) => {
    if (!nodes.has(n.id)) nodes.set(n.id, n)
    return n.id
  }
  const arrow = (from: string, to: string, look: LinkLook, on: string) => {
    const id = `${from}>${to}:${look}`
    const a = arrows.get(id)
    if (!a) arrows.set(id, { id, from, to, look, on: on ? [on] : [] })
    else if (on && !a.on.includes(on)) a.on.push(on)
  }
  for (const x of m.modules) {
    const id = node({ id: moduleId(x.code), kind: 'module', label: pickText(x.name, lang) || x.code, running: x.state === 'on',
      sub: x.state === 'on' ? t('admin.map.version', { v: x.version }) : t(`admin.map.${x.state}`) })
    if (x.webhooks.length > 0) {
      const from = node({ id: `in:${x.code}`, kind: 'outside', label: x.webhooks.join(', '), sub: t('admin.map.outsideNode'), running: true })
      arrow(from, id, 'http', '')
    }
    if (x.http.length > 0) {
      arrow(id, node({ id: `out:${x.code}`, kind: 'outside', label: x.http.join(', '), sub: t('admin.map.outsideNode'), running: true }), 'http', '')
    }
  }
  for (const r of m.rules) node({ id: r.id, kind: 'rule', label: r.name, sub: t('admin.map.rule'), running: true })
  const end = (e: string) => {
    if (isCore(e)) {
      const running = !m.links.some((l) => l.problem === 'off' && ends(l).needed === e)
      const sub = !running ? 'admin.map.off' : e === 'core' ? 'admin.map.coreSub' : 'admin.map.partSub'
      return node({ id: e, kind: 'core', label: nameOf(m, e, t, lang), sub: t(sub), running })
    }
    return e.startsWith('rule:') ? e : moduleId(e)
  }
  for (const l of m.links) {
    const look = l.problem ? 'broken' : l.kind
    if (l.problem !== 'missing') {
      arrow(end(l.from), end(l.to), look, l.on)
      continue
    }
    const on = l.kind === 'call' ? `${l.to}.${l.on}` : l.on
    const none = node({ id: `none:${l.kind}:${on}`, kind: 'none', label: t(`admin.map.none.${l.kind}`), sub: on, running: false })
    if (l.kind === 'call') arrow(end(l.from), none, look, '')
    else arrow(none, end(l.to), look, '')
  }
  return { nodes: [...nodes.values()], arrows: [...arrows.values()] }
}

const colWidth = 340
const rowHeight = 130

/**
 * Where each node stands: arrows go left to right, each node one column after the furthest one that leads to it, and
 * modules without links stand in rows of three below. The outside systems of a module stand right above it (they
 * signal it) and below it (it calls them). Modules that lead to each other in a circle stop moving right.
 */
export function layout(nodes: MapNode[], all: MapArrow[]): Map<string, { x: number; y: number }> {
  const outside = new Set(nodes.filter((n) => n.kind === 'outside').map((n) => n.id))
  const arrows = all.filter((a) => !outside.has(a.from) && !outside.has(a.to))
  const above = new Map(all.filter((a) => outside.has(a.from)).map((a) => [a.to, a.from]))
  const below = new Map(all.filter((a) => outside.has(a.to)).map((a) => [a.from, a.to]))
  const inside = nodes.filter((n) => !outside.has(n.id))
  const linked = inside.filter((n) => arrows.some((a) => a.from === n.id || a.to === n.id))
  const col = new Map(linked.map((n) => [n.id, 0]))
  const forward = withoutCircles(linked, arrows)
  for (let i = 0; i < linked.length; i++) {
    for (const a of forward) col.set(a.to, Math.max(col.get(a.to)!, col.get(a.from)! + 1))
  }
  // A node nothing leads to stands right before what it leads to, not at the far left.
  for (const n of linked) {
    const out = forward.filter((a) => a.from === n.id)
    if (out.length > 0 && !forward.some((a) => a.to === n.id)) col.set(n.id, Math.min(...out.map((a) => col.get(a.to)!)) - 1)
  }
  const at = new Map<string, { x: number; y: number }>()
  /** Puts the node with its outside systems from this row down; returns the next free row. */
  const put = (id: string, x: number, row: number): number => {
    for (const one of [above.get(id), id, below.get(id)]) if (one) at.set(one, { x: x * colWidth, y: row++ * rowHeight })
    return row
  }
  const rows = (id: string) => 1 + Number(above.has(id)) + Number(below.has(id))
  const columns: MapNode[][] = []
  for (const n of linked) (columns[col.get(n.id)!] ??= []).push(n)
  const tall = (c: MapNode[]) => c.reduce((s, n) => s + rows(n.id), 0)
  const height = Math.max(0, ...columns.map(tall))
  columns.forEach((c, x) => {
    // Next to what leads to it, so arrows cross less.
    const near = (n: MapNode) => {
      const ys = forward.filter((a) => a.to === n.id && at.has(a.from)).map((a) => at.get(a.from)!.y)
      return ys.length > 0 ? ys.reduce((s, y) => s + y, 0) / ys.length : 0
    }
    let row = (height - tall(c)) / 2
    for (const { n } of c.map((n) => ({ n, y: near(n) })).sort((a, b) => a.y - b.y)) row = put(n.id, x, row)
  })
  const alone = inside.filter((n) => !at.has(n.id))
  let top = height
  for (let i = 0; i < alone.length; i += 3) {
    const line = alone.slice(i, i + 3)
    const lead = Number(line.some((n) => above.has(n.id)))
    top = Math.max(...line.map((n, x) => put(n.id, x, top + lead - Number(above.has(n.id)))))
  }
  return at
}

/** The arrows without those that close a circle. */
function withoutCircles(nodes: MapNode[], arrows: MapArrow[]): MapArrow[] {
  const state = new Map<string, 'open' | 'done'>()
  const kept: MapArrow[] = []
  const visit = (id: string) => {
    state.set(id, 'open')
    for (const a of arrows) {
      if (a.from !== id || state.get(a.to) === 'open') continue
      kept.push(a)
      if (!state.has(a.to)) visit(a.to)
    }
    state.set(id, 'done')
  }
  for (const n of nodes) if (!state.has(n.id)) visit(n.id)
  return kept
}
