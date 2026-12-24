import type { KeyProblem, SigningCert } from './keyfile'

/** Messages between the page and the signing worker. */
export type KepRequest =
  | { op: 'open'; wasm: ArrayBuffer; key: Uint8Array; password: string; certificate?: Uint8Array }
  | { op: 'sign'; keyId: string; document: Uint8Array }

export type KepReply =
  | { ok: true; certs?: SigningCert[]; signature?: Uint8Array }
  | { ok: false; problem: KeyProblem }
