// Areas travel as integer hundredths of m² (4550 = 45,50 m²) and are shown in the
// language's own way: "45,5 м²" in Ukrainian, "45.5 m²" in English.

const locales: Record<string, string> = { uk: 'uk-UA', en: 'en-GB' }

const formatter = (lang: string) => new Intl.NumberFormat(locales[lang] ?? lang, { maximumFractionDigits: 2 })

/** The number alone: "45,5". */
export function formatAreaNumber(hundredths: number, lang: string): string {
  return formatter(lang).format(hundredths / 100)
}

/** "45,5 м²", or "—" when the area is not known. */
export function formatArea(hundredths: number | null | undefined, lang: string): string {
  if (hundredths == null) return '—'
  // A non-breaking space keeps the unit on the number's line.
  return `${formatAreaNumber(hundredths, lang)}\u00a0${lang === 'uk' ? 'м²' : 'm²'}`
}

/** A part of a whole as a percentage, cut rather than rounded: 49.998 % must not read as the half it is not. */
export function formatPart(n: number, of: number, lang: string): string {
  const p = of > 0 ? Math.floor((n * 10000) / of) / 100 : 0
  return `${formatter(lang).format(p)}\u00a0%`
}

/** For a NumberInput: 4550 → 45.5; not known → ''. */
export function areaToNumber(hundredths: number | null | undefined): number | '' {
  return hundredths == null ? '' : hundredths / 100
}

/** From a NumberInput: 45.5 → 4550 (rounded to hundredths); empty → null. */
export function numberToArea(v: number | string): number | null {
  if (v === '' || v == null) return null
  const n = typeof v === 'number' ? v : Number(String(v).replace(',', '.'))
  return Number.isFinite(n) ? Math.round(n * 100) : null
}

/** The decimal separator people type in the language. */
export function decimalSeparator(lang: string): ',' | '.' {
  return lang === 'uk' ? ',' : '.'
}
