import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { cardChanged } from './admin'
import { api, ApiError } from './client'
import type { RoleRef, UserCard } from './types'

const json = (method: string, body?: unknown): RequestInit => ({ method, body: body === undefined ? undefined : JSON.stringify(body) })

/** An invitation's lifetime in days when none is chosen, and the longest it may be (spec §6). */
export const invitationDefaultDays = 7
export const invitationMaxDays = 30

/** A premise an invitation gives, with how the person is related to it. */
export interface InvitationPremise {
  premiseId: number
  statusId: number
}

export type InvitationStatus = 'open' | 'accepted' | 'revoked' | 'expired'

/** A person named as the viewer may see them. */
export interface PersonRef {
  id: number
  name: string
}

/** An invitation as the panel lists it (GET /admin/invitations): never its code or link; the phone masked without people.contacts. */
export interface Invitation {
  id: number
  firstName: string
  lastName: string
  /** The only number that may accept it; '' when none was named. */
  phone: string
  roles: RoleRef[]
  premises: InvitationPremise[]
  createdBy: PersonRef
  createdAt: string
  expiresAt: string
  status: InvitationStatus
  acceptedUser: PersonRef | null
  /** When the roles it gives end by themselves; absent: never. */
  accessUntil?: string
}

/** What the invite dialog sends. */
export interface NewInvitation {
  firstName: string
  lastName: string
  phone: string
  roleIds: number[]
  premises: InvitationPremise[]
  days: number
  /** Ends the roles by itself; absent: never. */
  accessUntil?: string
}

/** The answer to a new invitation: the one-time link is shown this once. */
export interface CreatedInvitation {
  invitation: Invitation
  link: string
}

/** Query key of the invitations list. */
export const qki = { list: ['admin', 'invitations'] as const }

/** Every invitation, newest first (needs people.manage). */
export function useInvitations() {
  return useQuery({ queryKey: qki.list, queryFn: () => api<Invitation[]>('/admin/invitations') })
}

export function useCreateInvitation() {
  const qc = useQueryClient()
  return useMutation<CreatedInvitation, ApiError, NewInvitation>({
    mutationFn: (body) => api<CreatedInvitation>('/admin/invitations', json('POST', body)),
    onSuccess: () => void qc.invalidateQueries({ queryKey: qki.list }),
  })
}

/** Revokes an open invitation: its link stops working. */
export function useRevokeInvitation() {
  const qc = useQueryClient()
  return useMutation<void, ApiError, number>({
    mutationFn: (id) => api<void>(`/admin/invitations/${id}`, json('DELETE')),
    onSuccess: () => void qc.invalidateQueries({ queryKey: qki.list }),
  })
}

/** Activates a resident who can't use Telegram from their invitation (phone, a premise, no role); answers with their card. */
export function useActivateInvitation() {
  const qc = useQueryClient()
  return useMutation<UserCard, ApiError, number>({
    mutationFn: (id) => api<UserCard>(`/admin/invitations/${id}/activate`, json('POST')),
    onSuccess: (card) => {
      cardChanged(qc, card)
      void qc.invalidateQueries({ queryKey: qki.list })
    },
  })
}
