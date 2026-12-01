import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../i18n'
import type { PremiseRule } from '../api/types'
import { entranceLabel, entranceRanges, generate, hasProblems, nextFreeNumber, premisePlace, ruleProblems, ruleSummary } from './premises'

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
  it('counts every floor, the ground floor 0 too', () => {
    const s = ruleSummary([
      { floorFrom: -2, floorTo: -1, perFloor: 8, type: 'parking' },
      { floorFrom: -1, floorTo: 1, perFloor: 1, type: 'technical' },
      { floorFrom: 3, floorTo: 25, perFloor: 6, type: 'apartment' },
    ])
    expect(s).toMatchObject({ parking: 16, technical: 3, apartment: 138, nonresidential: 0, storage: 0 })
  })
  it('numbers through a ground floor exception, as the server does', () => {
    const made = generate({ floorFrom: 0, floorTo: 2, perFloor: 2, type: 'apartment', start: 26, entranceFrom: 4, entranceTo: 4,
      exceptions: [{ entrance: 4, floor: 0, count: 3 }] })
    expect(made.map((m) => `${m.floor}:${m.number}`)).toEqual(['0:26', '0:27', '0:28', '1:29', '1:30', '2:31', '2:32'])
  })
  it('ignores a rule that is not filled in', () => {
    expect(ruleSummary([{ floorFrom: 5, floorTo: 2, perFloor: 4, type: 'apartment' }]).apartment).toBe(0)
  })
})

/** A five-storey house with four entrances, two flats a floor, one flat on floor 1 of entrance 2. */
const fourEntrances: PremiseRule = {
  id: 0, floorFrom: 1, floorTo: 5, perFloor: 2, type: 'apartment', prefix: '', start: 1, entranceFrom: 1, entranceTo: 4,
  exceptions: [{ entrance: 2, floor: 1, count: 1 }],
}

describe('rules with entrances', () => {
  it('number entrance by entrance, and an exception shifts the numbers after it', () => {
    const made = generate(fourEntrances)
    expect(made).toHaveLength(39)
    expect(made.find((p) => p.number === '11')).toEqual({ entrance: 2, floor: 1, number: '11' })
    expect(made.find((p) => p.number === '12')).toEqual({ entrance: 2, floor: 2, number: '12' })
    expect(made.find((p) => p.number === '20')).toEqual({ entrance: 3, floor: 1, number: '20' })
    expect(ruleSummary([fourEntrances]).apartment).toBe(39)
  })
  it('show the range of every entrance', () => {
    const shops: PremiseRule = { ...fourEntrances, floorFrom: 1, floorTo: 1, perFloor: 1, type: 'nonresidential', prefix: 'Н-', exceptions: [] }
    expect(entranceRanges([fourEntrances, shops])).toEqual([
      { entrance: 1, ranges: ['1–10', 'Н-1'] },
      { entrance: 2, ranges: ['11–19', 'Н-2'] },
      { entrance: 3, ranges: ['20–29', 'Н-3'] },
      { entrance: 4, ranges: ['30–39', 'Н-4'] },
    ])
  })
  it('without entrances honour exceptions too', () => {
    const plain: PremiseRule = { ...fourEntrances, entranceFrom: null, entranceTo: null, perFloor: 4, floorTo: 3, exceptions: [{ entrance: null, floor: 1, count: 0 }] }
    expect(generate(plain).map((p) => p.floor)).toEqual([2, 2, 2, 2, 3, 3, 3, 3])
    expect(entranceRanges([plain])).toEqual([])
  })
})

describe('entrance labels', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })
  const t = i18n.t.bind(i18n)
  it('name an entrance by its name or number', () => {
    expect(entranceLabel(t, { number: 2, name: '' })).toBe("Під'їзд 2")
    expect(entranceLabel(t, { number: 2, name: '' }, true)).toBe("під'їзд 2")
    expect(entranceLabel(t, { number: 1, name: 'Секція А' }, true)).toBe('Секція А')
  })
  it('add the entrance to a premise with its house', () => {
    expect(premisePlace(t, { houseName: 'Будинок 2', entranceNumber: 2, entranceName: '', number: '17', type: 'apartment' })).toBe("Будинок 2 · під'їзд 2 · кв. 17")
    expect(premisePlace(t, { houseName: 'Будинок 1', entranceNumber: 1, entranceName: 'Секція А', number: '5', type: 'apartment' })).toBe('Будинок 1 · Секція А · кв. 5')
    expect(premisePlace(t, { houseName: 'Будинок 1', number: '5', type: 'apartment' })).toBe('Будинок 1 · кв. 5')
  })
})

describe('ruleProblems', () => {
  const rule = { floorFrom: 1, floorTo: 5, perFloor: 2, type: 'apartment' as const, entranceFrom: 1, entranceTo: 3 }
  it('finds nothing wrong with a good rule', () => {
    expect(hasProblems(ruleProblems({ ...rule, exceptions: [{ entrance: 2, floor: 1, count: 1 }] }))).toBe(false)
  })
  it('marks exceptions outside the rule, with bad counts and twice on one place', () => {
    const p = ruleProblems({ ...rule, exceptions: [
      { entrance: 4, floor: 0, count: 3 }, { entrance: 1, floor: 0, count: 1 }, { entrance: 1, floor: 2, count: 101 },
      { entrance: 2, floor: 1, count: 1 }, { entrance: 2, floor: 1, count: 0 },
    ] })
    expect(p.exceptions).toEqual({ 0: 'exceptionOutside', 1: 'exceptionOutside', 2: 'exceptionCountInvalid', 4: 'exceptionDuplicate' })
  })
  it('marks a rule with floors backwards or half an entrance range', () => {
    expect(ruleProblems({ ...rule, floorFrom: 5, floorTo: 1 }).rule).toBe('ruleInvalid')
    expect(ruleProblems({ ...rule, entranceTo: null }).rule).toBe('ruleInvalid')
  })
})
