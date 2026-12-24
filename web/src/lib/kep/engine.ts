/** UAPKI (Ukrainian e-signature cryptography, the engine the server checks signatures with) run by the browser's own
 * WebAssembly. The module is the server's uapki.wasm; here it gets no network: signing with a key file needs none. */

export interface UapkiReply {
  errorCode: number
  error?: string
  result?: unknown
}

/** An error answer of the engine; `name` is UAPKI's own, such as INVALID_PASSWORD. */
export class UapkiError extends Error {
  readonly method: string
  readonly code: string
  constructor(method: string, code: string) {
    super(`uapki: ${method}: ${code}`)
    this.method = method
    this.code = code
  }
}

interface Exports {
  memory: WebAssembly.Memory
  _initialize(): void
  malloc(size: number): number
  free(ptr: number): void
  process(ptr: number): number
  json_free(ptr: number): void
}

const ENOSYS = -52
const EBADF = 8

function imports(memory: () => WebAssembly.Memory): WebAssembly.Imports {
  const view = () => new DataView(memory().buffer)
  const nosys = () => ENOSYS
  const badf = () => EBADF
  return {
    wasi_snapshot_preview1: {
      clock_time_get: (_id: number, _precision: bigint, out: number) => {
        view().setBigUint64(out, BigInt(Date.now()) * 1_000_000n, true)
        return 0
      },
      random_get: (ptr: number, len: number) => {
        // getRandomValues gives at most 64 KiB at a time.
        for (let at = 0; at < len; at += 65536) {
          crypto.getRandomValues(new Uint8Array(memory().buffer as ArrayBuffer, ptr + at, Math.min(65536, len - at)))
        }
        return 0
      },
      environ_get: () => 0,
      environ_sizes_get: (count: number, size: number) => {
        view().setUint32(count, 0, true)
        view().setUint32(size, 0, true)
        return 0
      },
      fd_write: badf,
      fd_read: badf,
      fd_seek: badf,
      fd_close: badf,
    },
    env: {
      emscripten_notify_memory_growth: () => {},
      __syscall_rmdir: nosys,
      __syscall_chmod: nosys,
      __syscall_unlinkat: nosys,
      __syscall_getdents64: nosys,
      __syscall_renameat: nosys,
    },
    uapki_host: {
      // Every request fails: status 0, no body.
      http: (_url: number, _method: number, _type: number, _auth: number, _body: number, _len: number, outLen: number, outStatus: number) => {
        view().setInt32(outLen, 0, true)
        view().setInt32(outStatus, 0, true)
        return 0
      },
    },
  }
}

export class Uapki {
  private readonly x: Exports

  private constructor(x: Exports) {
    this.x = x
  }

  static async start(wasm: BufferSource): Promise<Uapki> {
    let x: Exports | undefined
    const { instance } = await WebAssembly.instantiate(wasm, imports(() => x!.memory))
    x = instance.exports as unknown as Exports
    x._initialize()
    const engine = new Uapki(x)
    engine.call('INIT', {
      cmProviders: { allowedProviders: [{ lib: 'cm-pkcs12' }] },
      certCache: { path: '', trustedCerts: [] },
      crlCache: { path: '' },
      offline: true,
    })
    return engine
  }

  /** Runs one UAPKI method and returns its result. */
  call<T = unknown>(method: string, parameters?: unknown): T {
    const request = this.put(new TextEncoder().encode(JSON.stringify({ method, parameters }) + '\0'))
    let answer = 0
    try {
      answer = this.x.process(request.ptr)
      if (!answer) throw new UapkiError(method, 'NO_ANSWER')
      const mem = new Uint8Array(this.x.memory.buffer)
      const reply = JSON.parse(new TextDecoder().decode(mem.subarray(answer, mem.indexOf(0, answer)))) as UapkiReply
      if (reply.errorCode !== 0) throw new UapkiError(method, reply.error ?? String(reply.errorCode))
      return reply.result as T
    } finally {
      if (answer) this.x.json_free(answer)
      this.drop(request)
    }
  }

  /** Lends bytes to the module's memory for one call, as UAPKI's {ptr, size}: a large document is then not base64
   * inside the JSON. */
  withBytes<T>(bytes: Uint8Array, call: (ref: { ptr: string; size: number }) => T): T {
    const p = this.put(bytes)
    try {
      // The pointer goes as UAPKI writes one: the four bytes of the address, the highest first, in hex.
      return call({ ptr: p.ptr.toString(16).padStart(8, '0'), size: bytes.length })
    } finally {
      this.drop(p)
    }
  }

  private put(bytes: Uint8Array): { ptr: number; size: number } {
    const ptr = this.x.malloc(bytes.length || 1)
    if (!ptr) throw new UapkiError('malloc', 'OUT_OF_MEMORY')
    new Uint8Array(this.x.memory.buffer).set(bytes, ptr)
    return { ptr, size: bytes.length }
  }

  /** Frees a block, wiped first: a request may hold the key's password. */
  private drop(p: { ptr: number; size: number }) {
    new Uint8Array(this.x.memory.buffer).fill(0, p.ptr, p.ptr + p.size)
    this.x.free(p.ptr)
  }
}
