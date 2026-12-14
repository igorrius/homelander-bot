import { keepPreviousData, useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { api, type ApiError } from './client'
import type { Page, PremiseType } from './types'

export type QState = 'draft' | 'open' | 'closed' | 'cancelled'
export type QAudience = 'premise' | 'person' | 'labels'
export type QType =
  | 'info' | 'short_text' | 'long_text' | 'single' | 'multiple' | 'dropdown' | 'yes_no' | 'number' | 'date'
  | 'phone' | 'email' | 'scale' | 'files' | 'premise' | 'consent'
export type QOp = 'equals' | 'not_equals' | 'any_of' | 'answered' | 'not_answered'

/** Every question type, in the order the builder offers them. */
export const qTypes: QType[] = ['yes_no', 'single', 'multiple', 'dropdown', 'short_text', 'long_text', 'number', 'scale',
  'date', 'phone', 'email', 'files', 'premise', 'consent', 'info']

export interface QCondition {
  question: string
  op: QOp
  values?: string[]
}

export interface QOption {
  id: string
  text: string
}

export interface QQuestion {
  id: string
  type: QType
  title: string
  help?: string
  required?: boolean
  options?: QOption[]
  /** Choice questions: an "Other: …" option with a text. */
  other?: boolean
  min?: number
  max?: number
  unit?: string
  minLabel?: string
  maxLabel?: string
  show?: QCondition
}

export interface QPage {
  id: string
  title?: string
  description?: string
  show?: QCondition
  questions: QQuestion[]
}

export interface QSchema {
  pages: QPage[]
}

export interface QAnswer {
  text?: string
  choices?: string[]
  other?: string
  number?: number
  files?: string[]
  checked?: boolean
}

export type QAnswers = Record<string, QAnswer>

/** A questionnaire as admins see it. */
export interface AdminQuestionnaire {
  id: number
  title: string
  description: string
  schema: QSchema
  audience: QAudience
  /** Empty: every house (or only the chosen entrances). */
  houseIds: number[]
  entranceIds: number[]
  /** Empty: every status. */
  statusIds: number[]
  premiseTypes: PremiseType[]
  targetLabelIds: number[]
  labelIds: number[]
  allowEdit: boolean
  resultsVisible: boolean
  /** Only the announcement to labelIds: no personal invitation, no automatic reminder. */
  announceOnly: boolean
  endsAt: string | null
  state: QState
  publishedAt: string | null
  closedAt: string | null
  cancelReason: string
  /** When those who hadn't answered were last reminded. */
  remindedAt: string | null
  stats: { audience: number; submitted: number; drafts: number }
  createdAt: string
  updatedAt: string
  createdBy: { id: number; name: string } | null
  updatedBy: { id: number; name: string } | null
}

export interface QuestionnaireInput {
  title?: string
  description?: string
  schema?: QSchema
  audience?: QAudience
  houseIds?: number[]
  entranceIds?: number[]
  statusIds?: number[]
  premiseTypes?: PremiseType[]
  targetLabelIds?: number[]
  labelIds?: number[]
  allowEdit?: boolean
  resultsVisible?: boolean
  announceOnly?: boolean
  endsAt?: string
  clearEnd?: boolean
}

export type QTab = 'drafts' | 'open' | 'finished'

const json = (method: string, body?: unknown): RequestInit => ({ method, body: body === undefined ? undefined : JSON.stringify(body) })

export const qkq = {
  admin: ['admin', 'questionnaires'] as const,
  list: (tab: QTab, page: number) => ['admin', 'questionnaires', 'list', tab, page] as const,
  one: (id: number) => ['admin', 'questionnaires', 'one', id] as const,
}

function changed(qc: QueryClient, q?: AdminQuestionnaire) {
  if (q) qc.setQueryData(qkq.one(q.id), q)
  void qc.invalidateQueries({ queryKey: qkq.admin })
}

export const qPageSize = 20

export function useQuestionnaires(tab: QTab, page: number, enabled = true) {
  return useQuery({
    queryKey: qkq.list(tab, page),
    enabled,
    queryFn: () => api<Page<AdminQuestionnaire>>(`/admin/questionnaires?tab=${tab}&page=${page}&pageSize=${qPageSize}`),
    placeholderData: keepPreviousData,
  })
}

export function useQuestionnaire(id: number | null) {
  return useQuery({
    queryKey: qkq.one(id ?? 0),
    queryFn: () => api<AdminQuestionnaire>(`/admin/questionnaires/${id}`),
    enabled: id !== null,
  })
}

export function useCreateQuestionnaire() {
  const qc = useQueryClient()
  return useMutation<AdminQuestionnaire, ApiError, QuestionnaireInput>({
    mutationFn: (body) => api<AdminQuestionnaire>('/admin/questionnaires', json('POST', body)),
    onSuccess: (q) => changed(qc, q),
  })
}

export function useUpdateQuestionnaire() {
  const qc = useQueryClient()
  return useMutation<AdminQuestionnaire, ApiError, { id: number; input: QuestionnaireInput }>({
    mutationFn: ({ id, input }) => api<AdminQuestionnaire>(`/admin/questionnaires/${id}`, json('PATCH', input)),
    onSuccess: (q) => changed(qc, q),
  })
}

export type QAction = 'validate' | 'publish' | 'close' | 'cancel' | 'duplicate'

export function useQuestionnaireAction() {
  const qc = useQueryClient()
  return useMutation<AdminQuestionnaire, ApiError, { id: number; action: QAction; reason?: string }>({
    mutationFn: ({ id, action, reason }) =>
      api<AdminQuestionnaire>(`/admin/questionnaires/${id}/${action}`, json('POST', action === 'cancel' ? { reason } : undefined)),
    onSuccess: (q) => changed(qc, q),
  })
}

export function useDeleteQuestionnaire() {
  const qc = useQueryClient()
  return useMutation<null, ApiError, number>({
    mutationFn: (id) => api<null>(`/admin/questionnaires/${id}`, json('DELETE')),
    onSuccess: (_, id) => {
      qc.removeQueries({ queryKey: qkq.one(id) })
      changed(qc)
    },
  })
}

// ---- Cabinet: the forms a resident fills in ----

/** A photo or PDF attached to an answer; answers refer to it by name. */
export interface QFile {
  name: string
  fileName: string
  contentType: string
  size: number
}

export interface QResponseView {
  state: 'draft' | 'submitted'
  answers: QAnswers
  updatedAt: string
  submittedAt: string | null
  byName: string
  byMe: boolean
}

/** A premise (or the person) the user answers for. */
export interface QUnit {
  unit: string
  premiseId: number | null
  houseName: string
  number: string
  type: PremiseType
  entranceNumber: number
  entranceName: string
  floor: number | null
  response: QResponseView | null
  files: QFile[]
}

export interface CabinetQuestionnaire {
  id: number
  title: string
  description: string
  /** Only in the detail view. */
  schema?: QSchema
  audience: QAudience
  allowEdit: boolean
  /** The summary is shown once the questionnaire is closed. */
  resultsVisible: boolean
  endsAt: string | null
  state: QState
  closedAt: string | null
  units: QUnit[]
}

export type MyQTab = 'open' | 'finished'

export const qkm = {
  all: ['questionnaires'] as const,
  list: (tab: MyQTab) => ['questionnaires', 'list', tab] as const,
  one: (id: number) => ['questionnaires', 'one', id] as const,
}

const retryUnless404 = (count: number, err: unknown) => !((err as ApiError | null)?.status === 404) && count < 1

/** Whether a unit still waits for its answers. */
export const unitWaits = (u: QUnit) => u.response?.state !== 'submitted'

export function useMyQuestionnaires(tab: MyQTab, enabled = true) {
  return useQuery({
    enabled,
    queryKey: qkm.list(tab),
    queryFn: () => api<{ items: CabinetQuestionnaire[] }>(`/questionnaires?tab=${tab}`),
    retry: retryUnless404,
  })
}

export function useMyQuestionnaire(id: number) {
  return useQuery({
    queryKey: qkm.one(id),
    queryFn: () => api<CabinetQuestionnaire>(`/questionnaires/${id}`),
    enabled: id > 0,
    retry: retryUnless404,
  })
}

export function useAnswerQuestionnaire(id: number) {
  const qc = useQueryClient()
  return useMutation<CabinetQuestionnaire, ApiError, { unit: string; answers: QAnswers; submit: boolean }>({
    mutationFn: ({ unit, answers, submit }) => api(`/questionnaires/${id}/units/${unit}`, json('PUT', { answers, submit })),
    onSuccess: (q) => {
      qc.setQueryData(qkm.one(id), q)
      void qc.invalidateQueries({ queryKey: [...qkm.all, 'list'] })
    },
  })
}

export function useUploadQuestionnaireFile(id: number) {
  return useMutation<QFile, ApiError, { unit: string; question: string; file: File }>({
    mutationFn: ({ unit, question, file }) => {
      const body = new FormData()
      body.append('question', question)
      body.append('file', file)
      return api(`/questionnaires/${id}/units/${unit}/files`, { method: 'POST', body })
    },
  })
}

/** Where a response's file is served (to admins and to whoever answers for its unit). */
export const questionnaireFileUrl = (id: number, name: string) => `/api/v1/questionnaires/${id}/files/${encodeURIComponent(name)}`

// ---- Results ----

export interface QOptionCount {
  id: string
  text: string
  count: number
}

/** One question summed up over the sent responses (as each respondent saw the form). */
export interface QSummary {
  id: string
  title: string
  type: QType
  shown: number
  answered: number
  options: QOptionCount[]
  otherTexts: string[]
  avg: number | null
  min: number | null
  max: number | null
  texts: string[]
  files: number
  checked: number
}

export type QRowState = 'none' | 'draft' | 'submitted'

export interface QResultRow {
  unit: string
  premiseId: number | null
  houseName: string
  number: string
  type: PremiseType
  entranceNumber: number
  entranceName: string
  floor: number | null
  personName: string
  state: QRowState
  answers: QAnswers
  byName: string
  via: string
  updatedAt: string | null
  submittedAt: string | null
  files: QFile[]
  inAudience: boolean
}

export interface QResults {
  audience: number
  submitted: number
  drafts: number
  rows: QResultRow[]
  summary: QSummary[]
}

export function useQuestionnaireResults(id: number, enabled = true) {
  return useQuery({
    enabled,
    queryKey: [...qkq.one(id), 'results'] as const,
    queryFn: () => api<QResults>(`/admin/questionnaires/${id}/results`),
  })
}

/** What residents see of a finished questionnaire that shows its results. */
export function useQuestionnaireSummary(id: number, enabled = true) {
  return useQuery({
    enabled,
    queryKey: [...qkm.one(id), 'summary'] as const,
    queryFn: () => api<{ summary: QSummary[] }>(`/questionnaires/${id}/summary`),
    retry: retryUnless404,
  })
}

export type QExportFormat = 'csv' | 'xlsx' | 'files'

export const questionnaireExportUrl = (id: number, format: QExportFormat, lang: string) =>
  `/api/v1/admin/questionnaires/${id}/export/${format}?lang=${encodeURIComponent(lang)}`

/** Reminds everyone whose premise (or who) hasn't answered; at most once in 12 hours. */
/** How many people a reminder would go to now; fetched only while the admin is confirming it. */
export function useRemindCount(id: number, enabled: boolean) {
  return useQuery<{ people: number }, ApiError>({
    queryKey: ['admin', 'questionnaires', 'remind', id],
    queryFn: () => api(`/admin/questionnaires/${id}/remind`),
    enabled,
    staleTime: 0,
    gcTime: 0,
  })
}

export function useRemindQuestionnaire() {
  const qc = useQueryClient()
  return useMutation<{ people: number }, ApiError, number>({
    mutationFn: (id) => api(`/admin/questionnaires/${id}/remind`, json('POST')),
    onSuccess: (_, id) => void qc.invalidateQueries({ queryKey: qkq.one(id) }),
  })
}
