import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from './client'
import type { AppealState, PenaltyKind, PenaltyState } from './penalties'

/** A penalty as the punished person sees it in the cabinet: no evidence, no issuer. */
export interface MyPenalty {
  id: number
  kind: PenaltyKind
  state: PenaltyState
  /** An appeal against it was accepted. */
  annulled: boolean
  chats: { title: string; state: PenaltyState; endsAt: string | null }[]
  startsAt: string
  endsAt: string | null
  /** The cited rule; null when none or the rules are for admins only. */
  rule: { anchor: string; text: string; title: string; url: string; items?: { anchor: string; text: string; url: string }[] } | null
  note: string
  appeal: { state: AppealState; text: string; answer: string; createdAt: string; decidedAt: string | null } | null
  /** The appeal form may be shown, until appealUntil (null: while the penalty is in force). */
  appealable: boolean
  appealUntil: string | null
}

const qkp = { mine: ['me', 'penalties'] as const }

/** The signed-in user's penalties; only asked while the module is on. */
export function useMyPenalties(enabled = true) {
  return useQuery({
    queryKey: qkp.mine,
    queryFn: () => api<{ items: MyPenalty[] }>('/me/penalties'),
    enabled,
    retry: (count, err) => !(err instanceof ApiError && err.status === 404) && count < 1,
  })
}

export function useSubmitAppeal() {
  const qc = useQueryClient()
  return useMutation<MyPenalty, ApiError, { id: number; text: string }>({
    mutationFn: ({ id, text }) => api<MyPenalty>(`/me/penalties/${id}/appeal`, { method: 'POST', body: JSON.stringify({ text }) }),
    onSettled: () => void qc.invalidateQueries({ queryKey: qkp.mine }),
  })
}
