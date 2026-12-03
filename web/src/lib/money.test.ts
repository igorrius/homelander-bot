import { describe, expect, it } from 'vitest'
import { currencySign, formatMoney, fromMinor, percentOf, toMinor } from './money'

const plain = (s: string) => s.replace(/\s/g, ' ')

describe('money', () => {
  it('formats minor units in the language, without decimals when whole', () => {
    expect(plain(formatMoney(2500000, 'UAH', 'uk'))).toMatch(/^25 000 (грн|₴)/)
    expect(plain(formatMoney(1250050, 'UAH', 'uk'))).toMatch(/^12 500,50/)
    expect(formatMoney(1250050, 'EUR', 'en')).toBe('€12,500.50')
  })
  it('falls back to the code for an unknown currency', () => {
    expect(formatMoney(100, 'ZZ1', 'en')).toBe('1 ZZ1')
  })
  it('converts typed amounts', () => {
    expect(toMinor(250.5)).toBe(25050)
    expect(toMinor(0.1 + 0.2)).toBe(30)
    expect(fromMinor(25050)).toBe(250.5)
    expect(fromMinor(null)).toBe('')
  })
  it('works out the share collected', () => {
    expect(percentOf(1840000, 2500000)).toBe(73)
    expect(percentOf(3000, 2000)).toBe(100)
    expect(percentOf(100, null)).toBe(0)
  })
})

describe('currencySign', () => {
  it('shows the currency as amounts show it in the language', () => {
    for (const lang of ['uk', 'en']) {
      expect(formatMoney(50000, 'UAH', lang)).toContain(currencySign('UAH', lang))
    }
    expect(currencySign('UAH', 'en')).not.toBe('')
    expect(currencySign('XYZ1', 'uk')).toBe('XYZ1')
  })
})
