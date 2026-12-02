import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from './client'
import { queryString } from './admin'
import type { UserRef } from './property'
import type { HouseKey } from './stock'

/** What an export of the register holds. */
export interface ExportCounts {
  premises: number
  ownerships: number
  poas: number
  /** Records an admin deleted or a resident withdrew (from the audit log). */
  deletedRecords: number
  /** Current documents: their files go into documents/. */
  documents: number
  deletedDocuments: number
  /** Current documents whose file is not on the server (known once the export is made). */
  missingFiles: number
}

export interface ExportEstimate extends ExportCounts {
  date: string
  documentBytes: number
  /** About how large the ZIP will be, in bytes. */
  size: number
  /** The largest export downloaded straight away; a larger one is prepared in the background. */
  limit: number
  background: boolean
}

export type ExportStatus = 'building' | 'ready' | 'failed'

/** An export prepared in the background, kept for a day. */
export interface RegisterExport {
  token: string
  scope: 'all' | 'house' | 'common'
  houseId: number | null
  houseName: string
  date: string
  status: ExportStatus
  size: number
  error: string
  counts: ExportCounts
  createdBy: UserRef | null
  createdAt: string
  finishedAt: string | null
  expiresAt: string
}

export interface ExportQuery {
  house?: HouseKey
  date: string
  lang?: string
}

const qke = {
  estimate: (q: ExportQuery) => ['admin', 'property', 'export', 'estimate', q] as const,
  list: ['admin', 'property', 'export', 'list'] as const,
}

export function useExportEstimate(q: ExportQuery, enabled: boolean) {
  return useQuery({
    queryKey: qke.estimate(q),
    queryFn: () => api<ExportEstimate>(`/admin/property/export/estimate${queryString({ house: q.house, date: q.date })}`),
    enabled,
    placeholderData: keepPreviousData,
  })
}

/** The prepared exports; refreshed every 3 s while one is being built. */
export function usePreparedExports() {
  return useQuery({
    queryKey: qke.list,
    queryFn: () => api<{ items: RegisterExport[] }>('/admin/property/exports'),
    refetchInterval: (q) => (q.state.data?.items.some((e) => e.status === 'building') ? 3000 : false),
  })
}

export function useStartExport() {
  const qc = useQueryClient()
  return useMutation<RegisterExport, ApiError, ExportQuery>({
    mutationFn: (q) => api<RegisterExport>('/admin/property/exports', { method: 'POST', body: JSON.stringify({ house: q.house === undefined ? '' : String(q.house), date: q.date, lang: q.lang }) }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: qke.list }),
  })
}

export function useDeleteExport() {
  const qc = useQueryClient()
  return useMutation<void, ApiError, string>({
    mutationFn: (token) => api<void>(`/admin/property/exports/${token}`, { method: 'DELETE' }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: qke.list }),
  })
}

/** Where a small export downloads straight away. */
export function exportDownloadUrl(q: ExportQuery): string {
  return `/api/v1/admin/property/export.zip${queryString({ house: q.house, date: q.date, lang: q.lang })}`
}

/** Where a prepared export downloads. */
export const preparedExportUrl = (token: string) => `/api/v1/admin/property/exports/${token}/file`
