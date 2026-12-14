import { describe, expect, it } from 'vitest'
import { visibleCards } from './homeCards'

const keys = (input: Parameters<typeof visibleCards>[0]) => visibleCards(input).map((c) => c.key)

describe('visibleCards', () => {
  it('keeps only the cards that need nothing for a person with no modules and no residency', () => {
    expect(keys({ modules: [], resident: false })).toEqual(['consent', 'modulePages', 'install', 'profile'])
  })

  it('shows the feed card only while the feed module is in the list', () => {
    expect(keys({ modules: [], resident: true })).not.toContain('feed')
    expect(keys({ modules: ['feed'], resident: false })).toContain('feed')
  })

  it('shows the home card only to a resident', () => {
    expect(keys({ modules: ['feed'], resident: false })).not.toContain('myHome')
    expect(keys({ modules: [], resident: true })).toContain('myHome')
  })

  it('keeps voting and actions to residents: a role holder without residency sees the rest read-only', () => {
    const staff = keys({ modules: ['feed', 'polls', 'pages', 'vehicles'], resident: false })
    expect(staff).toContain('feed')
    expect(staff).toContain('pages')
    for (const k of ['polls', 'actions', 'vehicleCalls', 'myHome']) expect(staff).not.toContain(k)
  })
})
