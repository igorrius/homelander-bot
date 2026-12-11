import { describe, expect, it, vi } from 'vitest'
import { installVisualViewportBridge } from './viewport'

function fakeWindow() {
  const vv = new EventTarget()
  const win = new EventTarget() as unknown as Window & EventTarget
  const frames: FrameRequestCallback[] = []
  Object.assign(win, {
    visualViewport: vv,
    requestAnimationFrame: (cb: FrameRequestCallback) => frames.push(cb),
    cancelAnimationFrame: vi.fn(),
  })
  const flush = () => frames.splice(0).forEach((cb) => cb(0))
  return { win, vv, flush }
}

describe('installVisualViewportBridge', () => {
  it('passes a keyboard-driven viewport change on as one window resize per frame', () => {
    const { win, vv, flush } = fakeWindow()
    const onResize = vi.fn()
    win.addEventListener('resize', onResize)
    installVisualViewportBridge(win)

    vv.dispatchEvent(new Event('resize'))
    vv.dispatchEvent(new Event('scroll'))
    expect(onResize).not.toHaveBeenCalled()
    flush()
    expect(onResize).toHaveBeenCalledTimes(1)
  })

  it('stops after being removed', () => {
    const { win, vv, flush } = fakeWindow()
    const onResize = vi.fn()
    win.addEventListener('resize', onResize)
    installVisualViewportBridge(win)()

    vv.dispatchEvent(new Event('resize'))
    flush()
    expect(onResize).not.toHaveBeenCalled()
  })

  it('does nothing where there is no visual viewport', () => {
    const win = new EventTarget() as unknown as Window
    expect(() => installVisualViewportBridge(win)()).not.toThrow()
  })
})
