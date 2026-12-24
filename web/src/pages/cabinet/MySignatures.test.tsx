import { screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { MySignDoc } from '../../api/signatures'
import { i18n } from '../../i18n'
import { openKeyFile } from '../../lib/kep/client'
import { KeyError, type SigningCert } from '../../lib/kep/keyfile'
import uk from '../../locales/uk.json'
import { callsTo, mockApi, type Route } from '../../test/api'
import { residentRoutes } from '../../test/fixtures'
import { renderApp } from '../../test/render'

vi.mock('../../lib/kep/client', () => ({ openKeyFile: vi.fn() }))
const openKey = vi.mocked(openKeyFile)

// mockApi answers the PDF's request with this JSON string: its bytes are the document here.
const pdf = 'pdf'
const sha256 = async (s: string) => Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(s))),
  (b) => b.toString(16).padStart(2, '0')).join('')

const doc = async (): Promise<MySignDoc> => {
  const sha = await sha256(JSON.stringify(pdf))
  return { id: 5, title: 'Протокол № 3', note: '', source: '', state: 'open', sha256: sha, createdAt: '2026-12-24T09:00:00Z', completedAt: null,
    cancelledAt: null, signers: 2, signed: 0, confirm: 0, signatures: [],
    file: { id: 8, kind: 'document', fileName: 'protocol.pdf', size: 5, sha256: sha, uploadedAt: '2026-12-24T09:00:00Z' } }
}
const cert = (over: Partial<SigningCert> = {}): SigningCert => ({ keyId: 'A1', name: 'Коваленко Олена', organisation: '', issuer: 'Надавач',
  validFrom: '2020-01-01T00:00:00Z', validTo: '2090-01-01T00:00:00Z', qualified: true, qscd: false, ...over })
const uploaded = { id: 1, signerId: 1, fileId: 9, status: 'confirm' }

async function openPage(d: MySignDoc, more: Record<string, Route> = {}) {
  const api = mockApi({ ...residentRoutes, 'GET /me/signatures': { body: [d] }, 'GET /me/signatures/5': { body: d },
    'GET /me/signatures/5/document': { body: pdf }, 'POST /me/signatures/5/sign': { status: 201, body: uploaded }, ...more })
  const { user } = renderApp('/my/signatures/5')
  await user.click(await screen.findByText(uk.signatures.my.wayKey))
  const pick = (name: string) => user.upload(document.querySelector<HTMLInputElement>('input[type=file]')!, new File(['key'], name))
  return { ...api, user, pick }
}

describe('MySignaturePage with a key file', () => {
  beforeEach(async () => {
    openKey.mockReset()
    await i18n.changeLanguage('uk')
  })

  it('signs in the browser and uploads only the signature', async () => {
    const sign = vi.fn(async (_key: string, _bytes: Uint8Array) => new Uint8Array([1, 2, 3]))
    const close = vi.fn()
    openKey.mockResolvedValue({ certs: [cert()], sign, close })
    const { calls, user, pick } = await openPage(await doc())
    await pick('key.jks')
    await user.type(screen.getByTestId('key-password'), 'secret')
    await user.click(screen.getByTestId('key-open'))
    expect(await screen.findByTestId('key-cert-facts')).toHaveTextContent('Коваленко Олена')
    expect(screen.getByTestId('signature-kind')).toHaveTextContent('УЕП')
    await user.click(screen.getByTestId('key-sign'))
    await waitFor(() => expect(callsTo(calls, 'POST /me/signatures/5/sign')).toHaveLength(1))
    const body = callsTo(calls, 'POST /me/signatures/5/sign')[0].body as FormData
    expect([...body.keys()]).toEqual(['file'])
    expect((body.get('file') as File).name).toBe('protocol.pdf.p7s')
    expect((body.get('file') as File).size).toBe(3)
    expect(sign.mock.calls.map(([key, bytes]) => [key, new TextDecoder().decode(bytes)])).toEqual([['A1', JSON.stringify(pdf)]])
    await waitFor(() => expect(close).toHaveBeenCalled())
  }, 15000)

  it('asks for the consent and sends the same signature again', async () => {
    const sign = vi.fn(async () => new Uint8Array([1, 2, 3]))
    openKey.mockResolvedValue({ certs: [cert()], sign, close: vi.fn() })
    const purpose = 'signatures.signing'
    let agreed = false
    const d = await doc()
    const { calls, user, pick } = await openPage(d, {
      'GET /me/consents/signatures.signing': { body: { purpose, category: 'account', title: 'Підписи', description: '', data: [], optional: false,
        given: false, renewal: false, last: null, documentId: 10, version: 1, html: '<p>Текст згоди.</p>' } },
      'POST /me/consents': () => { agreed = true; return { status: 201, body: {} } },
      'POST /me/signatures/5/sign': () => agreed ? { status: 201, body: uploaded }
        : { status: 409, body: { error: { code: 'consent_required', details: { purpose, documentId: '10', renewal: 'false' } } } },
    })
    await pick('key.jks')
    await user.type(screen.getByTestId('key-password'), 'secret')
    await user.click(screen.getByTestId('key-open'))
    await user.click(await screen.findByTestId('key-sign'))
    expect(await screen.findByText('Текст згоди.')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: uk.consent.agree }))
    await waitFor(() => expect(callsTo(calls, 'POST /me/signatures/5/sign')).toHaveLength(2))
    expect(sign).toHaveBeenCalledTimes(1)
  }, 15000)

  it('asks for the certificate when the key has none', async () => {
    openKey.mockRejectedValueOnce(new KeyError('no_certificate'))
    const { user, pick } = await openPage(await doc())
    await pick('Key-6.dat')
    await user.type(screen.getByTestId('key-password'), 'secret')
    await user.click(screen.getByTestId('key-open'))
    expect(await screen.findByText(uk.signatures.key.error.no_certificate)).toBeInTheDocument()
    expect(screen.getByTestId('key-cert')).toBeInTheDocument()
    expect(screen.getByTestId('key-open')).toBeDisabled()
  }, 15000)

  it('does not sign a document whose bytes changed, nor with an expired certificate', async () => {
    const sign = vi.fn()
    openKey.mockResolvedValue({ certs: [cert(), cert({ keyId: 'B2', name: 'Старий', validTo: '2021-01-01T00:00:00Z' })], sign, close: vi.fn() })
    const d = await doc()
    d.file.sha256 = '00'
    const { calls, user, pick } = await openPage(d)
    await pick('key.jks')
    await user.type(screen.getByTestId('key-password'), 'secret')
    await user.click(screen.getByTestId('key-open'))
    await user.click(await screen.findByTestId('key-sign'))
    expect(await screen.findByText(uk.signatures.key.error.load)).toBeInTheDocument()
    await user.click(screen.getByLabelText(/Старий/))
    expect(await screen.findByText(uk.signatures.key.expired)).toBeInTheDocument()
    expect(screen.getByTestId('key-sign')).toBeDisabled()
    expect(sign).not.toHaveBeenCalled()
    expect(callsTo(calls, 'POST /me/signatures/5/sign')).toHaveLength(0)
  }, 15000)
})
