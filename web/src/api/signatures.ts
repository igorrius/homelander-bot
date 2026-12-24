import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { qka } from './admin'
import { api, ApiError } from './client'

/** Documents for signature (qualified e-signatures, stage 1): an admin uploads a PDF and names the signers; each
 * signs it elsewhere (Diia, any КЕП) and uploads the signature file; the server checks it. */

export type SignDocState = 'open' | 'signed' | 'cancelled'
export type SignatureStatus = 'checking' | 'confirm' | 'valid' | 'rejected'

export interface SignDoc {
  id: number
  title: string
  note: string
  /** What made the document: "" for the panel, "meeting" for a voting sheet of a general meeting. */
  source: string
  state: SignDocState
  sha256: string
  createdAt: string
  completedAt: string | null
  cancelledAt: string | null
  signers: number
  signed: number
  /** Signatures waiting for an admin to confirm the signer's certificate. */
  confirm: number
}

export interface SignFile {
  id: number
  kind: 'document' | 'signature'
  fileName: string
  size: number
  sha256: string
  uploadedAt: string
}

export interface Signature {
  id: number
  signerId: number
  fileId: number
  status: SignatureStatus
  /** Why it was rejected (a code, see signatures.reason.*). */
  reason: string
  /** The engine's own indication (ETSI EN 319 102-1). */
  detail: string
  format: string
  certName: string
  certIssuer: string
  certSerial: string
  qualified: boolean
  qscd: boolean
  signingTime: string | null
  uploadedAt: string
  checkedAt: string | null
  nextCheckAt: string | null
  reviewedAt: string | null
}

export interface Signer {
  id: number
  userId: number | null
  /** The name when the document was made. */
  name: string
  /** For a signature waiting for confirmation: the person's name now and the names on their owner records. */
  personName?: string
  ownerNames?: string[]
  /** The certificate name confirmed for the person before ("" when none). */
  identity: string
}

export interface SignDocView extends SignDoc {
  file: SignFile
  signerList: Signer[]
  signatures: Signature[]
  files: SignFile[]
}

/** A document as its signer sees it: only their own signatures. */
export interface MySignDoc extends SignDoc {
  file: SignFile
  signatures: Signature[]
}

export const qks = {
  all: ['admin', 'signatures'] as const,
  doc: (id: number) => ['admin', 'signatures', id] as const,
  mine: ['me', 'signatures'] as const,
  my: (id: number) => ['me', 'signatures', id] as const,
}

const json = (method: string, body?: unknown): RequestInit => ({ method, body: body === undefined ? undefined : JSON.stringify(body) })

// ---- the panel ----

export function useSignDocs() {
  return useQuery({ queryKey: qks.all, queryFn: () => api<SignDoc[]>('/admin/signatures') })
}

export function useSignDoc(id: number) {
  return useQuery({ queryKey: qks.doc(id), queryFn: () => api<SignDocView>(`/admin/signatures/${id}`),
    // A signature being checked settles on its own: look again while one is.
    refetchInterval: (q) => (q.state.data?.signatures.some((s) => s.status === 'checking') ? 30_000 : false) })
}

export interface NewSignDoc {
  title: string
  note: string
  file: File
  userIds: number[]
  labelIds: number[]
}

function useDocChanged() {
  const qc = useQueryClient()
  return (v: SignDocView) => {
    qc.setQueryData(qks.doc(v.id), v)
    void qc.invalidateQueries({ queryKey: qks.all, exact: true })
    void qc.invalidateQueries({ queryKey: qka.summary })
  }
}

export function useCreateSignDoc() {
  const changed = useDocChanged()
  return useMutation<SignDocView, ApiError, NewSignDoc>({
    mutationFn: (v) => {
      const body = new FormData()
      body.set('title', v.title)
      body.set('note', v.note)
      body.set('file', v.file)
      body.set('userIds', v.userIds.join(','))
      body.set('labelIds', v.labelIds.join(','))
      return api('/admin/signatures', { method: 'POST', body })
    },
    onSuccess: changed,
  })
}

export function useSetSigners(id: number) {
  const changed = useDocChanged()
  return useMutation<SignDocView, ApiError, { add?: number[]; addLabels?: number[]; remove?: number[] }>({
    mutationFn: (v) => api(`/admin/signatures/${id}/signers`, json('PUT', v)),
    onSuccess: changed,
  })
}

export function useCancelSignDoc(id: number) {
  const changed = useDocChanged()
  return useMutation<SignDocView, ApiError, void>({
    mutationFn: () => api(`/admin/signatures/${id}/cancel`, json('POST')),
    onSuccess: changed,
  })
}

export function useReviewSignature(id: number) {
  const changed = useDocChanged()
  return useMutation<SignDocView, ApiError, { signature: number; confirm: boolean }>({
    mutationFn: (v) => api(`/admin/signatures/${id}/signatures/${v.signature}/review`, json('POST', { confirm: v.confirm })),
    onSuccess: changed,
  })
}

export function useForgetIdentity(id: number) {
  const qc = useQueryClient()
  return useMutation<null, ApiError, number>({
    mutationFn: (userId) => api(`/admin/signatures/identities/${userId}`, json('DELETE')),
    onSuccess: () => void qc.invalidateQueries({ queryKey: qks.doc(id) }),
  })
}

export const signFileURL = (doc: number, file: number, download = false) =>
  `/api/v1/admin/signatures/${doc}/files/${file}${download ? '?download=1' : ''}`
export const signBundleURL = (doc: number) => `/api/v1/admin/signatures/${doc}/bundle`
/** The copy with stamps (it shows the signers' tax numbers; opening it is journalled). */
export const signCopyURL = (doc: number, lang: string) => `/api/v1/admin/signatures/${doc}/copy?lang=${encodeURIComponent(lang)}`

// ---- the signer ----

export function useMySignDocs(enabled = true) {
  return useQuery({ enabled, queryKey: qks.mine, queryFn: () => api<SignDoc[]>('/me/signatures') })
}

export function useMySignDoc(id: number) {
  return useQuery({ queryKey: qks.my(id), queryFn: () => api<MySignDoc>(`/me/signatures/${id}`),
    refetchInterval: (q) => (q.state.data?.signatures.some((s) => s.status === 'checking' || s.status === 'confirm') ? 30_000 : false) })
}

export const mySignPDFURL = (id: number, download = false) => `/api/v1/me/signatures/${id}/document${download ? '?download=1' : ''}`

export function useUploadSignature(id: number) {
  const qc = useQueryClient()
  return useMutation<Signature, ApiError, File>({
    mutationFn: (file) => {
      const body = new FormData()
      body.set('file', file)
      return api(`/me/signatures/${id}/sign`, { method: 'POST', body })
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: qks.my(id) })
      void qc.invalidateQueries({ queryKey: qks.mine })
      // A signed voting sheet is a vote.
      void qc.invalidateQueries({ queryKey: ['me', 'meetings'] })
    },
  })
}
