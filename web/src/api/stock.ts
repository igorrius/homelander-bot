import { keepPreviousData, useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { api, ApiError } from './client'
import { json, queryString } from './admin'
import { qk } from './public'
import type { AdminUser, House, Page, Premise, PremiseHit, PremiseRule, PremiseType, Residency } from './types'

/** A house id, or "common" for the premises of the whole community. */
export type HouseKey = number | 'common'

export interface StockView {
  /** null for the community premises. */
  house: House | null
  rules: PremiseRule[]
  premises: Premise[]
}

export interface ApplyPlan {
  dryRun: boolean
  create: Premise[]
  update: { before: Premise; after: Premise }[]
  remove: Premise[]
  kept: { premise: Premise; reason: 'manual' | 'in_use' }[]
}

export interface PremiseQuery {
  house?: HouseKey
  floor?: number
  type?: PremiseType
  occupied?: boolean
  q?: string
  page?: number
  pageSize?: number
}

export interface PremiseCard {
  premise: Premise
  residents: { user: AdminUser; residency: Residency }[]
}

export interface PremiseInput {
  houseId?: number | null
  /** null clears the floor. */
  floor?: number | null
  number?: string
  type?: PremiseType
  notes?: string
}

export const qks = {
  all: ['admin', 'stock'] as const,
  house: (key: HouseKey) => ['admin', 'stock', 'house', key] as const,
  list: (q: PremiseQuery) => ['admin', 'stock', 'list', q] as const,
  premise: (id: number) => ['admin', 'stock', 'premise', id] as const,
}

/** After any stock change: grids, lists, cards, house stats and the register options (floors). */
function stockChanged(qc: QueryClient) {
  void qc.invalidateQueries({ queryKey: qks.all })
  void qc.invalidateQueries({ queryKey: ['admin', 'house'] })
  void qc.invalidateQueries({ queryKey: ['admin', 'houses'] })
  void qc.invalidateQueries({ queryKey: qk.registerOptions })
}

export function useStock(key: HouseKey | null) {
  return useQuery({
    queryKey: qks.house(key ?? 0),
    queryFn: () => api<StockView>(`/admin/stock/${key}`),
    enabled: key !== null,
  })
}

export function useApplyRules(houseId: number) {
  const qc = useQueryClient()
  return useMutation<ApplyPlan, ApiError, { rules: PremiseRule[]; dryRun: boolean }>({
    mutationFn: (body) => api<ApplyPlan>(`/admin/houses/${houseId}/premises/apply`, json('POST', body)),
    onSuccess: (plan) => {
      if (!plan.dryRun) stockChanged(qc)
    },
  })
}

export function usePremises(q: PremiseQuery) {
  return useQuery({
    queryKey: qks.list(q),
    queryFn: () => api<Page<Premise>>(`/admin/premises${queryString(q)}`),
    placeholderData: keepPreviousData,
  })
}

export function usePremise(id: number) {
  return useQuery({ queryKey: qks.premise(id), queryFn: () => api<PremiseCard>(`/admin/premises/${id}`) })
}

export function useCreatePremise() {
  const qc = useQueryClient()
  return useMutation<PremiseCard, ApiError, PremiseInput>({
    mutationFn: (body) => api<PremiseCard>('/admin/premises', json('POST', body)),
    onSuccess: () => stockChanged(qc),
  })
}

export function useUpdatePremise() {
  const qc = useQueryClient()
  return useMutation<PremiseCard, ApiError, PremiseInput & { id: number }>({
    mutationFn: ({ id, ...body }) => api<PremiseCard>(`/admin/premises/${id}`, json('PATCH', body)),
    onSuccess: () => stockChanged(qc),
  })
}

export function useDeletePremise() {
  const qc = useQueryClient()
  return useMutation<void, ApiError, number>({
    mutationFn: (id) => api<void>(`/admin/premises/${id}`, json('DELETE')),
    onSuccess: () => stockChanged(qc),
  })
}

/** Any premise (every type) whose number starts with q, for the residency editor: at most 20. */
export function searchAdminPremises(q: string): Promise<PremiseHit[]> {
  return api<Page<Premise>>(`/admin/premises${queryString({ q, pageSize: 20 })}`).then((r) =>
    r.items.map((p) => ({ id: p.id, houseId: p.houseId, houseName: p.houseName, number: p.number, type: p.type })),
  )
}
