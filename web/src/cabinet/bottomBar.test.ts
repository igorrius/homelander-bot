import { describe, expect, it } from 'vitest'
import { defaultMenu, layoutBar, orderItems, parseActionItem } from './bottomBar'

const items = (...ids: string[]) => ids.map((id) => ({ id }))
const ids = (list: { id: string }[]) => list.map((i) => i.id)

describe('bottom bar', () => {
  it('puts the cabinet in the middle by default, the rest in the system order', () => {
    const l = layoutBar(items('cabinet', 'feed', 'polls', 'site'), defaultMenu)
    expect(l.center?.id).toBe('cabinet')
    expect(ids(l.side)).toEqual(['feed', 'polls', 'site'])
    expect(l.more).toEqual([])
  })

  it('puts the chosen item in the middle and follows the chosen order', () => {
    const l = layoutBar(items('cabinet', 'feed', 'polls', 'questionnaires', 'site'), { center: 'site', order: ['polls', 'cabinet'] })
    expect(l.center?.id).toBe('site')
    expect(ids(l.side)).toEqual(['polls', 'cabinet', 'feed', 'questionnaires'])
  })

  it('falls back to the cabinet when the chosen item is not there', () => {
    expect(layoutBar(items('cabinet', 'site'), { center: 'vehicles', order: [] }).center?.id).toBe('cabinet')
  })

  it('keeps three beside the middle and moves the rest behind "More"', () => {
    const l = layoutBar(items('cabinet', 'feed', 'polls', 'questionnaires', 'projects', 'vehicles', 'site'), defaultMenu)
    expect(ids(l.side)).toEqual(['feed', 'polls', 'questionnaires'])
    expect(ids(l.more)).toEqual(['projects', 'vehicles', 'site'])
  })

  it('orders listed items first and keeps the others as they came', () => {
    expect(ids(orderItems(items('a', 'b', 'c', 'd'), ['c', 'x', 'a']))).toEqual(['c', 'a', 'b', 'd'])
  })

  it('reads module action items', () => {
    expect(parseActionItem('action:gate:open')).toEqual({ module: 'gate', name: 'open' })
    expect(parseActionItem('site')).toBeNull()
  })
})
