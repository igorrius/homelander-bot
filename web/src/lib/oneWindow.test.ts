import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { installOneWindow } from './oneWindow'

/** The target the browser would follow the link with, after every handler. */
function followed(html: string, init: MouseEventInit = {}): string {
  document.body.innerHTML = html
  let target = ''
  const last = (e: Event) => {
    target = document.querySelector('a')!.target
    e.preventDefault()
  }
  window.addEventListener('click', last, { once: true })
  document.querySelector('a')!.firstElementChild!.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, ...init }))
  return target
}

const own = '<a href="/documents/abc" target="_blank"><b>Charter</b></a>'

describe('one window of the installed app', () => {
  let remove = () => {}
  let media: string[]
  beforeEach(() => {
    media = ['standalone', 'coarse']
    const real = window.matchMedia.bind(window)
    vi.spyOn(window, 'matchMedia').mockImplementation((q) => ({ ...real(q), matches: media.some((m) => q.includes(m)) }))
    remove = installOneWindow()
  })
  afterEach(() => {
    remove()
    vi.restoreAllMocks()
    document.body.innerHTML = ''
  })

  it('opens our own file in the same window and puts the target back', async () => {
    expect(followed(own)).toBe('_self')
    await new Promise((r) => setTimeout(r, 0))
    expect(document.querySelector('a')!.target).toBe('_blank')
  })

  it('leaves another site, a download and a modified click alone', () => {
    expect(followed('<a href="https://example.org/" target="_blank"><b>x</b></a>')).toBe('_blank')
    expect(followed('<a href="/f/1" download target="_blank"><b>x</b></a>')).toBe('_blank')
    expect(followed(own, { ctrlKey: true })).toBe('_blank')
  })

  it('changes nothing in a browser tab, on a computer or on an iPhone', () => {
    media = ['coarse']
    expect(followed(own)).toBe('_blank')
    media = ['standalone']
    expect(followed(own)).toBe('_blank')
    media = ['standalone', 'coarse']
    vi.spyOn(navigator, 'userAgent', 'get').mockReturnValue('Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X)')
    expect(followed(own)).toBe('_blank')
  })
})
