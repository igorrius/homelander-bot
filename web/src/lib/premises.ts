import type { TFunction } from 'i18next'
import { premiseTypes, type House, type Premise, type PremiseRule, type PremiseType } from '../api/types'

/** A premise as people say it: "кв. 512", "м/м П-14". */
export function premiseLabel(t: TFunction, p: { number: string; type: PremiseType }): string {
  return t(`premise.label.${p.type}`, { n: p.number })
}

/** An entrance as people say it: its name, or "Під'їзд 2" ("під'їзд 2" inside a longer label). */
export function entranceLabel(t: TFunction, e: { number: number; name: string }, inline = false): string {
  return e.name || t(inline ? 'premise.entranceInline' : 'premise.entrance', { n: e.number })
}

/** A premise's entrance, inline ("під'їзд 2" or its name), or '' when it has none. */
export function premiseEntrance(t: TFunction, p: { entranceNumber?: number | null; entranceName?: string }): string {
  return p.entranceNumber ? entranceLabel(t, { number: p.entranceNumber, name: p.entranceName ?? '' }, true) : ''
}

/** A premise with its house (and entrance): "Будинок 2 · під'їзд 2 · кв. 17"; community premises say "Common". */
export function premisePlace(t: TFunction, p: { houseName: string; number: string; type: PremiseType; entranceNumber?: number | null; entranceName?: string }): string {
  const entrance = premiseEntrance(t, p)
  return `${p.houseName || t('premise.common')} · ${entrance ? `${entrance} · ` : ''}${premiseLabel(t, p)}`
}

const plain = /^(\D*)(\d+)$/

function parse(number: string): { prefix: string; n: number } | null {
  const m = plain.exec(number)
  return m ? { prefix: m[1], n: Number(m[2]) } : null
}

/**
 * The number "+" proposes on a floor: the next one after the floor's highest
 * (keeping its prefix, "П-15"), or after the house's highest plain number on an
 * empty floor; never a number the house already has. With an entrance (null =
 * none) only that entrance's premises lead.
 */
export function nextFreeNumber(premises: (Pick<Premise, 'number' | 'floor'> & { entranceId?: number | null })[], floor: number | null,
  entrance?: number | null): string {
  const taken = new Set(premises.map((p) => p.number))
  const inGroup = entrance === undefined ? premises : premises.filter((p) => (p.entranceId ?? null) === entrance)
  const onFloor = inGroup.filter((p) => p.floor === floor).map((p) => parse(p.number)).filter((x) => x !== null)
  const plain = (ps: typeof premises) => ps.map((p) => parse(p.number)).filter((x) => x !== null && x.prefix === '')
  const pool = onFloor.length > 0 ? onFloor : plain(inGroup).length > 0 ? plain(inGroup) : plain(premises)
  const base = pool.reduce<{ prefix: string; n: number }>((a, b) => (b && b.n > a.n ? b : a), { prefix: pool[0]?.prefix ?? '', n: 0 })
  let n = base.n + 1
  while (taken.has(base.prefix + n)) n++
  return base.prefix + n
}

type RuleShape = Pick<PremiseRule, 'floorFrom' | 'floorTo' | 'perFloor' | 'type'> &
  Partial<Pick<PremiseRule, 'prefix' | 'start' | 'entranceFrom' | 'entranceTo' | 'exceptions'>>

/** One premise a rule makes: its entrance (null without entrances), floor and number. */
export interface Made {
  entrance: number | null
  floor: number
  number: string
}

/**
 * What a rule makes, as the server's generator does (without removed numbers): entrance by
 * entrance, each bottom to top, continuing; an exception sets one entrance's floor. A rule that
 * is not filled in makes nothing.
 */
export function generate(r: RuleShape): Made[] {
  const ok = Number.isInteger(r.floorFrom) && Number.isInteger(r.floorTo) && r.floorTo >= r.floorFrom && r.perFloor > 0 && r.perFloor <= 100
  if (!ok || r.floorTo - r.floorFrom > 400) return []
  const from = r.entranceFrom ?? null
  const to = r.entranceTo ?? null
  const entrances: (number | null)[] = []
  if (from !== null && to !== null && Number.isInteger(from) && Number.isInteger(to) && from >= 1 && to >= from && to <= 50) {
    for (let e = from; e <= to; e++) entrances.push(e)
  } else if (from === null && to === null) {
    entrances.push(null)
  } else {
    return []
  }
  const special = new Map((r.exceptions ?? []).map((x) => [`${x.entrance ?? 0}:${x.floor}`, x.count]))
  const out: Made[] = []
  let n = Number.isInteger(r.start) ? (r.start as number) : 1
  for (const e of entrances) {
    for (let f = r.floorFrom; f <= r.floorTo; f++) {
      if (f === 0) continue
      const count = special.get(`${e ?? 0}:${f}`) ?? r.perFloor
      for (let i = 0; i < count && out.length <= 5000; i++) out.push({ entrance: e, floor: f, number: `${r.prefix ?? ''}${n++}` })
    }
  }
  return out
}

/** How many premises of each type the rules make (floor 0 is skipped; exceptions count). */
export function ruleSummary(rules: RuleShape[]): Record<PremiseType, number> {
  const out = Object.fromEntries(premiseTypes.map((t) => [t, 0])) as Record<PremiseType, number>
  for (const r of rules) out[r.type] = (out[r.type] ?? 0) + generate(r).length
  return out
}

/** The numbers each rule makes in each entrance, as ranges ("11–19", or one number), by entrance. */
export function entranceRanges(rules: RuleShape[]): { entrance: number; ranges: string[] }[] {
  const by = new Map<number, string[]>()
  for (const r of rules) {
    const inEntrance = new Map<number, Made[]>()
    for (const m of generate(r)) if (m.entrance !== null) inEntrance.set(m.entrance, [...(inEntrance.get(m.entrance) ?? []), m])
    for (const [e, ms] of inEntrance) {
      const first = ms[0].number
      const last = ms[ms.length - 1].number
      by.set(e, [...(by.get(e) ?? []), first === last ? first : `${first}–${last}`])
    }
  }
  return [...by.entries()].sort((a, b) => a[0] - b[0]).map(([entrance, ranges]) => ({ entrance, ranges }))
}

/** Sections and houses first, then other buildings (parking, boiler house). */
export function orderedHouses(houses: House[]): House[] {
  return [...houses.filter((h) => h.kind !== 'other'), ...houses.filter((h) => h.kind === 'other')]
}
