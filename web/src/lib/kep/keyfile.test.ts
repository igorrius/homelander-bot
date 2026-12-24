import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { Uapki } from './engine'
import { KeyFile, type KeyProblem } from './keyfile'

const read = (...p: string[]) => new Uint8Array(readFileSync(resolve(import.meta.dirname, ...p)))
const wasm = read('uapki.wasm')
const diia = read('testdata/test-diia.p12')
const ecdsa = read('testdata/ecdsa-with-cert.p12')
const certs = '../../../../internal/kep/testdata/certs'
const signCert = read(certs, 'diia-test-sign-7775603.cer')
const keyAgreementCert = read(certs, 'diia-test-kep-7775604.cer')
const caCert = read(certs, 'diia-CA-05E19E2CD92EA2990100000001000000E1000000.cer')
const document = new TextEncoder().encode('The quick brown fox jumps over the lazy dog')

interface Verified {
  signatureInfos: { statusSignature: string; statusMessageDigest: string; signatureFormat: string; signAlgo?: string }[]
}

function verify(engine: Uapki, signature: Uint8Array, content: Uint8Array) {
  const b64 = (b: Uint8Array) => Buffer.from(b).toString('base64')
  return engine.call<Verified>('VERIFY', { signature: { bytes: b64(signature), content: b64(content) },
    options: { validationType: 'STRUCT' } }).signatureInfos[0]
}

/** What a fresh engine (each opening has its own) says about a key. */
async function problem(...args: [Uint8Array, string, Uint8Array?]): Promise<KeyProblem | undefined> {
  const engine = await Uapki.start(wasm)
  try {
    KeyFile.open(engine, ...args)
  } catch (e) {
    return (e as { problem?: KeyProblem }).problem
  }
}

describe('signing with a key file', () => {
  let engine: Uapki
  beforeEach(async () => {
    // Inside the test certificates' validity.
    vi.useFakeTimers({ now: new Date('2023-02-01T10:00:00Z'), toFake: ['Date'] })
    engine = await Uapki.start(wasm)
  })
  afterEach(() => {
    vi.useRealTimers()
  })

  it('signs with a DSTU 4145 key and its certificate file', () => {
    const file = KeyFile.open(engine, diia, 'testpassword', signCert)
    expect(file.certs).toEqual([expect.objectContaining({ name: 'ДП ДІЯ (Тестування)', validTo: '2024-04-05T17:57:59Z',
      qualified: true, qscd: false })])
    const p7s = file.sign(file.certs[0].keyId, document)
    expect(verify(engine, p7s, document)).toMatchObject({ statusSignature: 'VALID', statusMessageDigest: 'VALID', signatureFormat: 'CAdES-BES' })
    expect(verify(engine, p7s, new TextEncoder().encode('another'))).toMatchObject({ statusMessageDigest: 'INVALID' })
  })

  it('takes the certificate from PEM too', () => {
    const pem = `-----BEGIN CERTIFICATE-----\n${Buffer.from(signCert).toString('base64').replace(/(.{64})/g, '$1\n')}\n-----END CERTIFICATE-----\n`
    expect(KeyFile.open(engine, diia, 'testpassword', new TextEncoder().encode(pem)).certs).toHaveLength(1)
  })

  it('uses the certificate inside the container', () => {
    vi.setSystemTime(new Date('2027-06-01T10:00:00Z'))
    const file = KeyFile.open(engine, ecdsa, 'тест123')
    expect(file.certs).toEqual([expect.objectContaining({ name: 'Коваленко Олена Іванівна', issuer: 'Тестовий надавач', qualified: false })])
    expect(verify(engine, file.sign(file.certs[0].keyId, document), document)).toMatchObject({ statusSignature: 'VALID' })
  })

  it('says what is wrong with a key', async () => {
    expect(await problem(diia, 'nope')).toBe('wrong_password')
    expect(await problem(document, 'nope')).toBe('cannot_open')
    expect(await problem(diia, 'testpassword')).toBe('no_certificate')
    expect(await problem(diia, 'testpassword', document)).toBe('wrong_certificate')
    expect(await problem(diia, 'testpassword', caCert)).toBe('wrong_certificate')
  })

  it('refuses a key that is only for encryption', async () => {
    expect(await problem(diia, 'testpassword', keyAgreementCert)).toBe('no_signing_key')
  })
})
