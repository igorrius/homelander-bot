import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from './client'
import type { AuditEntry } from './types'

export type PenaltyKind = 'warning' | 'mute' | 'no_media' | 'kick' | 'ban' | 'delete'
export type PenaltyState = 'pending' | 'active' | 'expired' | 'lifted' | 'lifted_in_telegram' | 'replaced' | 'failed' | 'cancelled' | 'done'

/** The messenger account a penalty is on; userId when it is linked to a registered user. */
export interface PenaltyPerson {
  messenger: string
  externalId: string
  name: string
  username: string
  userId: number | null
}

/** A penalty in one chat, with its own state. */
export interface PenaltyChat {
  id: number
  chatId: number
  title: string
  state: PenaltyState
  endsAt: string | null
  liftedAt: string | null
  liftedBy: { id: number; name: string } | null
  liftReason: string
  /** The last error Telegram gave for this chat. */
  error?: string
}

export interface Penalty {
  id: number
  kind: PenaltyKind
  /** Active while any chat is; else the last chat's state. */
  state: PenaltyState
  person: PenaltyPerson
  chats: PenaltyChat[]
  startsAt: string
  endsAt: string | null
  note: string
  issuedBy: { id: number; name: string } | null
  issuedVia: 'telegram' | 'panel'
  createdAt: string
}

/** A copy of the punished message, admins only. */
export interface Evidence {
  kind: string
  text: string
  at: string
  chatId: number
  messageId: string
}

export interface PenaltyDetail extends Penalty {
  evidence: Evidence | null
  /** The private notice to the person: '' when none is sent. */
  notice: '' | 'pending' | 'sent' | 'failed'
  audit: AuditEntry[]
}

export interface PenaltyPersonPage {
  person: PenaltyPerson & { chats: { chatId: number; title: string; lastSeenAt: string }[] }
  items: Penalty[]
}

const qk = {
  all: ['admin', 'penalties'] as const,
  list: (active: boolean) => ['admin', 'penalties', 'list', active] as const,
  one: (id: number) => ['admin', 'penalties', 'one', id] as const,
  person: (m: string, ext: string) => ['admin', 'penalties', 'person', m, ext] as const,
  user: (id: number) => ['admin', 'penalties', 'user', id] as const,
}

const noRetry404 = (count: number, err: unknown) => !(err instanceof ApiError && err.status === 404) && count < 1

export function usePenalties(active: boolean) {
  return useQuery({
    queryKey: qk.list(active),
    queryFn: () => api<{ items: Penalty[]; total: number }>(`/admin/penalties?limit=200${active ? '&active=1' : ''}`),
    retry: noRetry404,
  })
}

export function usePenalty(id: number) {
  return useQuery({ queryKey: qk.one(id), queryFn: () => api<PenaltyDetail>(`/admin/penalties/${id}`), retry: noRetry404 })
}

export function usePenaltyPerson(messenger: string, externalId: string) {
  return useQuery({
    queryKey: qk.person(messenger, externalId),
    queryFn: () => api<PenaltyPersonPage>(`/admin/penalties/people/${encodeURIComponent(messenger)}/${encodeURIComponent(externalId)}`),
    retry: noRetry404,
  })
}

/** A user's penalties; only asked while the module is on. */
export function useUserPenalties(userId: number, enabled: boolean) {
  return useQuery({
    queryKey: qk.user(userId),
    queryFn: () => api<{ items: Penalty[]; total: number }>(`/admin/users/${userId}/penalties`),
    enabled,
    retry: noRetry404,
  })
}

/** Lifts a penalty in one chat, or everywhere it is active. */
export function useLiftPenalty() {
  const qc = useQueryClient()
  return useMutation<void, ApiError, { id: number; chatId?: number }>({
    mutationFn: ({ id, chatId }) => api<void>(`/admin/penalties/${id}/lift`, { method: 'POST', body: JSON.stringify(chatId ? { chatId } : {}) }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: qk.all }),
  })
}
