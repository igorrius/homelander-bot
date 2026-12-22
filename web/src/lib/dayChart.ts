/** A round number at or above n for the top of the axis: an even one, so its half is whole too */
export function niceTop(n: number): number {
  if (n <= 2) return 2
  const p = 10 ** Math.floor(Math.log10(n))
  return [1, 2, 3, 4, 5, 6, 8, 10].map((k) => k * p).find((v) => v >= n && v % 2 === 0) ?? 10 * p
}

/** Day of a YYYY-MM-DD, e.g. "6 December": read as local noon, so no zone moves it. */
export function dayLabel(day: string, lang: string): string {
  return new Intl.DateTimeFormat(lang, { day: 'numeric', month: 'long' }).format(new Date(`${day}T12:00:00`))
}
