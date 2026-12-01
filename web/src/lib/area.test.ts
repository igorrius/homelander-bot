import { describe, expect, it } from 'vitest'
import { areaToNumber, decimalSeparator, formatArea, formatAreaNumber, numberToArea } from './area'

describe('area', () => {
  it('formats hundredths of m² per language', () => {
    expect(formatArea(4550, 'uk')).toMatch(/^45,5\s?м²$/)
    expect(formatArea(4550, 'en')).toBe('45.5\u00a0m²')
    expect(formatArea(123456789, 'en')).toBe('1,234,567.89\u00a0m²')
    expect(formatArea(100, 'en')).toBe('1\u00a0m²')
    expect(formatArea(null, 'en')).toBe('—')
    expect(formatAreaNumber(4550, 'uk')).toBe('45,5')
  })

  it('converts between hundredths and the input', () => {
    expect(areaToNumber(4550)).toBe(45.5)
    expect(areaToNumber(null)).toBe('')
    expect(numberToArea(45.555)).toBe(4556)
    expect(numberToArea(45.5)).toBe(4550)
    expect(numberToArea('')).toBeNull()
    expect(numberToArea('45.5')).toBe(4550)
  })

  it('knows the decimal separator', () => {
    expect(decimalSeparator('uk')).toBe(',')
    expect(decimalSeparator('en')).toBe('.')
  })
})
