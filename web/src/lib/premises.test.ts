import { describe, expect, it } from 'vitest'
import { nextFreeNumber, ruleSummary } from './premises'

const at = (floor: number | null, ...numbers: string[]) => numbers.map((number) => ({ number, floor }))

describe('nextFreeNumber', () => {
  it('continues the floor', () => {
    expect(nextFreeNumber([...at(3, '470', '471', '472', '473', '474', '475'), ...at(4, '476')], 3)).toBe('477')
  })
  it('skips numbers the house already has', () => {
    expect(nextFreeNumber([...at(3, '470', '475'), ...at(4, '476')], 3)).toBe('477')
  })
  it('keeps the prefix', () => {
    expect(nextFreeNumber(at(-1, 'П-13', 'П-14'), -1)).toBe('П-15')
  })
  it('starts an empty floor after the highest plain number', () => {
    expect(nextFreeNumber([...at(-1, 'П-1'), ...at(1, '1', '2'), ...at(2, '3')], 26)).toBe('4')
    expect(nextFreeNumber([], 1)).toBe('1')
  })
  it('works on the row without a floor', () => {
    expect(nextFreeNumber(at(null, '1000', '999'), null)).toBe('1001')
  })
})

describe('ruleSummary', () => {
  it('counts floors without floor 0', () => {
    const s = ruleSummary([
      { floorFrom: -2, floorTo: -1, perFloor: 8, type: 'parking' },
      { floorFrom: -1, floorTo: 1, perFloor: 1, type: 'technical' },
      { floorFrom: 3, floorTo: 25, perFloor: 6, type: 'apartment' },
    ])
    expect(s).toMatchObject({ parking: 16, technical: 2, apartment: 138, nonresidential: 0, storage: 0 })
  })
  it('ignores a rule that is not filled in', () => {
    expect(ruleSummary([{ floorFrom: 5, floorTo: 2, perFloor: 4, type: 'apartment' }]).apartment).toBe(0)
  })
})
