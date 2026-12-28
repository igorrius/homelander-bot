import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { api, ApiError } from './client'
import type { PersonRef } from './invitations'

const json = (method: string, body?: unknown): RequestInit => ({ method, body: body === undefined ? undefined : JSON.stringify(body) })

/** open: nobody has taken it yet; accepted: a guest uses it; ended: works no more. */
export type GuestPassStatus = 'open' | 'accepted' | 'ended'
/** Why a pass ended: its time, someone revoked it, its issuer may issue no more, its type was deleted, the guest's account was closed. */
export type GuestPassEnd = 'time' | 'revoked' | 'issuer' | 'type' | 'guest'

/** A guest pass, never with its link; the phone (if the issuer named one) is masked for others without people.contacts. */
export interface GuestPass {
  id: number
  type: string
  note: string
  phone: string
  issuer: PersonRef
  guest: PersonRef | null
  status: GuestPassStatus
  endReason?: GuestPassEnd
  createdAt: string
  startsAt: string
  endsAt: string
  /** How late the end may be moved. */
  longestEnd: string
  endedAt?: string
}

/** A type the viewer may issue now; left is how many more passes they may have at once (null: no limit). */
export interface IssuableType {
  id: number
  name: string
  description: string
  maxHours: number
  maxActive: number
  left: number | null
  /** Where a guest whose phone was typed may just scan the QR code. */
  places: string[]
}

export interface MyGuestPasses {
  types: IssuableType[]
  passes: GuestPass[]
}

export interface NewGuestPass {
  typeId: number
  note: string
  phone: string
  /** Absent: from now. */
  startsAt?: string
  hours: number
}

/** The answer to a new pass: the one-time link is shown this once. */
export interface CreatedGuestPass {
  pass: GuestPass
  link: string
}

/** What an administrator sets for a type of pass. */
export interface GuestPassTypeInput {
  name: string
  description: string
  enabled: boolean
  permissions: string[]
  issuers: { residents: boolean; statusIds: number[]; roleIds: number[] }
  maxActive: number
  maxHours: number
}

/** A type with how many of its passes live now. */
export interface GuestPassType extends GuestPassTypeInput {
  id: number
  active: number
}

/** A new type's limits, and the most the server takes (internal/domain/guest_pass_types.go). */
export const guestPassLimits = { active: 3, hours: 24, maxActive: 100, maxHours: 720 }

export const qkg = {
  mine: ['me', 'guest-passes'] as const,
  all: ['admin', 'guest-passes'] as const,
  types: ['admin', 'guest-pass-types'] as const,
}

function passesChanged(qc: QueryClient) {
  void qc.invalidateQueries({ queryKey: qkg.mine })
  void qc.invalidateQueries({ queryKey: qkg.all })
  void qc.invalidateQueries({ queryKey: qkg.types })
}

/** The types the viewer may issue and the passes they issued, newest first. */
export function useMyGuestPasses() {
  return useQuery({ queryKey: qkg.mine, queryFn: () => api<MyGuestPasses>('/me/guest-passes') })
}

export function useIssueGuestPass() {
  const qc = useQueryClient()
  return useMutation<CreatedGuestPass, ApiError, NewGuestPass>({
    mutationFn: (body) => api<CreatedGuestPass>('/me/guest-passes', json('POST', body)),
    onSuccess: () => passesChanged(qc),
  })
}

/** Moves the end of a pass the viewer issued, up to its longestEnd. */
export function useMoveGuestPassEnd() {
  const qc = useQueryClient()
  return useMutation<GuestPass, ApiError, { id: number; endsAt: string }>({
    mutationFn: ({ id, endsAt }) => api<GuestPass>(`/me/guest-passes/${id}`, json('PATCH', { endsAt })),
    onSuccess: () => passesChanged(qc),
  })
}

/** Revokes a pass: the viewer's own, or (asAdmin, people.manage) anyone's. */
export function useRevokeGuestPass(asAdmin = false) {
  const qc = useQueryClient()
  return useMutation<void, ApiError, number>({
    mutationFn: (id) => api<void>(`/${asAdmin ? 'admin' : 'me'}/guest-passes/${id}`, json('DELETE')),
    onSettled: () => passesChanged(qc),
  })
}

export const guestPassPageSize = 25

/** Everyone's passes (needs people.manage): the live ones, or the ended ones. */
export function useGuestPasses(ended: boolean, page: number, enabled = true) {
  return useQuery({
    queryKey: [...qkg.all, ended, page], enabled,
    queryFn: () => api<{ items: GuestPass[]; total: number }>(`/admin/guest-passes?ended=${ended}&page=${page}&pageSize=${guestPassPageSize}`),
  })
}

export function useGuestPassTypes() {
  return useQuery({ queryKey: qkg.types, queryFn: () => api<GuestPassType[]>('/admin/guest-pass-types') })
}

/** Makes a type (no id) or changes one. */
export function useSaveGuestPassType() {
  const qc = useQueryClient()
  return useMutation<GuestPassTypeInput & { id: number }, ApiError, GuestPassTypeInput & { id?: number }>({
    mutationFn: ({ id, ...body }) => api(`/admin/guest-pass-types${id ? `/${id}` : ''}`, json(id ? 'PUT' : 'POST', body)),
    onSuccess: () => passesChanged(qc),
  })
}

/** Deletes a type: its live passes end at once. */
export function useDeleteGuestPassType() {
  const qc = useQueryClient()
  return useMutation<void, ApiError, number>({
    mutationFn: (id) => api<void>(`/admin/guest-pass-types/${id}`, json('DELETE')),
    onSuccess: () => passesChanged(qc),
  })
}
