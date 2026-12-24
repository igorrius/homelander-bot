import { afterEach, describe, expect, it, vi } from 'vitest'
import { installStaleReleaseHandler, isChunkLoadError, loadFresh, reloadForNewRelease, resetStaleReload } from './staleBuild'

const chunkError = () => new TypeError('Failed to fetch dynamically imported module: https://x.test/assets/FeedPage-abc123.js')

/** Settles within a tick, or 'pending'. */
async function settle<T>(p: Promise<T>): Promise<T | 'pending'> {
  return Promise.race([p, new Promise<'pending'>((r) => setTimeout(() => r('pending'), 20))])
}

afterEach(() => resetStaleReload())

describe('isChunkLoadError', () => {
  it('knows the browsers’ wording for a missing file', () => {
    expect(isChunkLoadError(chunkError())).toBe(true)
    expect(isChunkLoadError(new TypeError('error loading dynamically imported module: /assets/a.js'))).toBe(true)
    expect(isChunkLoadError(new TypeError('Importing a module script failed.'))).toBe(true)
    expect(isChunkLoadError(new Error('Unable to preload CSS for /assets/a.css'))).toBe(true)
  })

  it('leaves other errors alone', () => {
    expect(isChunkLoadError(new Error('boom'))).toBe(false)
    expect(isChunkLoadError('Failed to fetch dynamically imported module')).toBe(false)
    expect(isChunkLoadError(undefined)).toBe(false)
  })
})

describe('loadFresh', () => {
  it('passes a loaded module through', async () => {
    const reload = vi.fn()
    resetStaleReload(reload)
    await expect(loadFresh(() => Promise.resolve({ ok: 1 }))).resolves.toEqual({ ok: 1 })
    expect(reload).not.toHaveBeenCalled()
  })

  it('reloads the page once when a file of an old release is gone, and waits for it', async () => {
    const reload = vi.fn()
    resetStaleReload(reload)
    expect(await settle(loadFresh(() => Promise.reject(chunkError())))).toBe('pending')
    expect(reload).toHaveBeenCalledTimes(1)
    // More failures while the reload is on its way do not reload again.
    expect(await settle(loadFresh(() => Promise.reject(chunkError())))).toBe('pending')
    expect(reload).toHaveBeenCalledTimes(1)
  })

  it('waits for the reload when Vite gives nothing for a file it could not load', async () => {
    resetStaleReload(vi.fn())
    reloadForNewRelease()
    expect(await settle(loadFresh(() => Promise.resolve(undefined)))).toBe('pending')
  })

  it('does not loop: right after a reload the error is shown', async () => {
    const reload = vi.fn()
    resetStaleReload(reload)
    sessionStorage.setItem('homelander.staleReload', String(Date.now() - 1000))
    await expect(loadFresh(() => Promise.reject(chunkError()))).rejects.toThrow(/dynamically imported/)
    expect(reload).not.toHaveBeenCalled()
  })

  it('reloads again once the last reload is long past', () => {
    const reload = vi.fn()
    resetStaleReload(reload)
    sessionStorage.setItem('homelander.staleReload', String(Date.now() - 60_000))
    expect(reloadForNewRelease()).toBe(true)
    expect(reload).toHaveBeenCalledTimes(1)
  })

  it('lets other errors through without reloading', async () => {
    const reload = vi.fn()
    resetStaleReload(reload)
    await expect(loadFresh(() => Promise.reject(new Error('boom')))).rejects.toThrow('boom')
    expect(reload).not.toHaveBeenCalled()
  })
})

describe('installStaleReleaseHandler', () => {
  it('reloads on Vite’s preload error and keeps it from being thrown', () => {
    const reload = vi.fn()
    resetStaleReload(reload)
    installStaleReleaseHandler()
    const e = new Event('vite:preloadError', { cancelable: true })
    window.dispatchEvent(e)
    expect(reload).toHaveBeenCalledTimes(1)
    expect(e.defaultPrevented).toBe(true)
  })
})
