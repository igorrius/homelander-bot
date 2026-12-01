import { describe, expect, it } from 'vitest'
import { dayPattern, formatDayInput, parseDayInput } from './day'

describe('day input', () => {
  it('follows the language: day first with dots in Ukrainian, month first in English', () => {
    expect(dayPattern('uk')).toEqual({ order: ['day', 'month', 'year'], sep: '.' })
    expect(dayPattern('en').order).toEqual(['month', 'day', 'year'])
    expect(formatDayInput('2023-06-15', 'uk')).toBe('15.06.2023')
    expect(formatDayInput('2023-06-15', 'en')).toBe('06/15/2023')
    expect(formatDayInput('', 'uk')).toBe('')
  })

  it('reads what people type', () => {
    expect(parseDayInput('15.06.2023', 'uk')).toBe('2023-06-15')
    expect(parseDayInput('5.6.2023', 'uk')).toBe('2023-06-05')
    expect(parseDayInput('15062023', 'uk')).toBe('2023-06-15')
    expect(parseDayInput('06/15/2023', 'en')).toBe('2023-06-15')
  })

  it('refuses what is not a date', () => {
    expect(parseDayInput('31.02.2023', 'uk')).toBeNull()
    expect(parseDayInput('15.06.23', 'uk')).toBeNull()
    expect(parseDayInput('15.13.2023', 'uk')).toBeNull()
    expect(parseDayInput('abc', 'uk')).toBeNull()
    expect(parseDayInput('', 'uk')).toBeNull()
  })
})
