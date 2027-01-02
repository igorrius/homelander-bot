/**
 * Remembers on this device that someone is signed in, so the installed app can tell a session that ended
 * (expired or revoked: the sign-in comes up by itself) from a guest looking at the site. Signing out
 * and opening the sign-in page remove the mark; who was signed in is never kept.
 */
const key = 'homelander.signedIn'

export function markSignedIn() {
  try {
    localStorage.setItem(key, '1')
  } catch {
    // Storage may be off: an ended session then just leaves the public site.
  }
}

export function forgetSignedIn() {
  try {
    localStorage.removeItem(key)
  } catch {
    // Nothing to forget without storage.
  }
}

export function wasSignedIn(): boolean {
  try {
    return localStorage.getItem(key) !== null
  } catch {
    return false
  }
}
