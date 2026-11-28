import { describe, expect, it } from 'vitest'
import { createKeyPair, keyFile, keyMatches, looksLikePublicKey, privateKeyFrom } from './backupKey'

describe('backup keys', () => {
  it('makes a pair whose private key matches its public key', async () => {
    const { publicKey, privateKey } = await createKeyPair()
    expect(looksLikePublicKey(publicKey)).toBe(true)
    expect(privateKey).toMatch(/^AGE-SECRET-KEY-1/)
    const file = keyFile(publicKey, privateKey)
    expect(privateKeyFrom(file)).toBe(privateKey)
    expect(await keyMatches(file, publicKey)).toBe(true)
    const other = await createKeyPair()
    expect(await keyMatches(other.privateKey, publicKey)).toBe(false)
    expect(await keyMatches('nonsense', publicKey)).toBe(false)
  })

  it('checks the shape of a public key', () => {
    expect(looksLikePublicKey('age1ql3z7hjy54pw3hyww5ayyfg7zqgvc7w3j2elw8zmrj2kg5sfn9aqmcac8p')).toBe(true)
    expect(looksLikePublicKey('age1short')).toBe(false)
    expect(looksLikePublicKey('AGE-SECRET-KEY-1ABC')).toBe(false)
  })
})
