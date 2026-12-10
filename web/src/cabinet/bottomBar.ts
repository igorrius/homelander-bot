/** How the community laid out the bottom bar (GET /site mobileMenu). */
export interface MobileMenu {
  /** The item on the raised middle button: "cabinet", "site", a module's code or "action:<module>:<action>". */
  center: string
  /** The order of the other items; items not listed follow in the system's order. */
  order: string[]
}

/** The default: the cabinet in the middle, the rest in the system's order. */
export const defaultMenu: MobileMenu = { center: 'cabinet', order: [] }

/** Buttons beside the middle one: two on each side. */
export const SIDE_SLOTS = 4

/** The items in the community's order: those it listed first, in its order, then the rest as they came. */
export function orderItems<T extends { id: string }>(items: readonly T[], order: readonly string[]): T[] {
  const rank = (id: string) => {
    const i = order.indexOf(id)
    return i < 0 ? order.length : i
  }
  // Array.prototype.sort is stable, so unlisted items keep their order.
  return [...items].sort((a, b) => rank(a.id) - rank(b.id))
}

/** What the bar shows: the middle item, two-and-two beside it, and what goes behind "More". */
export interface BarLayout<T> {
  center: T | null
  /** The side buttons in order (left, then right); "more" is set when the last one is "More". */
  side: T[]
  more: T[]
}

/**
 * Lays the bar out. The middle item is the one the community chose, the cabinet when that one is not
 * there (a module turned off); the others follow its order. When they don't fit beside it, the first
 * three stay and the rest go behind "More".
 */
export function layoutBar<T extends { id: string }>(items: readonly T[], menu: MobileMenu, centerId = menu.center): BarLayout<T> {
  const center = items.find((i) => i.id === centerId) ?? items.find((i) => i.id === 'cabinet') ?? null
  const rest = orderItems(items.filter((i) => i !== center), menu.order)
  if (rest.length <= SIDE_SLOTS) return { center, side: rest, more: [] }
  return { center, side: rest.slice(0, SIDE_SLOTS - 1), more: rest.slice(SIDE_SLOTS - 1) }
}

/** Whether an item id names a module action ("action:<module>:<action>") and which. */
export function parseActionItem(id: string): { module: string; name: string } | null {
  const m = /^action:([a-z][a-z0-9_]*):([a-z][a-z0-9_]*)$/.exec(id)
  return m ? { module: m[1], name: m[2] } : null
}
