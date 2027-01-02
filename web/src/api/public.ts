import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { api, ApiError } from './client'
import { forgetSignedIn, markSignedIn } from '../lib/signedInMark'
import { myDataKey } from './publicData'
import type { Me, PremiseHit, RegisterOptions, Site } from './types'

/** Query keys of the public API. Admin keys all start with 'admin' (see api/admin.ts). */
export const qk = { site: ['site'], me: ['me'], registerOptions: ['registerOptions'] } as const

/**
 * Records who is signed in now (null: nobody) and drops everything the
 * previous account loaded, so one person never sees another's cached data.
 * Every login, logout and session expiry goes through here.
 */
export function setSessionUser(qc: QueryClient, user: Me | null) {
  qc.removeQueries({ queryKey: ['admin'] })
  qc.removeQueries({ queryKey: ['cabinet'] })
  qc.removeQueries({ queryKey: myDataKey })
  if (user) markSignedIn()
  qc.setQueryData(qk.me, user)
}

export function useSite() {
  return useQuery({ queryKey: qk.site, queryFn: () => api<Site>('/site'), staleTime: 60_000, initialData: bootSite,
    initialDataUpdatedAt: bootSiteAt })
}

/** When the page (and so the site settings in it) was loaded. */
const bootSiteAt = Date.now()
let bootSiteRead = false

/**
 * The site settings the server put into index.html (<script id="homelander-site">), so the first paint
 * already knows whether a site page replaces the built-in home; taken once, after that the API answers.
 */
export function bootSite(): Site | undefined {
  if (bootSiteRead) return undefined
  bootSiteRead = true
  const el = typeof document === 'undefined' ? null : document.getElementById('homelander-site')
  if (!el) return undefined
  el.remove()
  try {
    const site = JSON.parse(el.textContent ?? '') as Site
    return site && typeof site === 'object' ? site : undefined
  } catch {
    return undefined
  }
}

/** Lets a test read the settings of index.html again. */
export function resetBootSite() {
  bootSiteRead = false
}

/** The signed-in user, or null for a guest. */
export function useMe() {
  return useQuery({
    queryKey: qk.me,
    queryFn: async () => {
      try {
        const user = await api<Me>('/me')
        markSignedIn()
        return user
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) return null
        throw err
      }
    },
  })
}

export function useRegisterOptions() {
  return useQuery({ queryKey: qk.registerOptions, queryFn: () => api<RegisterOptions>('/register/options') })
}

export function useLogout() {
  const qc = useQueryClient()
  return useMutation<void, ApiError, void>({
    mutationFn: () => api<void>('/auth/logout', { method: 'POST' }),
    onSuccess: () => {
      // Signing out on purpose leaves the site open as a guest's.
      forgetSignedIn()
      setSessionUser(qc, null)
    },
  })
}

export function useRequestCode() {
  return useMutation<void, ApiError, { phone: string }>({
    mutationFn: (body) => api<void>('/auth/code', { method: 'POST', body: JSON.stringify(body) }),
  })
}

export function useVerifyCode() {
  const qc = useQueryClient()
  return useMutation<{ user: Me }, ApiError, { phone: string; code: string }>({
    mutationFn: (body) => api<{ user: Me }>('/auth/verify', { method: 'POST', body: JSON.stringify(body) }),
    onSuccess: ({ user }) => setSessionUser(qc, user),
  })
}

export interface Application {
  phone: string
  firstName: string
  lastName: string
  /** The premises the person lives in or uses, each with how they are related to it. */
  premises: { premiseId: number; statusId: number }[]
  consent: boolean
  /** The consent text the form showed. */
  consentDocumentId?: number
  /** The person confirmed the minimum age the rules ask for. */
  ageConfirmed?: boolean
  locale: string
  /** Registration link from the bot; the server uses the phone it proved. */
  token?: string
  /** The form runs as a Telegram Mini App: its signed launch data stands in for token. */
  initData?: string
  /** Optional "additional information" for the admins, at most 500 characters. */
  note?: string
}

/** The phone a registration link from the bot proved; null without a token. */
/** What proves the applicant's phone: the bot's link token, or the Telegram Mini App it was opened in. */
export type PhoneProof = { token: string } | { initData: string }

export function usePrefill(proof: PhoneProof | null) {
  return useQuery({
    queryKey: ['prefill', proof],
    queryFn: () => api<{ phone: string }>('/register/prefill', { method: 'POST', body: JSON.stringify(proof) }),
    enabled: proof !== null,
    retry: false,
    staleTime: Infinity,
  })
}

export function useRegister() {
  return useMutation<void, ApiError, Application>({
    mutationFn: (body) => api<void>('/register', { method: 'POST', body: JSON.stringify(body) }),
  })
}

/** Premises a person can register in whose number starts with q: at most 20, never who lives there. */
export function searchPublicPremises(q: string): Promise<PremiseHit[]> {
  return api<{ items: PremiseHit[] }>(`/register/premises?q=${encodeURIComponent(q)}`).then((r) => r.items)
}

/** The membership consent the registration form shows; needed is false when the rules ask none. */
export interface RegistrationConsent {
  needed: boolean
  documentId?: number
  version?: number
  lang?: string
  html?: string
  minAge?: number
  policyUrl: string
}

export function useRegistrationConsent(lang: string) {
  return useQuery({
    queryKey: ['registrationConsent', lang],
    queryFn: () => api<RegistrationConsent>(`/privacy/registration?lang=${encodeURIComponent(lang)}`),
  })
}
