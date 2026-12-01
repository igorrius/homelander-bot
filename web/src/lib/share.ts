/** A share of a premise: an exact fraction num/den, shown as "2/5", never as a rounded percent. */
export interface Share {
  num: number
  den: number
}

/** The largest denominator the server takes. */
export const maxShareDen = 10000

export const formatShare = (num: number, den: number) => `${num}/${den}`

/** Reads "2/5", " 2 / 5 " or "1" (a whole premise); null unless 1 ≤ num ≤ den ≤ 10 000. */
export function parseShare(raw: string): Share | null {
  const m = raw.trim().match(/^(\d+)\s*(?:\/\s*(\d+))?$/)
  if (!m) return null
  const num = Number(m[1])
  const den = m[2] === undefined ? num : Number(m[2])
  return num >= 1 && den >= num && den <= maxShareDen ? { num, den } : null
}

function gcd(a: bigint, b: bigint): bigint {
  while (b !== 0n) [a, b] = [b, a % b]
  return a
}

/** The exact sum of shares, reduced, as "2/3" ("0/1" for none). */
export function sumShares(shares: Share[]): string {
  let num = 0n
  let den = 1n
  for (const s of shares) {
    num = num * BigInt(s.den) + BigInt(s.num) * den
    den *= BigInt(s.den)
    const g = gcd(num, den)
    if (g > 1n) {
      num /= g
      den /= g
    }
  }
  return `${num}/${den}`
}
