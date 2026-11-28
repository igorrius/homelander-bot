import { generateX25519Identity, identityToRecipient } from 'age-encryption'

/**
 * A new age key pair, made in this browser. Only the public key is ever sent
 * to the server; the private key is shown to the admin once.
 */
export async function createKeyPair(): Promise<{ publicKey: string; privateKey: string }> {
  const privateKey = await generateX25519Identity()
  return { publicKey: await identityToRecipient(privateKey), privateKey }
}

/** The private key from a pasted key file: its AGE-SECRET-KEY-1… line. */
export function privateKeyFrom(text: string): string {
  return (
    text
      .split(/\r?\n/)
      .map((l) => l.trim())
      .find((l) => l.startsWith('AGE-SECRET-KEY-1')) ?? ''
  )
}

/** Whether the pasted private key belongs to publicKey. Nothing leaves the browser. */
export async function keyMatches(text: string, publicKey: string): Promise<boolean> {
  const priv = privateKeyFrom(text)
  if (!priv) return false
  try {
    return (await identityToRecipient(priv)) === publicKey
  } catch {
    return false
  }
}

/** The key file the admin downloads, in age-keygen's format. */
export function keyFile(publicKey: string, privateKey: string, created = new Date()): string {
  return `# Homelander backup key. Keep it outside the server, e.g. in a password manager.\n# created: ${created.toISOString()}\n# public key: ${publicKey}\n${privateKey}\n`
}

/** Whether text looks like an age public key. The server checks it fully. */
export function looksLikePublicKey(text: string): boolean {
  return /^age1[02-9ac-hj-np-z]{58}$/.test(text.trim())
}
