import { Uapki, UapkiError } from './engine'

/** Why a key file cannot be used (signatures.key.error.* in the texts). */
export type KeyProblem =
  | 'unsupported' // the browser cannot run the engine
  | 'cannot_open' // not a key container, or one the engine cannot read
  | 'wrong_password'
  | 'no_certificate' // the container has no certificate for its keys: a certificate file is needed
  | 'wrong_certificate' // the certificate file given is not of these keys, or not a certificate
  | 'no_signing_key' // only keys for encryption
  | 'failed'

export class KeyError extends Error {
  readonly problem: KeyProblem
  constructor(problem: KeyProblem) {
    super(problem)
    this.problem = problem
  }
}

/** A certificate the person may sign with, as it is shown before signing. */
export interface SigningCert {
  /** The key's id in the container. */
  keyId: string
  name: string
  organisation: string
  issuer: string
  validFrom: string
  validTo: string
  /** The certificate is qualified, and its key is on a secure device (then the signature is a КЕП, else a УЕП). */
  qualified: boolean
  qscd: boolean
}

interface KeyReply {
  id: string
  signAlgo: string[]
  certId?: string
}

interface CertInfo {
  issuer: Record<string, string>
  subject: Record<string, string>
  validity: { notBefore: string; notAfter: string }
  signatureInfo?: { algorithm?: string }
  extensions?: { decoded?: { id?: string; value?: Record<string, unknown> } }[]
}

const MEMORY = 'file://memory'

export function base64(bytes: Uint8Array): string {
  let s = ''
  for (let i = 0; i < bytes.length; i += 8192) s += String.fromCharCode(...bytes.subarray(i, i + 8192))
  return btoa(s)
}

const unbase64 = (s: string) => Uint8Array.from(atob(s), (c) => c.charCodeAt(0))

/** The certificates of a .cer, .crt or .p7b file as UAPKI's ADD_CERT takes them, PEM or DER. */
function certFiles(file: Uint8Array): { certificates?: string[]; bundle?: string }[] {
  const text = new TextDecoder('latin1').decode(file)
  const pem = [...text.matchAll(/-----BEGIN [A-Z0-9 ]+-----([\s\S]+?)-----END/g)].map((m) => m[1].replace(/\s+/g, ''))
  const all = pem.length > 0 ? pem : [base64(file)]
  // One by one: a certificate or a bundle of them; which one a file is, its extension does not always tell.
  return all.flatMap((b) => [{ certificates: [b] }, { bundle: b }])
}

/** UAPKI writes times as "2026-12-24 10:00:00", in UTC. */
const isoTime = (s: string) => `${s.replace(' ', 'T')}Z`

function maySign(info: CertInfo): boolean {
  const usage = info.extensions?.find((e) => e.decoded?.id === 'keyUsage')?.decoded?.value
  return usage?.digitalSignature === true
}

/** ETSI EN 319 412-5 statements of a qualified certificate, as the server reads them (uapki-go, cert.go). */
const qcCompliance = '0.4.0.1862.1.1'
const qcSSCD = '0.4.0.1862.1.4'

function hasStatement(info: CertInfo, id: string): boolean {
  const list = info.extensions?.find((e) => e.decoded?.id === 'qcStatements')?.decoded?.value?.qcStatements
  return Array.isArray(list) && list.some((q: { statementId?: string }) => q.statementId === id)
}

/** A person's key container, opened inside the engine. */
export class KeyFile {
  readonly certs: SigningCert[]
  private readonly engine: Uapki
  private readonly algo: Map<string, string | undefined>

  private constructor(engine: Uapki, certs: SigningCert[], algo: Map<string, string | undefined>) {
    this.engine = engine
    this.certs = certs
    this.algo = algo
  }

  static open(engine: Uapki, key: Uint8Array, password: string, certificate?: Uint8Array): KeyFile {
    try {
      engine.call('OPEN', { provider: 'PKCS12', storage: MEMORY, password, mode: 'RO', openParams: { bytes: base64(key) } })
    } catch (e) {
      if (!(e instanceof UapkiError)) throw e
      throw new KeyError(e.code === 'INVALID_PASSWORD' || e.code === 'INVALID_MAC' ? 'wrong_password' : 'cannot_open')
    }
    if (certificate) addCertificates(engine, certificate)

    const certs: SigningCert[] = []
    const algo = new Map<string, string | undefined>()
    let withCert = 0
    for (const { id } of engine.call<{ keys: { id: string }[] }>('KEYS').keys) {
      const k = engine.call<KeyReply>('SELECT_KEY', { id })
      if (!k.certId) continue
      withCert++
      const info = engine.call<CertInfo>('CERT_INFO', { certId: k.certId })
      if (!maySign(info)) continue
      certs.push({
        keyId: id,
        name: info.subject.CN ?? '',
        organisation: info.subject.O ?? '',
        issuer: info.issuer.CN ?? info.issuer.O ?? '',
        validFrom: isoTime(info.validity.notBefore),
        validTo: isoTime(info.validity.notAfter),
        qualified: hasStatement(info, qcCompliance),
        qscd: hasStatement(info, qcSSCD),
      })
      // Sign as the provider signed the certificate where the key can: whatever checks the certificate then also
      // checks the signature (a DSTU 4145 key can be used with the hash GOST 34.311 or Kupyna).
      const own = info.signatureInfo?.algorithm
      algo.set(id, own && k.signAlgo.includes(own) ? own : undefined)
    }
    if (withCert === 0) throw new KeyError(certificate ? 'wrong_certificate' : 'no_certificate')
    if (certs.length === 0) throw new KeyError('no_signing_key')
    return new KeyFile(engine, certs, algo)
  }

  /** A detached CAdES-BES signature (.p7s) of document. Whether the certificate is revoked is for the server to ask:
   * the engine has no network here. */
  sign(keyId: string, document: Uint8Array): Uint8Array {
    this.engine.call('SELECT_KEY', { id: keyId })
    const res = this.engine.withBytes(document, (ref) => this.engine.call<{ signatures: { bytes: string }[] }>('SIGN', {
      signParams: { signatureFormat: 'CAdES-BES', signAlgo: this.algo.get(keyId), detachedData: true, includeCert: true, includeTime: true },
      options: { ignoreCertStatus: true },
      dataTbs: [{ id: 'document', ...ref }],
    }))
    return unbase64(res.signatures[0].bytes)
  }
}

function addCertificates(engine: Uapki, file: Uint8Array) {
  let added = 0
  for (const params of certFiles(file)) {
    try {
      const res = engine.call<{ added: { errorCode: number }[] }>('ADD_CERT', { ...params, permanent: false })
      added += res.added.filter((c) => c.errorCode === 0).length
    } catch (e) {
      if (!(e instanceof UapkiError)) throw e
    }
  }
  if (added === 0) throw new KeyError('wrong_certificate')
}
