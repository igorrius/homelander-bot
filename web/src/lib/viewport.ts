/**
 * Lets floating dropdowns (selects, menus, popovers) follow the on-screen keyboard.
 *
 * On a phone the keyboard only shrinks the visual viewport: the window gets no resize
 * event (iOS, and Chrome on Android by default), so a dropdown placed before the keyboard
 * came up stays where the keyboard now covers it. Floating UI already measures the
 * visual viewport and repositions on window resize, so passing the visual viewport's
 * changes on as a window resize is enough for it to flip the dropdown into view.
 */
export function installVisualViewportBridge(win: Window = window): () => void {
  const vv = win.visualViewport
  if (!vv) return () => {}
  let frame = 0
  const relay = () => {
    if (frame) return
    frame = win.requestAnimationFrame(() => {
      frame = 0
      win.dispatchEvent(new Event('resize'))
    })
  }
  vv.addEventListener('resize', relay)
  vv.addEventListener('scroll', relay)
  return () => {
    vv.removeEventListener('resize', relay)
    vv.removeEventListener('scroll', relay)
    if (frame) win.cancelAnimationFrame(frame)
  }
}
