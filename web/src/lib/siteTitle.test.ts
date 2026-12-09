import { describe, expect, it } from 'vitest'
import { siteTitle } from './siteTitle'

describe('siteTitle', () => {
  const titles = { '/': 'Oak Street', '/contacts': 'Contacts' }
  const pages = ['/', '/contacts', '/about']
  it('names a site page by its own title', () => {
    expect(siteTitle('/', titles, pages, 'Oak')).toBe('Oak Street')
    expect(siteTitle('/contacts/', titles, pages, 'Oak')).toBe('Contacts')
  })
  it('falls back to the community name', () => {
    expect(siteTitle('/about', titles, pages, 'Oak')).toBe('Oak')
    expect(siteTitle('/my/feed', titles, pages, 'Oak')).toBe('Oak')
    expect(siteTitle('/', titles, [], 'Oak')).toBe('Oak')
  })
})
