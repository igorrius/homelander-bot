import { useMutation, useQuery, useQueryClient, keepPreviousData } from '@tanstack/react-query'
import type { PickedFile } from '../lib/files'
import { api, type ApiError } from './client'
import type { PremiseType } from './types'

/** General meetings of co-owners: the agenda, the voting's settings, the sheet people fill in and who votes. */

export type MeetingState = 'draft' | 'open' | 'cancelled'

export interface MeetingRow {
  id: number
  title: string
  state: MeetingState
  heldOn: string
  surveyFrom: string
  surveyTo: string
  questionCount: number
  startedAt: string | null
  cancelledAt: string | null
  updatedAt: string
}

export interface MeetingFile extends PickedFile {
  size: number
}

export interface MeetingQuestion {
  /** 0: not saved yet. */
  id: number
  title: string
  resolution: string
  counting: 'area' | 'owner'
  majority: number
  onSheet: boolean
  withdrawn: boolean
  files: MeetingFile[]
}

export interface MeetingSettings {
  answers: { for: string; against: string; abstain: string }
  sheet: 'each' | 'one'
  revote: boolean
  results: 'residents' | 'staff'
  turnout: 'residents' | 'staff'
  houseIds: number[]
  types: PremiseType[]
  fieldIds: number[]
}

/** What is left to do before the voting starts; blocks: it can't start until this is fixed. question: its number, 0 for none. */
export interface MeetingIssue {
  code: string
  blocks: boolean
  question: number
  count: number
  names: string[]
}

/** The part of a meeting its editor changes. */
export interface MeetingDraft {
  title: string
  organisation: string
  heldOn: string
  heldAt: string
  place: string
  surveyFrom: string
  surveyTo: string
  intro: string
  surveyor: string
  settings: MeetingSettings
  questions: MeetingQuestion[]
}

export interface Meeting extends MeetingRow, MeetingDraft {
  rev: number
  cancelReason: string
  /** Areas and weights are hundredths of m². */
  roll: { premises: number; area: number; votes: number; owners: number; weight: number; confirmed: number; pending: number }
  issues: MeetingIssue[]
  ready: boolean
}

export interface MeetingVoter {
  ownershipId: number
  ownerId: number
  premiseId: number
  owner: string
  house: string
  number: string
  type: PremiseType
  area: number
  share: string
  weight: number
  rep: string
  fields: { name: string; value: string }[]
}

export const qkm = {
  all: ['admin', 'meetings'] as const,
  one: (id: number) => ['admin', 'meetings', id] as const,
  voters: (id: number, q: string, page: number) => ['admin', 'meetings', id, 'voters', q, page] as const,
  preview: (id: number, rev: number, sample: boolean, lang: string) => ['admin', 'meetings', id, 'preview', rev, sample, lang] as const,
}

const json = (method: string, body?: unknown): RequestInit => ({ method, body: body === undefined ? undefined : JSON.stringify(body) })

export function useMeetings() {
  return useQuery({ queryKey: qkm.all, queryFn: () => api<MeetingRow[]>('/admin/meetings') })
}

export function useMeeting(id: number) {
  return useQuery({ queryKey: qkm.one(id), queryFn: () => api<Meeting>(`/admin/meetings/${id}`) })
}

function useChanged() {
  const qc = useQueryClient()
  return (m: Meeting) => {
    qc.setQueryData(qkm.one(m.id), m)
    void qc.invalidateQueries({ queryKey: qkm.all, exact: true })
    void qc.invalidateQueries({ queryKey: [...qkm.one(m.id), 'voters'] })
  }
}

export function useCreateMeeting() {
  const changed = useChanged()
  return useMutation<Meeting, ApiError, { title: string; from: number }>({
    mutationFn: (v) => api('/admin/meetings', json('POST', v)), onSuccess: changed,
  })
}

export function useSaveMeeting(id: number) {
  const changed = useChanged()
  return useMutation<Meeting, ApiError, { rev: number; draft: MeetingDraft }>({
    mutationFn: ({ rev, draft }) => api(`/admin/meetings/${id}`, json('PUT', {
      ...draft, rev, questions: draft.questions.map(({ files, ...q }) => ({ ...q, fileIds: files.map((f) => f.id) })),
    })),
    onSuccess: changed,
  })
}

export function useStartMeeting(id: number) {
  const changed = useChanged()
  return useMutation<Meeting, ApiError, number>({ mutationFn: (rev) => api(`/admin/meetings/${id}/start`, json('POST', { rev })), onSuccess: changed })
}

export function useCancelMeeting(id: number) {
  const changed = useChanged()
  return useMutation<Meeting, ApiError, string>({ mutationFn: (reason) => api(`/admin/meetings/${id}/cancel`, json('POST', { reason })), onSuccess: changed })
}

export function useDeleteMeeting() {
  const qc = useQueryClient()
  return useMutation<unknown, ApiError, number>({
    mutationFn: (id) => api(`/admin/meetings/${id}`, json('DELETE')),
    onSuccess: () => qc.invalidateQueries({ queryKey: qkm.all, exact: true }),
  })
}

export function uploadMeetingFile(file: File): Promise<MeetingFile> {
  const body = new FormData()
  body.set('file', file)
  return api('/admin/meetings/files', { method: 'POST', body })
}

export const votersPage = 50

export function useMeetingVoters(id: number, q: string, page: number) {
  const p = new URLSearchParams({ q, limit: String(votersPage), offset: String((page - 1) * votersPage) })
  return useQuery({
    queryKey: qkm.voters(id, q, page), placeholderData: keepPreviousData,
    queryFn: () => api<{ items: MeetingVoter[]; total: number }>(`/admin/meetings/${id}/voters?${p.toString()}`),
  })
}

/** The sheet's pages as pictures; sample fills them in for an invented owner. */
export function useSheetPreview(id: number, rev: number, sample: boolean, lang: string) {
  return useQuery({
    queryKey: qkm.preview(id, rev, sample, lang), staleTime: Infinity, gcTime: 60_000, retry: 2,
    queryFn: () => api<{ pages: string[] }>(`/admin/meetings/${id}/sheet/preview?lang=${encodeURIComponent(lang)}${sample ? '&sample=1' : ''}`),
  })
}

/** The sheet's PDF: blank, or filled in for an ownership record. */
export const sheetURL = (id: number, lang: string, ownership?: number) =>
  `/api/v1/admin/meetings/${id}/sheet?lang=${encodeURIComponent(lang)}${ownership ? `&ownership=${ownership}` : ''}`
