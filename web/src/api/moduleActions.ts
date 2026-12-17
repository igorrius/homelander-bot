import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from './client'
import type { PageButton } from './modulePages'

/** A module action the signed-in person may use now (GET /me/actions). */
export interface MyAction {
  module: string
  moduleName: Record<string, string>
  name: string
  label: Record<string, string>
  description?: Record<string, string>
  confirm: boolean
  /** The module's current state ("closed"), when it keeps one. */
  state?: string
  /** The module's version, sent to staff only. */
  moduleVersion?: string
}

/** What a call of an action came to: the module's answer, or the core's reason in error. */
export interface ActionResult {
  ok: boolean
  text: string
  state?: string
  error?: 'cooldown' | 'limited' | 'failed' | 'timeout'
  /** Seconds left of the cooldown, with error "cooldown". */
  wait?: number
  /** Where the answer leads on: the module's pages, forms or a link. */
  buttons?: PageButton[]
}

export const qka = { mine: ['me', 'actions'] as const }

export function useMyActions(enabled = true) {
  return useQuery({ queryKey: qka.mine, queryFn: () => api<MyAction[]>('/me/actions'), enabled })
}

/** Runs an action; 403 action_forbidden and 404 action_unavailable come back as an ApiError. */
export function useRunAction() {
  const qc = useQueryClient()
  return useMutation<ActionResult, ApiError, { module: string; name: string }>({
    mutationFn: ({ module, name }) => api(`/me/actions/${encodeURIComponent(module)}/${encodeURIComponent(name)}`, { method: 'POST' }),
    // The state may have changed, and a refusal means the list is stale.
    onSettled: () => void qc.invalidateQueries({ queryKey: qka.mine }),
  })
}
