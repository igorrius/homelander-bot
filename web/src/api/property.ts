import { keepPreviousData, useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { api, ApiError } from './client'
import { queryString } from './admin'
import { qks, type HouseKey } from './stock'
import type { Page, Premise } from './types'

export type OwnerKind = 'person' | 'organisation'
export type RecordState = 'pending' | 'verified' | 'rejected'
export type DocumentKind = 'extract' | 'contract' | 'inheritance' | 'poa' | 'other'
export type OwnershipState = 'verified' | 'pending' | 'none'
export const documentKinds: DocumentKind[] = ['extract', 'contract', 'inheritance', 'poa', 'other']

export interface UserRef {
  id: number
  name: string
}

export interface Owner {
  id: number
  kind: OwnerKind
  name: string
  userId: number | null
  userName: string
  notes: string
  /** Premises the owner has records on, in any state (0 = no record names the card: it can be deleted). */
  premises: number
  /** The card has a taxpayer number (ІПН); the number itself comes only from useRevealOwnerTaxId (property.sensitive). */
  hasTaxId: boolean
  createdAt: string
  /** In the owners list: values of the fields shown in lists, from the owner's current records, by field code. */
  fields?: Record<string, unknown[]>
  /** In the owners list: the owner's current records, each with its premise and its values of the fields shown in lists. */
  records?: OwnerListRecord[]
}

export interface OwnerListRecord {
  id: number
  premise: Premise
  share: string
  fields: Record<string, unknown>
}

/** What ownerships and powers of attorney share: their check against the papers. */
interface Check {
  state: RecordState
  verifiedBy: UserRef | null
  verifiedAt: string | null
  rejectReason: string
  /** Where the record was entered: the admin panel or a resident's submission from the cabinet. */
  source: 'admin' | 'cabinet'
  createdBy: UserRef | null
  documentIds: number[]
  createdAt: string
  updatedAt: string
}

/** A share of a premise. validTo is the day it ended (the next owner's validFrom), null while current. */
export interface Ownership extends Check {
  id: number
  premiseId: number
  ownerId: number
  share: string
  shareNum: number
  shareDen: number
  validFrom: string
  validTo: string | null
  /** Values of the additional fields, by field code. */
  fields?: Record<string, unknown>
}

/** A power of attorney. validTo is its last day (inclusive), null without an end. */
export interface PowerOfAttorney extends Check {
  id: number
  premiseId: number
  ownerId: number
  repUserId: number | null
  repUserName: string
  repName: string
  scope: string
  validFrom: string
  validTo: string | null
}

export interface PropertyDocument {
  id: number
  premiseId: number
  kind: DocumentKind
  fileName: string
  contentType: string
  size: number
  uploadedBy: UserRef | null
  uploadedAt: string
  /** The fact of a deleted document: who, when, why. Its file is gone. */
  deleted: { by: UserRef | null; at: string; reason: string } | null
  backedUp: boolean
  backupDest: string
  ownershipIds: number[]
  poaIds: number[]
}

/** The sum of a premise's verified shares held on a day; ok when it is exactly 1. */
export interface Shares {
  day: string
  sum: string
  ok: boolean
}

export interface PremiseProperty {
  ownerships: Ownership[]
  poas: PowerOfAttorney[]
  documents: PropertyDocument[]
  owners: Owner[]
  shares: Shares
}

export interface QueueItem {
  kind: 'ownership' | 'poa'
  ownership: Ownership | null
  poa: PowerOfAttorney | null
  premise: Premise
  owner: Owner
  documents: PropertyDocument[]
  shares: Shares
  /** False for a power of attorney whose owner has no ownership record on the premise. */
  grantorOwns: boolean
}

export interface OwnerCard {
  owner: Owner
  ownerships: Ownership[]
  poas: PowerOfAttorney[]
  /** The premises of those records by id. */
  premises: Record<string, Premise>
}

export interface OwnerSuggestion {
  id: number
  name: string
  phone: string
}

export interface OwnerInput {
  kind?: OwnerKind
  name?: string
  notes?: string
  /** null unlinks the user. */
  userId?: number | null
}

export interface OwnershipInput {
  premiseId?: number
  ownerId?: number
  newOwner?: OwnerInput
  shareNum?: number
  shareDen?: number
  validFrom?: string
  /** null reopens the record. */
  validTo?: string | null
  documentIds?: number[]
  /** The attestation text the admin confirmed when documentIds are someone else's papers. */
  attestationDocumentId?: number
}

export interface PoaInput {
  premiseId?: number
  ownerId?: number
  /** On create, instead of ownerId: the grantor's name; a party of that name on the premise's records, else a new one. */
  grantor?: string
  repUserId?: number
  repName?: string
  scope?: string
  validFrom?: string
  validTo?: string | null
  documentIds?: number[]
  /** The attestation text the admin confirmed when documentIds are someone else's papers. */
  attestationDocumentId?: number
}

export interface QueueQuery {
  house?: HouseKey
  entrance?: number
  page?: number
  pageSize?: number
}

export const qkp = {
  all: ['admin', 'property'] as const,
  queue: (q: QueueQuery) => ['admin', 'property', 'queue', q] as const,
  premise: (id: number, on?: string) => ['admin', 'property', 'premise', id, on ?? ''] as const,
  states: (house: HouseKey) => ['admin', 'property', 'states', house] as const,
  owners: (q: string, page: number, field?: OwnerFieldFilter) => ['admin', 'property', 'owners', q, page, field ?? null] as const,
  owner: (id: number) => ['admin', 'property', 'owner', id] as const,
  suggestions: (id: number) => ['admin', 'property', 'suggestions', id] as const,
}

const json = (method: string, body?: unknown): RequestInit => ({ method, body: body === undefined ? undefined : JSON.stringify(body) })

/** After any property change: the queue, cards, owners, grid colours, the menu counter and premise lists. */
function propertyChanged(qc: QueryClient) {
  void qc.invalidateQueries({ queryKey: qkp.all })
  void qc.invalidateQueries({ queryKey: ['admin', 'summary'] })
  void qc.invalidateQueries({ queryKey: qks.all })
}

/** Where an admin opens a document's file. */
export const documentUrl = (id: number) => `/api/v1/admin/property/documents/${id}/file`

export function usePropertyQueue(q: QueueQuery) {
  return useQuery({
    queryKey: qkp.queue(q),
    queryFn: () => api<Page<QueueItem>>(`/admin/property/queue${queryString(q)}`),
    placeholderData: keepPreviousData,
  })
}

export function usePremiseProperty(id: number, on?: string, enabled = true) {
  return useQuery({
    queryKey: qkp.premise(id, on),
    queryFn: () => api<PremiseProperty>(`/admin/premises/${id}/property${queryString({ on })}`),
    enabled,
    placeholderData: keepPreviousData,
  })
}

/** premise id → its ownership today, for the grid colouring. */
export function usePropertyStates(house: HouseKey | null, enabled: boolean) {
  return useQuery({
    queryKey: qkp.states(house ?? 0),
    queryFn: () => api<Record<string, OwnershipState>>(`/admin/property/states${queryString({ house: house ?? undefined })}`),
    enabled: enabled && house !== null,
  })
}

/** Keeps the owners whose current record has an additional field empty or filled. */
/** Keeps the owners whose current record has a field empty or filled, or the cards no record names ("none"). */
export type OwnerFieldFilter = { field: number; op: 'missing' | 'filled' } | { records: 'none' }

export function useOwners(q: string, page: number, pageSize = 20, filter?: OwnerFieldFilter) {
  const params = !filter ? {} : 'records' in filter ? { records: filter.records } : { field: filter.field, fieldOp: filter.op }
  return useQuery({
    queryKey: qkp.owners(q, page, filter),
    queryFn: () => api<Page<Owner>>(`/admin/property/owners${queryString({ q, page, pageSize, ...params })}`),
    placeholderData: keepPreviousData,
  })
}

export function useOwner(id: number) {
  return useQuery({ queryKey: qkp.owner(id), queryFn: () => api<OwnerCard>(`/admin/property/owners/${id}`) })
}

export function useOwnerSuggestions(id: number, enabled: boolean) {
  return useQuery({
    queryKey: qkp.suggestions(id),
    queryFn: () => api<OwnerSuggestion[]>(`/admin/property/owners/${id}/suggestions`),
    enabled,
  })
}

export function useCreateOwner() {
  const qc = useQueryClient()
  return useMutation<OwnerCard, ApiError, OwnerInput>({
    mutationFn: (body) => api<OwnerCard>('/admin/property/owners', json('POST', body)),
    onSuccess: () => propertyChanged(qc),
  })
}

export function useUpdateOwner() {
  const qc = useQueryClient()
  return useMutation<OwnerCard, ApiError, OwnerInput & { id: number }>({
    mutationFn: ({ id, ...body }) => api<OwnerCard>(`/admin/property/owners/${id}`, json('PATCH', body)),
    onSuccess: () => propertyChanged(qc),
  })
}

/** Deletes an owner card that no record names, with a reason for the audit. */
export function useDeleteOwner() {
  const qc = useQueryClient()
  return useMutation<void, ApiError, { id: number; reason: string }>({
    mutationFn: ({ id, reason }) => api<void>(`/admin/property/owners/${id}`, json('DELETE', { reason })),
    onSuccess: () => propertyChanged(qc),
  })
}

/** Opens an owner's taxpayer number (property.sensitive). Every call is written to the audit log, so it is never cached. */
export function useRevealOwnerTaxId() {
  return useMutation<{ taxId: string }, ApiError, number>({
    mutationFn: (id) => api<{ taxId: string }>(`/admin/property/owners/${id}/tax-id`),
  })
}

/** Sets, changes or (with "") clears an owner's taxpayer number (property.sensitive). */
export function useSetOwnerTaxId() {
  const qc = useQueryClient()
  return useMutation<void, ApiError, { id: number; taxId: string }>({
    mutationFn: ({ id, taxId }) => api<void>(`/admin/property/owners/${id}/tax-id`, json('PUT', { taxId })),
    onSuccess: () => propertyChanged(qc),
  })
}

/** "ownerships" or "poas": the two kinds of records share their routes' shape. */
export type RecordKind = 'ownership' | 'poa'
const recordPath = (kind: RecordKind) => (kind === 'ownership' ? '/admin/property/ownerships' : '/admin/property/poas')

export function useSaveRecord<T extends Ownership | PowerOfAttorney>(kind: RecordKind) {
  const qc = useQueryClient()
  return useMutation<T, ApiError, (OwnershipInput | PoaInput) & { id?: number }>({
    mutationFn: ({ id, ...body }) =>
      id === undefined ? api<T>(recordPath(kind), json('POST', body)) : api<T>(`${recordPath(kind)}/${id}`, json('PATCH', body)),
    onSuccess: () => propertyChanged(qc),
  })
}

/** Verify, reject (with a reason) or delete (a pending record, with a reason). */
export function useRecordAction(kind: RecordKind) {
  const qc = useQueryClient()
  return useMutation<unknown, ApiError, { id: number; action: 'verify' | 'reject' | 'delete'; reason?: string }>({
    mutationFn: ({ id, action, reason }) =>
      action === 'delete'
        ? api<void>(`${recordPath(kind)}/${id}`, json('DELETE', { reason }))
        : api<unknown>(`${recordPath(kind)}/${id}/${action}`, json('POST', action === 'reject' ? { reason } : undefined)),
    onSuccess: () => propertyChanged(qc),
  })
}

export function useUploadDocument(premiseId: number) {
  const qc = useQueryClient()
  return useMutation<PropertyDocument, ApiError, { file: File; kind: DocumentKind; ownershipIds: number[]; poaIds: number[]; attestationDocumentId?: number }>({
    mutationFn: ({ file, kind, ownershipIds, poaIds, attestationDocumentId }) => {
      const body = new FormData()
      body.append('kind', kind)
      body.append('ownershipIds', ownershipIds.join(','))
      body.append('poaIds', poaIds.join(','))
      if (attestationDocumentId) body.append('attestationDocumentId', String(attestationDocumentId))
      body.append('file', file)
      return api<PropertyDocument>(`/admin/premises/${premiseId}/documents`, { method: 'POST', body })
    },
    onSuccess: () => propertyChanged(qc),
  })
}

export function useSetDocumentLinks() {
  const qc = useQueryClient()
  return useMutation<PropertyDocument, ApiError, { id: number; ownershipIds: number[]; poaIds: number[]; attestationDocumentId?: number }>({
    mutationFn: ({ id, ...body }) => api<PropertyDocument>(`/admin/property/documents/${id}/links`, json('PUT', body)),
    onSuccess: () => propertyChanged(qc),
  })
}

export function useDeleteDocument() {
  const qc = useQueryClient()
  return useMutation<void, ApiError, { id: number; reason: string }>({
    mutationFn: ({ id, reason }) => api<void>(`/admin/property/documents/${id}`, json('DELETE', { reason })),
    onSuccess: () => propertyChanged(qc),
  })
}

/** Today as YYYY-MM-DD in the browser's time zone. */
export function today(): string {
  const d = new Date()
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

/** A YYYY-MM-DD date in the UI language ("15.06.2023"), without time-zone shifts. */
export function formatDay(day: string | null | undefined, lang: string): string {
  if (!day) return ''
  const [y, m, d] = day.split('-').map(Number)
  return new Intl.DateTimeFormat(lang, { day: '2-digit', month: '2-digit', year: 'numeric', timeZone: 'UTC' }).format(new Date(Date.UTC(y, m - 1, d)))
}

/** Whether an ownership holds today (from ≤ today < to). */
export const ownershipCurrent = (o: Ownership, day = today()) => o.validFrom <= day && (o.validTo === null || day < o.validTo)

/** Whether a power of attorney acts today (from ≤ today ≤ to). */
export const poaCurrent = (p: PowerOfAttorney, day = today()) => p.validFrom <= day && (p.validTo === null || day <= p.validTo)

/** A record as a checkbox label: "Olena Sample · 1/3" or "Olena Sample → Petro Sample". */
export function recordLabel(r: Ownership | PowerOfAttorney, owners: Owner[]): string {
  const name = owners.find((o) => o.id === r.ownerId)?.name ?? '?'
  return 'share' in r ? `${name} · ${r.share}` : `${name} → ${r.repUserName || r.repName}`
}
