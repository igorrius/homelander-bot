import { describe, expect, it } from 'vitest'
import type { DataItem } from '../api/types'
import { matchDataItem, searchWords } from './dataSearch'

const item: DataItem = {
  key: 'zbory.sections', kind: 'table', description: 'Явка по секціях', visibility: 'public', rowCount: 7, updatedAt: '', updatedBy: null,
  columns: [{ name: 'pct', label: 'Явка, %', type: 'number' }, { name: 'owners', label: "Об'єкти власників", type: 'number' }],
}
const find = (q: string) => matchDataItem(item, 'Загальні збори', searchWords(q))

describe('matchDataItem', () => {
  it('finds by key, description and module, in any case', () => {
    expect(find('ZBORY')).toEqual({ columns: [] })
    expect(find('секціях')).toEqual({ columns: [] })
    expect(find('загальні')).toEqual({ columns: [] })
  })

  it('names the columns only when nothing else holds the word', () => {
    expect(find('власників')).toEqual({ columns: ["Об'єкти власників"] })
    expect(find('pct')).toEqual({ columns: ['Явка, %'] })
    expect(find('явка')).toEqual({ columns: [] })
  })

  it('needs every word, each found anywhere', () => {
    expect(find('збори секці')).toEqual({ columns: [] })
    expect(find('збори ліфт')).toBeNull()
  })

  it('takes any apostrophe and matches everything for an empty search', () => {
    expect(find('об’єкти')).toEqual({ columns: ["Об'єкти власників"] })
    expect(find('  ')).toEqual({ columns: [] })
  })
})
