/// <reference types="node" />
import { existsSync, readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'
import { helpRules, helpTarget, helpUrl, type HelpTarget } from './help'

const web = resolve(import.meta.dirname, '../..')
const docs = resolve(web, '../docs')

// The same slugify as docs/.vitepress/config.mts, so an English heading's anchor is known here.
function slugify(text: string): string {
  return text
    .normalize('NFKD')
    .replace(/[\u0300-\u036F]/g, '')
    // oxlint-disable-next-line no-control-regex -- strips control characters, as VitePress does
    .replace(/[\u0000-\u001f]/g, '')
    .replace(/[\s~`!@#$%^&*()\-_+=[\]{}|\\;:"'“”‘’<>,.?/]+/g, '-')
    .replace(/-{2,}/g, '-')
    .replace(/^-+|-+$/g, '')
    .toLowerCase()
}

/** The anchors of a docs page: explicit {#ids} and, in English, the headings' slugs. */
function anchors(file: string, slugs: boolean): Set<string> {
  const out = new Set<string>()
  let fenced = false
  for (const line of readFileSync(file, 'utf8').split('\n')) {
    if (line.startsWith('```')) fenced = !fenced
    const m = !fenced && /^#{1,6}\s+(.*?)\s*(?:\{#([\w-]+)\})?\s*$/.exec(line)
    if (!m) continue
    if (m[2]) out.add(m[2])
    else if (slugs) out.add(slugify(m[1]))
  }
  return out
}

/** The panel's and the cabinet's routes, as App.tsx declares them. */
function appRoutes(): string[] {
  const app = readFileSync(resolve(web, 'src/App.tsx'), 'utf8')
  const routes: string[] = []
  for (const base of ['/admin', '/my']) {
    const start = app.indexOf(`<Route path="${base}" `)
    const block = app.slice(start, app.indexOf('</Route>', start))
    for (const line of block.split('\n').slice(1)) {
      if (line.includes('<Navigate')) continue
      if (/<Route index /.test(line)) routes.push(base)
      const m = /<Route path="([^"]+)"/.exec(line)
      if (m && m[1] !== '*') routes.push(`${base}/${m[1]}`)
    }
  }
  return routes
}

/** Every place the rules point at, tabs included. */
function allTargets(): HelpTarget[] {
  return helpRules.flatMap((r) => [
    { page: r.page, anchor: r.anchor },
    ...Object.keys(r.tabs ?? {}).map((tab) => helpTarget(r.path.replace(/:\w+/g, '1'), `?tab=${tab}`)!),
  ])
}

describe('help links', () => {
  it('cover every screen of the panel and the cabinet', () => {
    const routes = appRoutes()
    expect(routes.length).toBeGreaterThan(50)
    const missing = routes.filter((p) => !helpTarget(p.replace(/:\w+/g, '1')))
    expect(missing).toEqual([])
  })

  it('point at pages and anchors that exist in both languages', () => {
    const broken: string[] = []
    for (const t of allTargets()) {
      for (const [dir, slugs] of [['', true], ['uk/', false]] as const) {
        const file = resolve(docs, `${dir}${t.page}.md`)
        if (!existsSync(file)) broken.push(`${dir}${t.page}.md is missing`)
        else if (t.anchor && !anchors(file, slugs).has(t.anchor)) broken.push(`${dir}${t.page}.md has no #${t.anchor}`)
      }
    }
    expect([...new Set(broken)]).toEqual([])
  })

  it('pick the most specific rule and the tab', () => {
    expect(helpTarget('/admin/users/7')).toEqual({ page: 'guide/people', anchor: 'the-user-card' })
    expect(helpTarget('/admin/modules/pages/settings')).toEqual({ page: 'guide/modules', anchor: 'chat-rules' })
    expect(helpTarget('/admin/modules/penalties', '?tab=appeals')).toEqual({ page: 'guide/penalties', anchor: 'appeals' })
    expect(helpTarget('/admin/modules/polls/3', '?tab=report')).toEqual({ page: 'guide/reports', anchor: 'poll' })
    expect(helpTarget('/admin/modules/polls/3', '?tab=unknown')).toEqual({ page: 'guide/polls', anchor: 'while-it-runs' })
    expect(helpTarget('/register')).toBeUndefined()
  })

  it('build the address in the interface language', () => {
    expect(helpUrl({ page: 'guide/index', anchor: 'audit-log' }, 'en')).toBe('https://igorrius.github.io/homelander-bot/guide/#audit-log')
    expect(helpUrl({ page: 'residents', anchor: 'polls' }, 'uk')).toBe('https://igorrius.github.io/homelander-bot/uk/residents#polls')
    expect(helpUrl({ page: 'guide/chats' }, 'uk')).toBe('https://igorrius.github.io/homelander-bot/uk/guide/chats')
  })
})
