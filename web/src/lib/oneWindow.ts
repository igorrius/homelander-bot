import { isIOS, isStandalone } from './pwa'

/*
 * The installed app on a phone is one window. A link of our own address with target="_blank" (a document,
 * a photo, a page of the site) would open a second one there whose history holds only what it opened, so the
 * phone's back button leaves the app instead of returning to the page with the link. There such a link opens
 * in the window it was tapped in. Links to other sites, a browser's tabs and a computer keep the new window;
 * so does an iPhone, where the new window has a button of its own that closes it.
 */
export function oneWindow(): boolean {
  return isStandalone() && !isIOS() && window.matchMedia('(pointer: coarse)').matches
}

const own = (url: string) => new URL(url, location.href).origin === location.origin

/** Opens an address in a new window, or in this one where the app has only one. */
export function openWindow(url: string): void {
  if (oneWindow() && own(url)) location.assign(url)
  else window.open(url, '_blank', 'noopener')
}

/** Applies the rule to every link of the app at once; links in the site's frame follow it in frame_nav.js. */
export function installOneWindow(): () => void {
  const onClick = (e: MouseEvent) => {
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
    const a = (e.target as Element | null)?.closest?.<HTMLAnchorElement>('a[href][target="_blank"]')
    if (!a || a.hasAttribute('download') || !oneWindow() || !own(a.href)) return
    a.target = '_self'
    // The link's own target comes back once the browser has followed it.
    setTimeout(() => { a.target = '_blank' }, 0)
  }
  // On the window, after the handlers of the app's own links.
  window.addEventListener('click', onClick)
  return () => window.removeEventListener('click', onClick)
}
