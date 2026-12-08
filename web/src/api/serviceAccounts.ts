import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from './client'

/** An outside system (a meter, an inverter) that calls module webhooks with its own token. */
export interface ServiceAccount {
  id: number
  name: string
  note: string
  /** What it may do: "hook:<module>.<webhook>", "read:<key>", "topic:<topic>". */
  scopes: string[]
  /** The token's first characters, to tell tokens apart. */
  tokenPrefix: string
  createdBy: { id: number; name: string } | null
  createdAt: string
  expiresAt: string | null
  lastUsedAt: string | null
  revokedAt: string | null
  /** The token works now: not revoked, not expired. */
  active: boolean
}

/** A webhook of an installed module that can be granted. */
export interface ServiceHook {
  module: string
  moduleName: Record<string, string>
  hook: string
  scope: string
  schema: Record<string, string>
  /** What to send, by language, from the module's manifest. */
  description?: Record<string, string>
  /** An example body from the module's manifest. */
  example?: unknown
}

/** A data item a service account may be allowed to read. */
export interface ServiceKey {
  key: string
  visibility: string
  scope: string
}

/** A topic an installed module lets residents follow. */
export interface ServiceTopic {
  topic: string
  module: string
  moduleName: Record<string, string>
  scope: string
}

export interface ServiceAccountsView {
  accounts: ServiceAccount[]
  hooks: ServiceHook[]
  keys: ServiceKey[]
  topics: ServiceTopic[]
  /** Where the external read API is: /api/v1/ext/. */
  extPath: string
  /** Where webhooks are called: /api/v1/hooks/. */
  hooksPath: string
  /** The webhooks a token may call, as OpenAPI, read with that token. */
  openapiPath: string
}

export interface ServiceAccountInput {
  name: string
  note: string
  scopes: string[]
  expiresAt: string | null
}

const base = '/admin/service-accounts'
const key = ['admin', 'service-accounts'] as const

export function useServiceAccounts() {
  return useQuery({ queryKey: key, queryFn: () => api<ServiceAccountsView>(base) })
}

/** Creates a service account; the answer has its token, shown this once. */
export function useCreateServiceAccount() {
  const qc = useQueryClient()
  return useMutation<{ account: ServiceAccount; token: string }, ApiError, ServiceAccountInput>({
    mutationFn: (body) => api(base, { method: 'POST', body: JSON.stringify(body) }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: key }),
  })
}

export function useUpdateServiceAccount(id: number) {
  const qc = useQueryClient()
  return useMutation<{ account: ServiceAccount }, ApiError, ServiceAccountInput>({
    mutationFn: (body) => api(`${base}/${id}`, { method: 'PUT', body: JSON.stringify(body) }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: key }),
  })
}

/** A new token for the account, shown once; the old one stops at once. */
export function useRotateServiceAccount() {
  const qc = useQueryClient()
  return useMutation<{ account: ServiceAccount; token: string }, ApiError, number>({
    mutationFn: (id) => api(`${base}/${id}/token`, { method: 'POST' }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: key }),
  })
}

export function useRevokeServiceAccount() {
  const qc = useQueryClient()
  return useMutation<null, ApiError, number>({
    mutationFn: (id) => api(`${base}/${id}`, { method: 'DELETE' }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: key }),
  })
}
