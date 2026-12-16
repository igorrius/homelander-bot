import type { TFunction } from 'i18next'
import type { Role } from '../../../api/types'
import { roleName } from '../../../lib/permissions'
import type { Process, ProcessEdge, ProcessField, ProcessNode, ProcessProblem, Texts } from '../../../api/requests'

/** Ids the server accepts: lowercase letters, digits, "_" and "-", starting with a letter or digit. */
export const idRe = /^[a-z0-9][a-z0-9_-]{0,39}$/

/** A fresh id with a prefix that the list doesn't use yet: step-2, step-3… */
export function freshId(prefix: string, taken: string[]): string {
  for (let n = 2; ; n++) {
    const id = `${prefix}-${n}`
    if (!taken.includes(id)) return id
  }
}

/** A text in the editor's language: what it edits and shows. */
export function textIn(m: Texts | undefined, lang: string): string {
  return m?.[lang] ?? ''
}

/** A text with the editor's language set (an empty value drops it). */
export function withText(m: Texts | undefined, lang: string, v: string): Texts {
  const out = { ...(m ?? {}) }
  if (v) out[lang] = v
  else delete out[lang]
  return out
}

export function updateNode(g: Process, id: string, patch: Partial<ProcessNode>): Process {
  return { ...g, nodes: g.nodes.map((n) => (n.id === id ? { ...n, ...patch } : n)) }
}

export function updateEdge(g: Process, id: string, patch: Partial<ProcessEdge>): Process {
  return { ...g, edges: g.edges.map((e) => (e.id === id ? { ...e, ...patch } : e)) }
}

/** Renames a node and every edge that names it. */
export function renameNode(g: Process, from: string, to: string): Process {
  const fix = (x: string | undefined) => (x === from ? to : x)
  return {
    ...g,
    nodes: g.nodes.map((n) => (n.id === from ? { ...n, id: to } : n)),
    edges: g.edges.map((e) => ({ ...e, from: fix(e.from)!, to: fix(e.to)!,
      approvals: e.approvals ? { ...e.approvals, reject_to: fix(e.approvals.reject_to) } : undefined })),
  }
}

/** Removes a node and the edges into or out of it. */
export function removeNode(g: Process, id: string): Process {
  return { ...g, nodes: g.nodes.filter((n) => n.id !== id), edges: g.edges.filter((e) => e.from !== id && e.to !== id) }
}

export function removeEdge(g: Process, id: string): Process {
  return { ...g, edges: g.edges.filter((e) => e.id !== id) }
}

/** Makes one node the start: the others that were start become normal. */
export function setKind(g: Process, id: string, kind: ProcessNode['kind']): Process {
  return {
    ...g,
    nodes: g.nodes.map((n) => {
      if (n.id === id) return { ...n, kind }
      if (kind === 'start' && n.kind === 'start') return { ...n, kind: '' }
      return n
    }),
  }
}

/** The keys of value fields set anywhere in the graph: what a condition may read. */
export function valueKeys(g: Process): ProcessField[] {
  const out: ProcessField[] = []
  for (const e of g.edges) {
    for (const f of e.require ?? []) {
      if (['number', 'select', 'checkbox', 'date'].includes(f.type) && !out.some((x) => x.key === f.key)) out.push(f)
    }
  }
  return out
}

/** The problems that point at a node, an edge, or the whole graph. */
export function problemsOf(ps: ProcessProblem[], where: { node?: string; edge?: string }): ProcessProblem[] {
  return ps.filter((p) => (where.node ? p.node === where.node : where.edge ? p.edge === where.edge : !p.node && !p.edge))
}

/** A new process starts as a copy of a published graph without its id and version. */
export function cleanCopy(p: Process): Process {
  return { nodes: p.nodes.map((n) => ({ ...n })), edges: p.edges.map((e) => ({ ...e })) }
}

/** Who can be named on a step: the fixed parties, the requests permissions, and the community's roles. */
export function whoOptions(t: TFunction, roles: Role[]): { value: string; label: string }[] {
  const fixed = ['author', 'assignee', 'module'].map((w) => ({ value: w, label: t(`requests.process.who.${w}`) }))
  const perms = ['dispatch', 'work', 'approve', 'file_for'].map((p) => ({
    value: `permission:requests.${p}`, label: t('requests.process.who.permission', { name: t(`admin.perm.requests.${p}.name`) }),
  }))
  const rs = roles.filter((r) => !r.automatic).map((r) => ({ value: `role:${r.key}`, label: t('requests.process.who.role', { name: roleName(t, r) }) }))
  return [...fixed, ...perms, ...rs]
}

