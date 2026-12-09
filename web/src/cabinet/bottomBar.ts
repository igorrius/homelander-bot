/** The narrowest a bottom bar button may get and still show its label. */
const BOTTOM_ITEM_MIN_WIDTH = 72

/**
 * How many buttons the bottom bar holds on a screen this wide: at least 4 (3 sections and
 * "More" on the narrowest phones). Modules add sections, so the bar never just squeezes them.
 */
export function bottomBarSlots(width: number): number {
  return Math.max(4, Math.floor(width / BOTTOM_ITEM_MIN_WIDTH))
}

/** The entries shown on the bar and those behind "More" (none when everything fits). */
export function splitBottomEntries<T>(entries: readonly T[], slots: number): { bar: T[]; more: T[] } {
  if (entries.length <= slots) return { bar: [...entries], more: [] }
  return { bar: entries.slice(0, slots - 1), more: entries.slice(slots - 1) }
}
