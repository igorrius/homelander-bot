import type { TFunction } from 'i18next'
import { premiseTypes, type House, type Premise, type PremiseRule, type PremiseType } from '../api/types'

/** A premise as people say it: "кв. 512", "м/м П-14". */
export function premiseLabel(t: TFunction, p: { number: string; type: PremiseType }): string {
  return t(`premise.label.${p.type}`, { n: p.number })
}

/** A premise with its house: "Будинок 1 · кв. 512"; community premises say "Common". */
export function premisePlace(t: TFunction, p: { houseName: string; number: string; type: PremiseType }): string {
  return `${p.houseName || t('premise.common')} · ${premiseLabel(t, p)}`
}

const plain = /^(\D*)(\d+)$/

function parse(number: string): { prefix: string; n: number } | null {
  const m = plain.exec(number)
  return m ? { prefix: m[1], n: Number(m[2]) } : null
}

/**
 * The number "+" proposes on a floor: the next one after the floor's highest
 * (keeping its prefix, "П-15"), or after the house's highest plain number on an
 * empty floor; never a number the house already has.
 */
export function nextFreeNumber(premises: Pick<Premise, 'number' | 'floor'>[], floor: number | null): string {
  const taken = new Set(premises.map((p) => p.number))
  const onFloor = premises.filter((p) => p.floor === floor).map((p) => parse(p.number)).filter((x) => x !== null)
  const pool = onFloor.length > 0 ? onFloor : premises.map((p) => parse(p.number)).filter((x) => x !== null && x.prefix === '')
  const base = pool.reduce<{ prefix: string; n: number }>((a, b) => (b && b.n > a.n ? b : a), { prefix: pool[0]?.prefix ?? '', n: 0 })
  let n = base.n + 1
  while (taken.has(base.prefix + n)) n++
  return base.prefix + n
}

/** How many premises of each type the rules make (floor 0 is skipped). */
export function ruleSummary(rules: Pick<PremiseRule, 'floorFrom' | 'floorTo' | 'perFloor' | 'type'>[]): Record<PremiseType, number> {
  const out = Object.fromEntries(premiseTypes.map((t) => [t, 0])) as Record<PremiseType, number>
  for (const r of rules) {
    if (!Number.isInteger(r.floorFrom) || !Number.isInteger(r.floorTo) || r.floorTo < r.floorFrom || !(r.perFloor > 0)) continue
    const floors = r.floorTo - r.floorFrom + 1 - (r.floorFrom <= 0 && r.floorTo >= 0 ? 1 : 0)
    out[r.type] = (out[r.type] ?? 0) + floors * r.perFloor
  }
  return out
}

/** Sections and houses first, then other buildings (parking, boiler house). */
export function orderedHouses(houses: House[]): House[] {
  return [...houses.filter((h) => h.kind !== 'other'), ...houses.filter((h) => h.kind === 'other')]
}
