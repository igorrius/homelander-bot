import type { Me, PremiseType } from '../api/types'

/**
 * Where the viewer lives, for a page to show their own part of the house first (their entrance's lifts,
 * say): one entry per premise of theirs, with no premise number and nothing else that names the flat.
 */
export type FrameHome = {
  /** '' for a premise of the whole community. */
  house: string
  /** null: the premise has no entrance; entranceName '' means "entrance N". */
  entrance: number | null
  entranceName: string
  floor: number | null
  type: PremiseType
}

/** The viewer's premises as a page may see them: one entry per house, entrance, floor and type. */
export function frameHomes(me: Me): FrameHome[] {
  const seen = new Set<string>()
  const out: FrameHome[] = []
  for (const r of me.residencies ?? []) {
    const h: FrameHome = { house: r.houseName ?? '', entrance: r.entranceNumber ?? null, entranceName: r.entranceName ?? '',
      floor: r.floor ?? null, type: r.type }
    const key = JSON.stringify(h)
    if (seen.has(key)) continue
    seen.add(key)
    out.push(h)
  }
  return out
}
