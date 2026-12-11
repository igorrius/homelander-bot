import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from './client'

export type PrivacyRule = {
  basis: string
  ask?: string
  form?: string[]
  minAge?: number
  reconsent?: string
  /** ISO 8601 period; "" never expires. */
  expires?: string
  onWithdraw?: string
  retention?: string
  adequate?: string[]
}

export type PrivacyRules = {
  noticeFields: string[]
  categories: Record<string, PrivacyRule>
  overrides: Record<string, PrivacyRule>
}

export type ControllerKind = 'organization' | 'person'

/** Someone the controller has process the data on its behalf (hosting, backup storage, AI). */
export type Processor = { name: string; purpose?: string; country?: string }

/** Who decides why and how the data is processed: a legal person or the natural person(s) running the site. */
export type Controller = {
  kind?: ControllerKind | ''
  name: string
  code?: string
  address?: string
  contact: string
  responsible?: string
  processors?: Processor[]
}

export type Ruleset = {
  version: number
  sourcePack: string
  packVersion: string
  controller: Controller
  rules: PrivacyRules
  createdAt: string
  publishedBy: { id: number; name: string } | null
  publishedAt: string | null
}

export type PrivacyDoc = { id: number; version: number; body: string; edited: boolean; material: boolean; publishedAt: string | null }

export type PrivacyText = {
  kind: 'consent' | 'attestation' | 'policy' | 'notice'
  purpose: string
  locale: string
  current: PrivacyDoc | null
  draft: PrivacyDoc | null
}

export type PrivacyPack = { code: string; name: string; version: string; reviewedAt: string; law: { title: string; url: string }[] | null; authority: { title: string; url: string } | null }

export type PrivacyPurpose = { code: string; category: string; title: string; optional: boolean; thirdParty: boolean; rule: PrivacyRule; draftRule: PrivacyRule | null }

export type PrivacyAdmin = {
  /** An admin published the rules; until then the default pack applies. */
  configured: boolean
  ruleset: Ruleset
  draft: Ruleset | null
  defaultPack: string
  packs: PrivacyPack[]
  categories: string[]
  purposes: PrivacyPurpose[]
  texts: PrivacyText[]
  policyUrl: string
  /** Where backups are copied off the server; null when nowhere. */
  offsite: { host: string; region: string } | null
}

export type ConsentEvent = {
  id: number
  purpose: string
  action: 'given' | 'withdrawn' | 'expired' | 'attested'
  documentId: number | null
  target: string
  via: 'web' | 'bot' | 'paper' | 'import'
  byUser: { id: number; name: string } | null
  evidence: Record<string, unknown>
  at: string
}

export type ConsentState = { purpose: string; category: string; title: string; optional: boolean; given: boolean; renewal: boolean; last: ConsentEvent | null }

export const qkp = {
  admin: (lang: string) => ['admin', 'privacy', lang] as const,
  all: ['admin', 'privacy'] as const,
  user: (id: number, lang: string) => ['admin', 'users', id, 'consents', lang] as const,
}

const json = (method: string, body?: unknown): RequestInit => ({ method, body: body === undefined ? undefined : JSON.stringify(body) })

export function usePrivacyAdmin(lang: string) {
  return useQuery({ queryKey: qkp.admin(lang), queryFn: () => api<PrivacyAdmin>(`/admin/privacy?lang=${encodeURIComponent(lang)}`) })
}

function usePrivacyMutation<T>(fn: (v: T) => Promise<unknown>) {
  const qc = useQueryClient()
  return useMutation<unknown, ApiError, T>({ mutationFn: fn, onSuccess: () => void qc.invalidateQueries({ queryKey: qkp.all }) })
}

export const useFillPrivacy = () => usePrivacyMutation((pack: string) => api('/admin/privacy/fill', json('POST', { pack })))

export const useSavePrivacyDraft = () =>
  usePrivacyMutation((v: { controller: Controller; rules: PrivacyRules }) => api('/admin/privacy/draft', json('PUT', v)))

export const useSavePrivacyText = () =>
  usePrivacyMutation((v: { kind: string; purpose: string; locale: string; body: string }) => api('/admin/privacy/draft/texts', json('PUT', v)))

export const usePublishPrivacy = () => usePrivacyMutation((material: boolean) => api('/admin/privacy/publish', json('POST', { material })))

export const useDiscardPrivacy = () => usePrivacyMutation(() => api('/admin/privacy/draft', json('DELETE')))

/** People who agreed to a consent text that has since changed (or whose consent expired) and must agree again. */
export interface ConsentRenewals {
  people: number
  /** How many of them the bot can reach. */
  reachable: number
  lastReminded: string | null
  /** When an admin may remind again; null when they may now. */
  nextReminder: string | null
}

export function useConsentRenewals() {
  return useQuery({ queryKey: [...qkp.all, 'renewals'], queryFn: () => api<ConsentRenewals>('/admin/privacy/renewals') })
}

/** A person who withdrew (or let expire) a consent the community can't do without and whose account is still open. */
export interface ConsentEnded {
  id: number
  name: string
  /** The purposes' titles. */
  purposes: string[]
  at: string
}

export function useConsentsEnded(lang: string) {
  return useQuery({
    queryKey: [...qkp.all, 'ended', lang],
    queryFn: () => api<{ people: ConsentEnded[] }>(`/admin/privacy/ended?lang=${encodeURIComponent(lang)}`),
  })
}

/** Sends them the new texts in the bot again; at most once in 12 hours. */
export function useRemindRenewals() {
  const qc = useQueryClient()
  return useMutation<{ people: number }, ApiError, void>({
    mutationFn: () => api('/admin/privacy/renewals/remind', json('POST')),
    onSuccess: () => void qc.invalidateQueries({ queryKey: [...qkp.all, 'renewals'] }),
  })
}

export function useUserConsents(id: number, lang: string) {
  return useQuery({
    queryKey: qkp.user(id, lang),
    queryFn: () => api<{ states: ConsentState[]; history: ConsentEvent[] }>(`/admin/users/${id}/consents?lang=${encodeURIComponent(lang)}`),
  })
}

export function usePaperConsent(id: number) {
  const qc = useQueryClient()
  return useMutation<ConsentEvent, ApiError, { purpose: string; locale: string; note: string }>({
    mutationFn: (v) => api<ConsentEvent>(`/admin/users/${id}/consents/paper`, json('POST', v)),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['admin', 'users', id, 'consents'] }),
  })
}
