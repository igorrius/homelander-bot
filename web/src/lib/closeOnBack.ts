import { useEffect, useRef } from 'react'

/*
 * Back with something open on top of the page closes that, as in any Android app, instead of leaving
 * the page under it. The browser's CloseWatcher is told about the back button without a history
 * entry; where there is none (iOS, older browsers) back works as before.
 */

interface Watcher {
  onclose: (() => void) | null
  destroy(): void
}

/** A watcher of the phone's back button; null on a computer (Escape already works there) or without support. */
function watch(onClose: () => void): Watcher | null {
  const W = (window as { CloseWatcher?: new () => Watcher }).CloseWatcher
  if (!W || !window.matchMedia('(pointer: coarse)').matches) return null
  const w = new W()
  w.onclose = onClose
  return w
}

/** Closes something of ours (the panel's side menu) on back while it is open. */
export function useCloseOnBack(opened: boolean, close: () => void) {
  const ref = useRef(close)
  useEffect(() => {
    ref.current = close
  })
  useEffect(() => {
    if (!opened) return
    const w = watch(() => ref.current())
    return () => w?.destroy()
  }, [opened])
}

const DIALOG = '[aria-modal="true"]'
/** A closed dialog leaves the page after its transition. */
const GONE_MS = 400

/**
 * Makes back close the dialog or sheet on top, for every dialog of the app at once. One that offers no
 * way to close it (no button, closeOnEscape off) stays, and so does the page under it.
 */
export function installBackClosesDialogs(): () => void {
  let watcher: Watcher | null = null
  let timer: ReturnType<typeof setTimeout> | undefined
  const sync = () => {
    const open = document.querySelector(DIALOG) !== null
    if (!open) {
      watcher?.destroy()
      watcher = null
    } else if (!watcher && timer === undefined) {
      watcher = watch(() => {
        watcher = null
        // Another dialog under this one needs a watcher of its own, once this one is gone.
        timer = setTimeout(() => {
          timer = undefined
          sync()
        }, GONE_MS)
        const top = [...document.querySelectorAll(DIALOG)].at(-1)
        // Its own close button, because Escape would close every open dialog; the search has only Escape.
        const x = top?.querySelector<HTMLElement>('.mantine-Modal-close, .mantine-Drawer-close')
        if (x) x.click()
        else top?.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
      })
    }
  }
  const observer = new MutationObserver(sync)
  observer.observe(document.body, { childList: true, subtree: true })
  return () => {
    observer.disconnect()
    clearTimeout(timer)
    watcher?.destroy()
  }
}
