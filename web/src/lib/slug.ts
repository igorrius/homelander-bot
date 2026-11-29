// Ukrainian (and a few Russian) letters in Latin, after the 2010 national
// transliteration, always in their mid-word form.
const latin: Record<string, string> = {
  а: 'a', б: 'b', в: 'v', г: 'h', ґ: 'g', д: 'd', е: 'e', є: 'ie', ж: 'zh', з: 'z', и: 'y', і: 'i', ї: 'i', й: 'i',
  к: 'k', л: 'l', м: 'm', н: 'n', о: 'o', п: 'p', р: 'r', с: 's', т: 't', у: 'u', ф: 'f', х: 'kh', ц: 'ts', ч: 'ch',
  ш: 'sh', щ: 'shch', ь: '', ю: 'iu', я: 'ia', ы: 'y', э: 'e', ъ: '', ё: 'io', "'": '', '’': '', 'ʼ': '',
}

/** A page address suggested from its title: "Правила чату" → "pravyla-chatu" (at most 63 characters). */
export function suggestSlug(title: string): string {
  const s = [...title.toLowerCase()].map((c) => latin[c] ?? c).join('')
  return s.replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 63).replace(/-+$/, '')
}
