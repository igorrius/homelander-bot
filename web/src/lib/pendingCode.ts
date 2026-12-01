/**
 * The login page remembers that a code went out, so it can come back to the
 * code step: in Telegram's in-app browser a person must close the page to
 * read the code in the chat, and opening the link again would otherwise ask
 * for the phone and send a new code, replacing the one they just read.
 */
const key = 'login.pendingCode'

/** How long a code works on the server (codeTTL in cmd/homelander). */
export const pendingCodeTTL = 5 * 60 * 1000

interface Pending {
  phone: string
  sentAt: number
}

/** Remembers that a code was sent to phone just now. */
export function rememberPendingCode(phone: string, now = Date.now()) {
  try {
    localStorage.setItem(key, JSON.stringify({ phone, sentAt: now } satisfies Pending))
  } catch {
    // Storage may be off (private mode): the page just starts from the phone.
  }
}

/** The phone a code was sent to while that code still works, else null. */
export function pendingCodePhone(now = Date.now()): string | null {
  try {
    const raw = localStorage.getItem(key)
    if (!raw) return null
    const p = JSON.parse(raw) as Partial<Pending>
    if (typeof p.phone === 'string' && p.phone && typeof p.sentAt === 'number' && now - p.sentAt >= 0 && now - p.sentAt < pendingCodeTTL) {
      return p.phone
    }
    localStorage.removeItem(key)
  } catch {
    // Unreadable or no storage: nothing pending.
  }
  return null
}

/** Forgets the pending code (logged in, or the person changes the number). */
export function forgetPendingCode() {
  try {
    localStorage.removeItem(key)
  } catch {
    // Nothing to forget without storage.
  }
}
