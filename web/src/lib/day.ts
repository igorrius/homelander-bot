/** A calendar date as people type it in the UI language: "15.06.2023" in Ukrainian, "06/15/2023" in English. */

type Part = 'day' | 'month' | 'year'

/** The order of day, month and year in the language, and the separator between them. */
export function dayPattern(lang: string): { order: Part[]; sep: string } {
  const parts = new Intl.DateTimeFormat(lang, { day: '2-digit', month: '2-digit', year: 'numeric', timeZone: 'UTC' })
    .formatToParts(new Date(Date.UTC(2023, 5, 15)))
  const order = parts.filter((p) => p.type === 'day' || p.type === 'month' || p.type === 'year').map((p) => p.type as Part)
  const sep = parts.find((p) => p.type === 'literal')?.value.trim() || '.'
  return { order: order.length === 3 ? order : ['day', 'month', 'year'], sep }
}

/** "2023-06-15" as the language writes it ("15.06.2023"); '' for none or a bad value. */
export function formatDayInput(iso: string, lang: string): string {
  const m = iso.match(/^(\d{4})-(\d{2})-(\d{2})$/)
  if (!m) return ''
  const v: Record<Part, string> = { year: m[1], month: m[2], day: m[3] }
  const { order, sep } = dayPattern(lang)
  return order.map((p) => v[p]).join(sep)
}

/** Reads a typed date in the language's order ("15.6.2023", "15-06-2023", "15062023") as "2023-06-15"; null if it is not a date. */
export function parseDayInput(text: string, lang: string): string | null {
  const { order } = dayPattern(lang)
  let groups = text.trim().split(/\D+/).filter(Boolean)
  if (groups.length === 1 && groups[0].length === 8) {
    const s = groups[0]
    const len: Record<Part, number> = { day: 2, month: 2, year: 4 }
    let at = 0
    groups = order.map((p) => {
      const g = s.slice(at, at + len[p])
      at += len[p]
      return g
    })
  }
  if (groups.length !== 3) return null
  const v = Object.fromEntries(order.map((p, i) => [p, Number(groups[i])])) as Record<Part, number>
  const yearText = groups[order.indexOf('year')]
  if (yearText.length !== 4 || v.year < 1800 || v.year > 2200) return null
  const d = new Date(Date.UTC(v.year, v.month - 1, v.day))
  if (d.getUTCFullYear() !== v.year || d.getUTCMonth() !== v.month - 1 || d.getUTCDate() !== v.day) return null
  const p2 = (n: number) => String(n).padStart(2, '0')
  return `${v.year}-${p2(v.month)}-${p2(v.day)}`
}
