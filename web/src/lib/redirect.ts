/** Full-page navigation to another site (an OAuth client's redirect URI); an object so tests can spy on it. */
export const redirect = {
  to(url: string) {
    window.location.assign(url)
  },
}

/**
 * A same-site path to return to after login, or null for anything else (another origin, //host, garbage).
 * Backslashes, spaces and control characters are refused anywhere: URL parsers drop tabs and newlines and
 * read `\\` as `/`, so "/\t/evil.example" would become "//evil.example".
 */
export function safeNext(next: string | null): string | null {
  if (!next || !next.startsWith('/') || next.startsWith('//')) return null
  for (const ch of next) {
    const c = ch.charCodeAt(0)
    if (ch === '\\' || c <= 0x20 || c === 0x7f) return null
  }
  return next
}
