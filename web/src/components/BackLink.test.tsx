import { screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import en from '../locales/en.json'
import uk from '../locales/uk.json'
import { renderWithProviders } from '../test/render'
import { BackLink } from './BackLink'

describe('BackLink', () => {
  it('draws an arrow icon instead of a text glyph', () => {
    renderWithProviders(<BackLink to="/admin/site?tab=pages">Сайт</BackLink>)
    const link = screen.getByRole('link', { name: 'Сайт' })
    expect(link).toHaveAttribute('href', '/admin/site?tab=pages')
    expect(link.querySelector('svg')).not.toBeNull()
  })

  it('has no back arrows typed as text anywhere in the app', () => {
    // Back arrows come only from BackLink's icon: a "←" in a component or a
    // translation means a back link was written by hand. Keep it that way.
    const sources = import.meta.glob(['../**/*.{ts,tsx}', '!../**/*.test.{ts,tsx}'], { query: '?raw', import: 'default', eager: true }) as Record<string, string>
    const found: string[] = []
    for (const [file, text] of Object.entries(sources)) {
      text.split('\n').forEach((line, i) => { if (/[←⟵⇐]|&larr;/.test(line)) found.push(`${file}:${i + 1}`) })
    }
    const texts = (node: unknown, path: string): void => {
      if (typeof node === 'string') { if (/[←⟵⇐]/.test(node)) found.push(path) } else if (node && typeof node === 'object') for (const [k, v] of Object.entries(node)) texts(v, `${path}.${k}`)
    }
    texts(uk, 'uk')
    texts(en, 'en')
    expect(Object.keys(sources).length).toBeGreaterThan(50)
    expect(found).toEqual([])
  })
})
