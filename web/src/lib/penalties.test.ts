import { describe, expect, it } from 'vitest'
import type { MyPenalty } from '../api/myPenalties'
import { currentEnd, showPenaltiesCard } from './penalties'

const now = new Date('2026-11-29T12:00:00Z')
const daysAgo = (n: number) => new Date(now.getTime() - n * 24 * 3600 * 1000).toISOString()
const mine = (over: Partial<MyPenalty> = {}): MyPenalty => ({
  id: 1, kind: 'mute', state: 'expired', annulled: false, chats: [], startsAt: daysAgo(91), endsAt: daysAgo(90), rule: null,
  note: '', appeal: null, appealable: false, appealUntil: null, ...over,
})

describe('showPenaltiesCard', () => {
  it('hides old finished penalties', () => {
    expect(showPenaltiesCard([mine()], now)).toBe(false)
    expect(showPenaltiesCard([], now)).toBe(false)
  })
  it('shows an old penalty still in force', () => {
    expect(showPenaltiesCard([mine({ state: 'active', endsAt: null })], now)).toBe(true)
  })
  it('shows an old penalty with an open appeal', () => {
    expect(showPenaltiesCard([mine({ appeal: { state: 'open', text: 'x', answer: '', createdAt: daysAgo(1), decidedAt: null } })], now)).toBe(true)
  })
  it('shows a recent penalty', () => {
    expect(showPenaltiesCard([mine({ startsAt: daysAgo(10) })], now)).toBe(true)
  })
})

describe('currentEnd for the cabinet', () => {
  it('takes the latest end of the chats in force', () => {
    const p = mine({ state: 'active', endsAt: '2026-11-30T12:00:00Z', chats: [
      { title: 'a', state: 'active', endsAt: '2026-12-01T12:00:00Z' },
      { title: 'b', state: 'lifted', endsAt: '2026-12-05T12:00:00Z' },
    ] })
    expect(currentEnd(p)).toBe('2026-12-01T12:00:00Z')
    expect(currentEnd(mine({ ...p, chats: [{ title: 'a', state: 'active', endsAt: null }] }))).toBeNull()
    expect(currentEnd(mine({ ...p, chats: [] }))).toBe('2026-11-30T12:00:00Z')
  })
})
