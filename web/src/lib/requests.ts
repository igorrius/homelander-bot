import type { TFunction } from 'i18next'
import { pickText } from '../api/installedModules'
import type { Process, RequestCatalog, RequestItem, RequestPlace, RequestView } from '../api/requests'

/** The process version a request runs on, from the catalog's list. */
export function processOf(c: Pick<RequestCatalog, 'processes'> | undefined, r: Pick<RequestItem, 'process' | 'processVersion'>): Process | undefined {
  return c?.processes.find((p) => p.id === r.process && p.version === r.processVersion)
}

/**
 * The board's columns: the open steps of the latest version of every process in use, Basic first, one column per
 * step id (processes sharing an id share a column).
 */
export function boardColumns(c: Pick<RequestCatalog, 'processes' | 'categories'>): { id: string; p: Process }[] {
  const latest = new Map<string, Process>()
  for (const p of c.processes) {
    const cur = latest.get(p.id ?? '')
    if (!cur || (p.version ?? 0) > (cur.version ?? 0)) latest.set(p.id ?? '', p)
  }
  const used = new Set(c.categories.map((x) => x.process))
  const out: { id: string; p: Process }[] = []
  for (const p of latest.values()) {
    if (p.id !== 'basic' && !used.has(p.id ?? '')) continue
    for (const n of p.nodes) if (n.kind !== 'final' && !out.some((o) => o.id === n.id)) out.push({ id: n.id, p })
  }
  return out
}

/** A process step's name: the team's, or what the resident reads when public is set. */
export function stateName(p: Process | undefined, id: string, lang: string, isPublic = false): string {
  const n = p?.nodes.find((x) => x.id === id)
  if (!n) return id
  return (isPublic && pickText(n.public_name, lang)) || pickText(n.name, lang) || id
}

/** Whether a step ends the request. */
export function isFinal(p: Process | undefined, id: string): boolean {
  return p?.nodes.find((x) => x.id === id)?.kind === 'final'
}

/** Where a request is, in words: "Section 2 · entrance 3 · № 45", "Section 2", "The whole community". */
export function placeText(t: TFunction, p: RequestPlace): string {
  const parts: string[] = []
  if (p.scope === 'community') parts.push(t('requests.place.community'))
  if (p.houseName) parts.push(p.houseName)
  if (p.entranceId) parts.push(p.entranceName || t('requests.place.entrance', { n: p.entranceNumber }))
  if (p.premiseNumber) parts.push(t('requests.place.premise', { n: p.premiseNumber }))
  if (p.text) parts.push(p.text)
  return parts.join(' · ')
}

/**
 * A person's name as the viewer may see it. A resident doesn't see the team's names, and a neighbour doesn't see the
 * author's: they read "The team" and "A resident".
 */
export function personName(v: Pick<RequestView, 'names' | 'authorUserId' | 'onBehalfUserId'>, id: number | null | undefined, t: TFunction): string {
  if (!id) return t('requests.someone')
  const name = v.names[String(id)]
  if (name) return name
  return id === v.authorUserId || id === v.onBehalfUserId ? t('requests.resident') : t('requests.team')
}
