import { describe, expect, it } from 'vitest'
import { dateTimePlaceholder, formatDateTimeInput, parseDateTimeInput, parseTime, uses12Hours } from './dateTime'

describe('date and time input', () => {
  it('writes 24 hours in Ukrainian and AM/PM in English', () => {
    expect(uses12Hours('uk')).toBe(false)
    expect(uses12Hours('en')).toBe(true)
    expect(formatDateTimeInput('2023-06-15T18:05', 'uk')).toBe('15.06.2023 18:05')
    expect(formatDateTimeInput('2023-06-15T00:30', 'uk')).toBe('15.06.2023 00:30')
    expect(formatDateTimeInput('2023-06-15T18:05', 'en')).toBe('06/15/2023 6:05 PM')
    expect(formatDateTimeInput('2023-06-15T00:30', 'en')).toBe('06/15/2023 12:30 AM')
    expect(formatDateTimeInput('2023-06-15T12:00', 'en')).toBe('06/15/2023 12:00 PM')
    expect(formatDateTimeInput('', 'uk')).toBe('')
    expect(formatDateTimeInput('2023-06-15', 'uk')).toBe('')
  })

  it('reads what people type, back to the datetime-local form', () => {
    expect(parseDateTimeInput('15.06.2023 18:05', 'uk')).toBe('2023-06-15T18:05')
    expect(parseDateTimeInput(' 5.6.2023,  9.30 ', 'uk')).toBe('2023-06-05T09:30')
    expect(parseDateTimeInput('15062023 18:05', 'uk')).toBe('2023-06-15T18:05')
    expect(parseDateTimeInput('06/15/2023 6:05 PM', 'en')).toBe('2023-06-15T18:05')
    expect(parseDateTimeInput('06/15/2023 18:05', 'en')).toBe('2023-06-15T18:05')
    expect(parseDateTimeInput('06/15/2023 12am', 'en')).toBe('2023-06-15T00:00')
    // What it writes, it reads.
    for (const lang of ['uk', 'en']) {
      for (const v of ['2026-12-03T00:00', '2026-12-03T11:59', '2026-12-03T12:00', '2026-12-31T23:59']) {
        expect(parseDateTimeInput(formatDateTimeInput(v, lang), lang)).toBe(v)
      }
    }
  })

  it('refuses what is not a date and time', () => {
    expect(parseDateTimeInput('15.06.2023', 'uk')).toBeNull()
    expect(parseDateTimeInput('15.06.2023 18', 'uk')).toBeNull()
    expect(parseDateTimeInput('15.06.2023 24:00', 'uk')).toBeNull()
    expect(parseDateTimeInput('15.06.2023 18:60', 'uk')).toBeNull()
    expect(parseDateTimeInput('31.02.2023 18:00', 'uk')).toBeNull()
    expect(parseDateTimeInput('06/15/2023 13:00 PM', 'en')).toBeNull()
    expect(parseDateTimeInput('', 'uk')).toBeNull()
    expect(parseTime('0 am')).toBeNull()
  })

  it('shows the format as the placeholder', () => {
    const t = (k: string) => ({ 'common.datePart.day': 'дд', 'common.datePart.month': 'мм', 'common.datePart.year': 'рррр',
      'common.timePart.hour': 'гг', 'common.timePart.minute': 'хх', 'common.timePart.period': 'AM/PM' })[k] ?? k
    expect(dateTimePlaceholder('uk', t)).toBe('дд.мм.рррр гг:хх')
    expect(dateTimePlaceholder('en', t)).toBe('мм/дд/рррр гг:хх AM/PM')
  })
})
