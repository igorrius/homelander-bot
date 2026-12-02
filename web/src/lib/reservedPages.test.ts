import { describe, expect, it } from 'vitest'
import goSrc from '../../../internal/domain/page.go?raw'
import app from '../App.tsx?raw'
import { modulePages, reservedPages } from './reservedPages'

const goNames = (name: string) => {
  const block = goSrc.slice(goSrc.indexOf(`${name} = []string{`))
  return [...block.slice(0, block.indexOf('}')).matchAll(/"([a-z]+)"/g)].map((m) => m[1])
}

describe('reservedPages', () => {
  it('covers every top-level app route', () => {
    const tops = [...app.matchAll(/<Route path="\/([a-z0-9-]+)/g)].map((m) => m[1])
    expect(tops.length).toBeGreaterThan(3)
    // A module's default page (/projects) is not reserved outright: a site that already has one keeps it.
    for (const top of tops) expect([...reservedPages, ...modulePages]).toContain(top)
  })

  it('matches the server lists', () => {
    expect([...reservedPages].sort()).toEqual(goNames('ReservedPageNames').sort())
    expect([...modulePages].sort()).toEqual(goNames('ModulePageNames').sort())
  })
})
