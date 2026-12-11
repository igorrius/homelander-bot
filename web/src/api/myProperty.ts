import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { FieldOption, FieldType } from './fields'
import { api, ApiError } from './client'
import type { DocumentKind, RecordState } from './property'
import type { LocalizedText, PremiseType } from './types'

export type SubmissionKind = 'ownership' | 'poa'

/** A scan of the resident's own record: its name and size only. */
export interface MyDocument {
  id: number
  kind: DocumentKind
  fileName: string
  size: number
}

/** A record as its resident sees it: share for an ownership, grantor and scope for a power of attorney. */
/** An additional field's value on the resident's own ownership record. */
export interface MyField {
  names: LocalizedText
  type: FieldType
  options: FieldOption[]
  value: unknown
}

export interface MyRecord {
  kind: SubmissionKind
  id: number
  state: RecordState
  rejectReason: string
  fromCabinet: boolean
  share?: string
  grantor?: string
  scope?: string
  validFrom: string
  validTo: string | null
  documents: MyDocument[]
  /** The resident's own pending submission, which they may take back. */
  withdrawable: boolean
  /** Additional fields of an ownership the community shows its owner. */
  fields?: MyField[]
  createdAt: string
  updatedAt: string
}

/** A premise of the resident with their own records; summary only for a co-owner, as counts. */
export interface MyPremise {
  premiseId: number
  /** The resident lives there and may submit papers for it. */
  resident: boolean
  houseName: string
  number: string
  type: PremiseType
  records: MyRecord[]
  summary: { verified: number; total: number } | null
}

export const qkMyProperty = ['cabinet', 'property'] as const

/** The signed-in user's ownership records by premise (only while the Property module is on). */
export function useMyProperty(enabled: boolean) {
  return useQuery({ queryKey: qkMyProperty, queryFn: () => api<{ premises: MyPremise[] }>('/me/property'), enabled })
}

export interface Submission {
  premiseId: number
  kind: SubmissionKind
  shareNum?: number
  shareDen?: number
  validFrom: string
  validTo?: string
  documentKind?: DocumentKind
  grantor?: string
  scope?: string
  /** The attestation text the representative confirmed (a power of attorney). */
  attestationDocumentId?: number
  files: File[]
}

/** Sends the papers of a premise for a check: a new pending record with 1–5 files. */
export function useSubmitProperty() {
  const qc = useQueryClient()
  return useMutation<MyRecord, ApiError, Submission>({
    mutationFn: ({ files, ...fields }) => {
      const body = new FormData()
      for (const [k, v] of Object.entries(fields)) {
        if (v !== undefined && v !== '') body.append(k, String(v))
      }
      for (const f of files) body.append('files', f)
      return api<MyRecord>('/me/property/submissions', { method: 'POST', body })
    },
    onSuccess: () => void qc.invalidateQueries({ queryKey: qkMyProperty }),
  })
}

/** Takes back the resident's own pending submission. */
export function useWithdrawProperty() {
  const qc = useQueryClient()
  return useMutation<void, ApiError, { kind: SubmissionKind; id: number }>({
    mutationFn: ({ kind, id }) => api<void>(`/me/property/${kind}/${id}`, { method: 'DELETE' }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: qkMyProperty }),
  })
}
