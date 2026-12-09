import { describe, expect, it } from 'vitest'
import { bottomBarSlots, splitBottomEntries } from './bottomBar'

describe('bottom bar', () => {
  it('fits more buttons on wider screens, never fewer than 4', () => {
    expect(bottomBarSlots(320)).toBe(4)
    expect(bottomBarSlots(360)).toBe(5)
    expect(bottomBarSlots(412)).toBe(5)
    expect(bottomBarSlots(480)).toBe(6)
    expect(bottomBarSlots(0)).toBe(4)
  })

  it('keeps every entry on the bar when they fit', () => {
    expect(splitBottomEntries([1, 2, 3, 4, 5], 5)).toEqual({ bar: [1, 2, 3, 4, 5], more: [] })
  })

  it('moves the rest behind "More", keeping one slot for it', () => {
    expect(splitBottomEntries([1, 2, 3, 4, 5, 6, 7], 5)).toEqual({ bar: [1, 2, 3, 4], more: [5, 6, 7] })
  })
})
