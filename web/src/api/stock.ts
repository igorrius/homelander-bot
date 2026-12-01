import { keepPreviousData, useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { api, ApiError } from './client'
import { json, queryString } from './admin'
import { qk } from './public'
import type { AdminUser, Entrance, House, Page, Premise, PremiseHit, PremiseRule, PremiseType, Residency } from './types'

/** A house id, or "common" for the premises of the whole community. */
export type HouseKey = number | 'common'

export interface StockView {
  /** null for the community premises. */
  house: House | null
  rules: PremiseRule[]
  premises: Premise[]
  /** The house's entrances by number (none for most houses and for the community premises). */
  entrances: Entrance[]
}

export interface ApplyPlan {
  dryRun: boolean
  create: Premise[]
  update: { before: Premise; after: Premise }[]
  remove: Premise[]
  kept: { premise: Premise; reason: 'manual' | 'in_use' }[]
  /** Entrance numbers the rules mention that the house does not have yet: Apply creates them. */
  newEntrances: number[]
}

export interface PremiseQuery {
  house?: HouseKey
  floor?: number
  type?: PremiseType
  occupied?: boolean
  /** An entrance id, or "none" for premises without an entrance. */
  entrance?: number | 'none'
  /** known: with a total area; missing: without. */
  area?: 'known' | 'missing'
  /** The premise's ownership today (property module). */
  ownership?: 'verified' | 'pending' | 'none'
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
  /** Hundredths of m²; null clears. */
  areaTotal?: number | null
  areaLiving?: number | null
  rooms?: number | null
}

/** Area statistics of one house, the community premises or all (areas in hundredths of m²). */
export interface AreaStats {
  premises: number
  withArea: number
  areaTotal: number
  areaLiving: number
  apartments: number
  apartmentsWithArea: number
  apartmentAverage: number
}

export interface AreasView {
  /** houseId null: the community premises. */
  houses: (AreaStats & { houseId: number | null; houseName: string })[]
  total: AreaStats
}

export type ImportOutcome = 'create' | 'update' | 'unchanged' | 'error'

/** One line of an import file: what it does (or did). */
export interface ImportLine {
  line: number
  houseId: number | null
  houseName: string
  number: string
  outcome: ImportOutcome
  /** field → code: house unknown, number duplicate, type required, areaLiving more_than_total… */
  errors: Record<string, string>
  before: Premise | null
  after: Premise
  /** The fields an update changes: floor, type, areaTotal, areaLiving, rooms, notes. */
  changed: string[]
}

export interface ImportResult {
  dryRun: boolean
  /** Entrances the file's numbers add to their houses (created on Apply). */
  newEntrances?: { houseId: number; houseName: string; number: number }[]
  created: number
  updated: number
  unchanged: number
  skipped: number
  lines: ImportLine[]
}

export const qks = {
  all: ['admin', 'stock'] as const,
  house: (key: HouseKey) => ['admin', 'stock', 'house', key] as const,
  list: (q: PremiseQuery) => ['admin', 'stock', 'list', q] as const,
  premise: (id: number) => ['admin', 'stock', 'premise', id] as const,
  areas: ['admin', 'stock', 'areas'] as const,
  entrances: ['admin', 'stock', 'entrances'] as const,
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

/** Every entrance of every house (with house names), for filters and polls. */
export function useEntrances() {
  return useQuery({ queryKey: qks.entrances, queryFn: () => api<Entrance[]>('/admin/entrances') })
}

export function useRenameEntrance() {
  const qc = useQueryClient()
  return useMutation<Entrance, ApiError, { id: number; name: string }>({
    mutationFn: ({ id, name }) => api<Entrance>(`/admin/entrances/${id}`, json('PATCH', { name })),
    onSuccess: () => stockChanged(qc),
  })
}

export function useDeleteEntrance() {
  const qc = useQueryClient()
  return useMutation<void, ApiError, number>({
    mutationFn: (id) => api<void>(`/admin/entrances/${id}`, json('DELETE')),
    onSuccess: () => stockChanged(qc),
  })
}

export function useAreas() {
  return useQuery({ queryKey: qks.areas, queryFn: () => api<AreasView>('/admin/stock/areas') })
}

/** Uploads a CSV file: a dry run plans, otherwise the valid lines are written. */
export function useImportPremises() {
  const qc = useQueryClient()
  return useMutation<ImportResult, ApiError, { file: File; dryRun: boolean }>({
    mutationFn: ({ file, dryRun }) => {
      const body = new FormData()
      body.append('file', file)
      return api<ImportResult>(`/admin/premises/import${dryRun ? '?dryRun=true' : ''}`, { method: 'POST', body })
    },
    onSuccess: (res) => {
      if (!res.dryRun) stockChanged(qc)
    },
  })
}

/** Where the stock downloads as a CSV file to fill in (one house, or all). */
export function exportUrl(lang: string, house?: HouseKey): string {
  return `/api/v1/admin/premises/export.csv${queryString({ lang, house })}`
}

/** Any premise (every type) whose number starts with q, for the residency editor: at most 20. */
export function searchAdminPremises(q: string): Promise<PremiseHit[]> {
  return api<Page<Premise>>(`/admin/premises${queryString({ q, pageSize: 20 })}`).then((r) =>
    r.items.map((p) => ({ id: p.id, houseId: p.houseId, houseName: p.houseName, number: p.number, type: p.type })),
  )
}
