/**
 * Money in minor units (kopecks, cents) shown in the UI language with the module's currency:
 * 1250050 UAH → "12 500,50 грн" in Ukrainian, "UAH 12,500.50" in English. Whole amounts have no decimals.
 */
export function formatMoney(minor: number, currency: string, lang: string): string {
  const whole = minor % 100 === 0
  try {
    return new Intl.NumberFormat(lang, {
      style: 'currency', currency, currencyDisplay: 'symbol',
      minimumFractionDigits: whole ? 0 : 2, maximumFractionDigits: 2,
    }).format(minor / 100)
  } catch {
    // An unknown code: the number and the code.
    return `${new Intl.NumberFormat(lang, { minimumFractionDigits: whole ? 0 : 2, maximumFractionDigits: 2 }).format(minor / 100)} ${currency}`
  }
}

/** An amount typed in currency units (250.5) as minor units (25050). */
export const toMinor = (units: number): number => Math.round(units * 100)

/** Minor units as the number an input shows; '' for none. */
export const fromMinor = (minor: number | null | undefined): number | '' => (minor === null || minor === undefined ? '' : minor / 100)

/** Collected of target in whole percent (0–100), 0 without a target. */
export function percentOf(collected: number, target: number | null): number {
  if (!target || target <= 0) return 0
  return Math.min(100, Math.floor((collected * 100) / target))
}

/** The currency as money shows it in the UI language: "грн" in Ukrainian, "UAH" in English, "$" for USD. */
export function currencySign(currency: string, lang: string): string {
  try {
    const part = new Intl.NumberFormat(lang, { style: 'currency', currency, currencyDisplay: 'symbol' }).formatToParts(0).find((x) => x.type === 'currency')
    return part?.value ?? currency
  } catch {
    return currency
  }
}
