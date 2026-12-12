import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from './client'
import type { ConsentEvent } from './privacy'

/** Where the person stands with one purpose the rules ask consent for, with the text to agree to. */
export type MyConsent = {
  purpose: string
  category: string
  title: string
  description: string
  data: string[]
  optional: boolean
  given: boolean
  /** They agreed before, but the text changed or the consent expired. */
  renewal: boolean
  last: ConsentEvent | null
  documentId: number
  version: number
  html: string
}

export type MyConsents = {
  consents: MyConsent[]
  history: ConsentEvent[]
  policyUrl: string
  /** When the person asked to have their data erased; null when they have not (or the admins decided). */
  eraseRequestedAt?: string | null
}

export const qkc = {
  all: ['me', 'consents'] as const,
  one: (purpose: string, lang: string) => ['me', 'consents', purpose, lang] as const,
  list: (lang: string) => ['me', 'consents', 'list', lang] as const,
}

const json = (method: string, body?: unknown): RequestInit => ({ method, body: body === undefined ? undefined : JSON.stringify(body) })

export function useMyConsents(lang: string) {
  return useQuery({ queryKey: qkc.list(lang), queryFn: () => api<MyConsents>(`/me/consents?lang=${encodeURIComponent(lang)}`) })
}

/** One purpose's consent; null when the rules ask no consent for it. */
export function useMyConsent(purpose: string, lang: string, enabled = true) {
  return useQuery({
    queryKey: qkc.one(purpose, lang),
    enabled,
    retry: false,
    queryFn: async () => {
      try {
        return await api<MyConsent>(`/me/consents/${encodeURIComponent(purpose)}?lang=${encodeURIComponent(lang)}`)
      } catch (err) {
        if (err instanceof ApiError && err.status === 404) return null
        throw err
      }
    },
  })
}

export function useGiveConsent() {
  const qc = useQueryClient()
  return useMutation<ConsentEvent, ApiError, { purpose: string; documentId: number }>({
    mutationFn: (v) => api<ConsentEvent>('/me/consents', json('POST', v)),
    onSuccess: () => qc.invalidateQueries({ queryKey: qkc.all }),
  })
}

export function useWithdrawConsent() {
  const qc = useQueryClient()
  return useMutation<unknown, ApiError, string>({
    mutationFn: (purpose) => api(`/me/consents/${encodeURIComponent(purpose)}`, json('DELETE')),
    onSuccess: () => qc.invalidateQueries({ queryKey: qkc.all }),
  })
}

/** Asks the admins to erase the person's data (ask: true) or takes the request back. */
export function useEraseRequest() {
  const qc = useQueryClient()
  return useMutation<unknown, ApiError, boolean>({
    mutationFn: (ask) => api('/me/erase-request', json(ask ? 'POST' : 'DELETE')),
    onSuccess: () => qc.invalidateQueries({ queryKey: qkc.all }),
  })
}

/** The purpose an action needs consent for, when err says so. */
export function consentRequired(err: unknown): string | null {
  return err instanceof ApiError && err.code === 'consent_required' ? (err.details.purpose ?? null) : null
}

/** What a person confirms before entering someone else's data for a purpose; null when the rules have no such text. */
export function useAttestation(purpose: string, lang: string, enabled = true) {
  return useQuery({
    queryKey: ['me', 'attestations', purpose, lang] as const,
    enabled,
    retry: false,
    queryFn: async () => {
      try {
        return await api<{ documentId: number; version: number; html: string }>(
          `/me/attestations/${encodeURIComponent(purpose)}?lang=${encodeURIComponent(lang)}`)
      } catch (err) {
        if (err instanceof ApiError && err.status === 404) return null
        throw err
      }
    },
  })
}
