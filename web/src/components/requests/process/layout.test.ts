import { describe, expect, it } from 'vitest'
import type { Process } from '../../../api/requests'
import { autoLayout } from './layout'

const n = (id: string) => ({ id, name: { en: id } })
const e = (id: string, from: string, to: string) => ({ id, from, to, who: ['author'], label: { en: id } })

describe('autoLayout', () => {
  it('puts steps left to right along the transitions and keeps everything else', () => {
    const g: Process = {
      nodes: [n('done'), n('new'), n('work')],
      edges: [e('start', 'new', 'work'), e('finish', 'work', 'done'), e('back', 'work', 'new'), e('any', '*', 'done')],
    }
    // A wide canvas: left to right.
    const out = autoLayout(g, 'en', 10)
    const x = (id: string) => out.nodes.find((v) => v.id === id)!.x!
    expect(x('new')).toBeLessThan(x('work'))
    expect(x('work')).toBeLessThan(x('done'))
    expect(out.edges).toBe(g.edges)
    expect(out.nodes.map((v) => v.id)).toEqual(['done', 'new', 'work'])
    // A tall one: top to bottom.
    const tall = autoLayout(g, 'en', 0.3)
    const y = (id: string) => tall.nodes.find((v) => v.id === id)!.y!
    expect(y('new')).toBeLessThan(y('work'))
    expect(y('work')).toBeLessThan(y('done'))
  })

  it('puts steps reached only from any step beside the stand-in, under the rest', () => {
    const g: Process = { nodes: [n('new'), n('done'), n('rejected')], edges: [e('finish', 'new', 'done'), e('reject', '*', 'rejected')] }
    const out = autoLayout(g, 'en', 10)
    const r = out.nodes.find((v) => v.id === 'rejected')!
    expect(r.y).toBeGreaterThan(Math.max(...out.nodes.filter((v) => v.id !== 'rejected').map((v) => v.y!)))
  })

  it('keeps steps that are not connected', () => {
    const out = autoLayout({ nodes: [n('a'), n('b')], edges: [] }, 'en')
    expect(out.nodes.every((v) => Number.isFinite(v.x) && Number.isFinite(v.y))).toBe(true)
  })
})
