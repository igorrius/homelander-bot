import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { qka, queryString } from './admin'
import { api, ApiError } from './client'
import type { LocalizedText, PremiseType, UserStatus } from './types'

/** The state of a resident list row, by the account its number belongs to (if any). */
export type ListState = 'waiting' | 'review' | 'registered' | 'rejected' | 'disabled'

export const listStates: ListState[] = ['waiting', 'review', 'registered', 'rejected', 'disabled']

export interface ResidentListRow {
  id: number
  /** Masked: the list keeps no number whole ("+380 50 ••• ••67"). */
  phone: string
  premise: { id: number; houseName: string; number: string; type: PremiseType; entranceNumber: number | null; entranceName: string } | null
  statusNames: LocalizedText | null
  note: string
  state: ListState
  user: { id: number; firstName: string; lastName: string; status: UserStatus } | null
  createdAt: string
}

export interface ResidentListPage {
  items: ResidentListRow[]
  total: number
  counts: Record<ListState, number>
}

export interface ResidentListQuery {
  state?: ListState
  /** A phone number (found whole) or the start of a premise number, or a part of the note. */
  q?: string
  page?: number
  pageSize?: number
}

export interface ListImportLine {
  line: number
  phone: string
  premise: string
  outcome: 'duplicate' | 'exists' | 'error'
  errors: Record<string, string>
}

export interface ListImportResult {
  dryRun: boolean
  added: number
  duplicates: number
  existing: number
  errors: number
  /** Pending applications the new rows approve (would approve, in a dry run). */
  approved: number
  lines: ListImportLine[]
}

export interface ApplicationSettings {
  pendingCap: number
  minPendingCap: number
  maxPendingCap: number
  /** Hours a stranger shown the form with a group join request has to send it; 0 = never declined. */
  joinFormHours: number
  maxJoinFormHours: number
  /** Days a rejected applicant's data is kept before the system erases it; 0 = kept for good. */
  rejectedEraseDays: number
  maxRejectedEraseDays: number
}

const keys = {
  list: (q?: ResidentListQuery) => (q ? (['admin', 'resident-list', q] as const) : (['admin', 'resident-list'] as const)),
  settings: ['admin', 'applications', 'settings'] as const,
}

export function useResidentList(q: ResidentListQuery) {
  return useQuery({
    queryKey: keys.list(q),
    queryFn: () => api<ResidentListPage>(`/admin/resident-list${queryString(q)}`),
    placeholderData: keepPreviousData,
  })
}

function listChanged(qc: ReturnType<typeof useQueryClient>) {
  void qc.invalidateQueries({ queryKey: keys.list() })
  void qc.invalidateQueries({ queryKey: qka.users() })
  void qc.invalidateQueries({ queryKey: qka.summary })
}

/** Checks (dryRun) or adds a list: a file, or pasted cells sent as one. */
export function useImportResidentList() {
  const qc = useQueryClient()
  return useMutation<ListImportResult, ApiError, { file: Blob; dryRun: boolean }>({
    mutationFn: ({ file, dryRun }) => {
      const body = new FormData()
      body.append('file', file, 'list.csv')
      return api<ListImportResult>(`/admin/resident-list/import${dryRun ? '?dryRun=true' : ''}`, { method: 'POST', body })
    },
    onSuccess: (res) => {
      if (!res.dryRun) listChanged(qc)
    },
  })
}

export function useDeleteResidentList() {
  const qc = useQueryClient()
  return useMutation<{ deleted: number }, ApiError, { ids?: number[]; all?: boolean }>({
    mutationFn: (body) => api('/admin/resident-list/delete', { method: 'POST', body: JSON.stringify(body) }),
    onSuccess: () => listChanged(qc),
  })
}

export function useApplicationSettings() {
  return useQuery({ queryKey: keys.settings, queryFn: () => api<ApplicationSettings>('/admin/applications/settings') })
}

export function useSaveApplicationSettings() {
  const qc = useQueryClient()
  return useMutation<ApplicationSettings, ApiError, { pendingCap: number; joinFormHours: number; rejectedEraseDays: number }>({
    mutationFn: (body) => api<ApplicationSettings>('/admin/applications/settings', { method: 'PUT', body: JSON.stringify(body) }),
    onSuccess: (s) => qc.setQueryData(keys.settings, s),
  })
}

/** Approves several pending applications; failed are the ids no longer pending. */
export function useApproveApplications() {
  const qc = useQueryClient()
  return useMutation<{ approved: number; failed: number[] }, ApiError, number[]>({
    mutationFn: (ids) => api('/admin/applications/approve', { method: 'POST', body: JSON.stringify({ ids }) }),
    onSuccess: () => listChanged(qc),
  })
}
