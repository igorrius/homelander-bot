import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from './client'

/** An outside system (a meter, an inverter) that calls module webhooks with its own token. */
export interface ServiceAccount {
  id: number
  name: string
  note: string
  /** What it may call: "hook:<module>.<webhook>". */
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
}

export interface ServiceAccountsView {
  accounts: ServiceAccount[]
  hooks: ServiceHook[]
  /** Where webhooks are called: /api/v1/hooks/. */
  hooksPath: string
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

export function useRevokeServiceAccount() {
  const qc = useQueryClient()
  return useMutation<null, ApiError, number>({
    mutationFn: (id) => api(`${base}/${id}`, { method: 'DELETE' }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: key }),
  })
}
