import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from './client'

/** A resident's personal token for the external read API (e.g. Home Assistant). */
export interface MyToken {
  id: number
  name: string
  tokenPrefix: string
  createdAt: string
  expiresAt: string | null
  lastUsedAt: string | null
  revokedAt: string | null
  active: boolean
}

const key = ['me', 'tokens'] as const

export function useMyTokens() {
  return useQuery({
    queryKey: key,
    queryFn: () => api<{ items: MyToken[]; canCreate: boolean; extPath: string }>('/me/tokens'),
  })
}

/** Makes a token; the answer holds it, shown this once. */
export function useCreateMyToken() {
  const qc = useQueryClient()
  return useMutation<{ token: string; item: MyToken }, ApiError, { name: string; expiresAt: string | null }>({
    mutationFn: (body) => api('/me/tokens', { method: 'POST', body: JSON.stringify(body) }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: key }),
  })
}

export function useRevokeMyToken() {
  const qc = useQueryClient()
  return useMutation<null, ApiError, number>({
    mutationFn: (id) => api(`/me/tokens/${id}`, { method: 'DELETE' }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: key }),
  })
}
