import { describe, expect, it } from 'vitest'
import { formatShare, parseShare, sumShares } from './share'

describe('shares', () => {
  it('formats as a fraction', () => {
    expect(formatShare(2, 5)).toBe('2/5')
  })

  it('parses fractions and whole shares', () => {
    expect(parseShare(' 2 / 5 ')).toEqual({ num: 2, den: 5 })
    expect(parseShare('1')).toEqual({ num: 1, den: 1 })
    expect(parseShare('1/1')).toEqual({ num: 1, den: 1 })
    expect(parseShare('0/3')).toBeNull()
    expect(parseShare('4/3')).toBeNull()
    expect(parseShare('1/10001')).toBeNull()
    expect(parseShare('a/b')).toBeNull()
    expect(parseShare('0.5')).toBeNull()
  })

  it('adds exactly', () => {
    expect(sumShares([{ num: 1, den: 3 }, { num: 2, den: 3 }])).toBe('1/1')
    expect(sumShares([{ num: 1, den: 3 }, { num: 1, den: 3 }])).toBe('2/3')
    expect(sumShares([])).toBe('0/1')
  })
})
