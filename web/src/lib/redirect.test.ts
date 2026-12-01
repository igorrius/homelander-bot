import { describe, expect, it } from 'vitest'
import { safeNext } from './redirect'

describe('safeNext', () => {
  it('keeps same-site paths', () => {
    for (const p of ['/', '/my', '/my/feed/3?x=1#top', '/admin/users?page=2']) expect(safeNext(p)).toBe(p)
  })

  it('refuses other origins and anything a URL parser could turn into one', () => {
    for (const p of [
      null,
      '',
      'my',
      'https://evil.example',
      '//evil.example',
      '/\\evil.example',
      '/\t/evil.example',
      '/\n/evil.example',
      '/\r/evil.example',
      '/my\\..\\..\\evil',
      '/ /evil.example',
      '/\u0000',
      '/\u007f',
    ])
      expect(safeNext(p)).toBeNull()
  })

  it('refuses a tab that a URL parser drops on the way to a host', () => {
    expect(new URL('/\t/evil.example', 'https://home.example').host).toBe('evil.example')
    expect(safeNext('/\t/evil.example')).toBeNull()
  })
})
