import type { DataItem } from '../api/types'

/** Lower case, with every kind of apostrophe as one: people type ' where a text has ’ or ʼ. */
const plain = (s: string) => s.toLowerCase().replace(/[’ʼ`]/g, "'")

/** The words of a search box. */
export const searchWords = (q: string): string[] => plain(q).split(/\s+/).filter(Boolean)

/** What a search found in an item: the labels of the columns that hold a word nothing else of the item has. */
export interface DataMatch {
  columns: string[]
}

/**
 * Looks for every word in what describes an item: its key, description, the module that keeps it and its
 * columns. Never in the values or rows. null when a word is nowhere.
 */
export function matchDataItem(item: DataItem, ownerName: string, words: readonly string[]): DataMatch | null {
  const about = plain([item.key, item.description, ownerName].join('\n'))
  const columns = new Set<string>()
  for (const w of words) {
    if (about.includes(w)) continue
    const cols = (item.columns ?? []).filter((c) => plain(`${c.name}\n${c.label}`).includes(w))
    if (cols.length === 0) return null
    for (const c of cols) columns.add(c.label || c.name)
  }
  return { columns: [...columns] }
}
