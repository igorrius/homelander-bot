import { KeyError, type SigningCert } from './keyfile'
import type { KepReply, KepRequest } from './protocol'
import wasmURL from './uapki.wasm?url'

/** An opened key: it lives in a worker of its own until close, which ends the worker and frees its memory. */
export interface KeySession {
  certs: SigningCert[]
  sign(keyId: string, document: Uint8Array): Promise<Uint8Array>
  close(): void
}

function ask(worker: Worker, request: KepRequest): Promise<Extract<KepReply, { ok: true }>> {
  return new Promise((resolve, reject) => {
    worker.onmessage = (e: MessageEvent<KepReply>) => (e.data.ok ? resolve(e.data) : reject(new KeyError(e.data.problem)))
    worker.onerror = () => reject(new KeyError('unsupported'))
    worker.postMessage(request)
  })
}

/** Opens a key file in the browser. Rejects with a KeyError the person can act on; a network failure while the engine
 * loads rejects with fetch's own error. */
export async function openKeyFile(key: File, password: string, certificate?: File): Promise<KeySession> {
  if (typeof Worker === 'undefined' || typeof WebAssembly === 'undefined') throw new KeyError('unsupported')
  const res = await fetch(wasmURL)
  if (!res.ok) throw new Error(`engine: HTTP ${res.status}`)
  const wasm = await res.arrayBuffer()
  const bytes = async (f: File) => new Uint8Array(await f.arrayBuffer())
  const keyBytes = await bytes(key)
  const certBytes = certificate && (await bytes(certificate))
  const worker = new Worker(new URL('./kep.worker.ts', import.meta.url), { type: 'module' })
  try {
    const { certs = [] } = await ask(worker, { op: 'open', wasm, key: keyBytes, password, certificate: certBytes })
    return {
      certs,
      sign: async (keyId, document) => (await ask(worker, { op: 'sign', keyId, document })).signature!,
      close: () => worker.terminate(),
    }
  } catch (e) {
    worker.terminate()
    throw e
  }
}
