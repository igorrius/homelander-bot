import { Uapki } from './engine'
import { KeyError, KeyFile } from './keyfile'
import type { KepReply, KepRequest } from './protocol'

/* The key file and its password are used only here. The server gives this script a policy of its own (signWorkerCSP):
 * it may compile WebAssembly, and may not connect anywhere, so nothing that handles the key can send it. */

let file: KeyFile | undefined

async function handle(m: KepRequest): Promise<KepReply> {
  if (m.op === 'open') {
    let engine: Uapki
    try {
      engine = await Uapki.start(m.wasm)
    } catch {
      throw new KeyError('unsupported')
    }
    file = KeyFile.open(engine, m.key, m.password, m.certificate)
    return { ok: true, certs: file.certs }
  }
  if (!file) throw new KeyError('failed')
  return { ok: true, signature: file.sign(m.keyId, m.document) }
}

self.onmessage = (e: MessageEvent<KepRequest>) => {
  handle(e.data).then(
    (r) => self.postMessage(r),
    (err: unknown) => self.postMessage({ ok: false, problem: err instanceof KeyError ? err.problem : 'failed' } satisfies KepReply),
  )
}
