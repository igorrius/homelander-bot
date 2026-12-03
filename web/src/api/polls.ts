import { keepPreviousData, useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { api, apiBlob, ApiError } from './client'
import type { Page, PostDelivery, PremiseType } from './types'

export type PollState = 'draft' | 'open' | 'closed' | 'cancelled'
export type CountMode = 'apartment' | 'person'
export type RuleBase = 'eligible' | 'cast'

export interface PollOption {
  index: number
  text: string
}

export interface PollResult {
  counts: number[]
  cast: number
  eligible: number
  /** Whether the decision rule passed; null without a rule. */
  passed: boolean | null
}

export interface HouseTurnout {
  /** null: premises of the whole community. */
  houseId: number | null
  name: string
  voted: number
  eligible: number
}

/** A poll as admins see it. */
export interface AdminPoll {
  id: number
  question: string
  description: string
  /** For / Against, translated; otherwise the admin's own options. */
  standard: boolean
  options: PollOption[]
  multiple: boolean
  /** 0: no limit. */
  maxChoices: number
  /** Empty: every house. */
  houseIds: number[]
  /** Entrances whose residents vote too (with houses: either); empty with no houses: everyone. */
  entranceIds?: number[]
  statusIds: number[]
  labelIds: number[]
  /** The premise types that vote in apartment mode. */
  premiseTypes: PremiseType[]
  count: CountMode
  endsAt: string
  liveResults: boolean
  openVote: boolean
  showOnSite: boolean
  ruleOption: number | null
  rulePercent: number
  ruleBase: RuleBase
  state: PollState
  publishedAt: string | null
  closedAt: string | null
  cancelReason: string
  /** Live for an open poll, frozen for a closed one. */
  result: PollResult | null
  /** Only in the answer for one poll, apartment mode. */
  houses?: HouseTurnout[]
  createdAt: string
  updatedAt: string
  createdBy: { id: number; name: string } | null
  updatedBy: { id: number; name: string } | null
  delivery: { pending: number; sent: number; failed: number }
  deliveries?: PostDelivery[]
}

/** One unit's vote with its history, for admins. */
export interface PollBallot {
  unit: string
  /** null in person mode and for a community premise. */
  houseId: number | null
  houseName: string
  number: string
  type: PremiseType
  /** The person, in person mode. */
  person: string
  options: number[]
  castBy: { id: number; name: string } | null
  castAt: string
  via: string
  history: { from: number[]; to: number[]; by: { id: number; name: string } | null; via: string; at: string }[]
}

/** A unit the signed-in person may vote for, with its current vote. */
export interface UnitBallot {
  unit: string
  /** '' for a community premise. */
  houseName: string
  number: string
  type: PremiseType
  /** null: not voted yet. */
  options: number[] | null
  version: number
  castByName: string
  /** false when someone else of the flat cast it. */
  castByMe: boolean
  castAt: string | null
}

/** A poll in the cabinet. */
export interface CabinetPoll {
  id: number
  question: string
  description: string
  options: PollOption[]
  multiple: boolean
  maxChoices: number
  count: CountMode
  /** Names of the statuses that vote. */
  statuses: string[]
  /** Names of the houses; empty: every house. */
  houses: string[]
  endsAt: string
  state: PollState
  closedAt: string | null
  cancelReason: string
  liveResults: boolean
  openVote: boolean
  voted: number
  eligible: number
  /** Only once residents may see them. */
  results: PollResult | null
  ruleOption: number | null
  rulePercent: number
  ruleBase: RuleBase
  /** A unit of this person has not voted yet. */
  myTurn: boolean
  mine: UnitBallot[]
  /** How each flat voted, in an open vote once results show. */
  apartments?: { houseName: string; number: string; type: PremiseType; options: number[] }[]
  /** This person may download the poll's report (open level). */
  report?: boolean
}

/** What an admin sets; absent fields stay as they are. ruleOption -1 removes the rule. */
export interface PollInput {
  question?: string
  description?: string
  standard?: boolean
  options?: string[]
  multiple?: boolean
  maxChoices?: number
  houseIds?: number[]
  entranceIds?: number[]
  statusIds?: number[]
  labelIds?: number[]
  premiseTypes?: PremiseType[]
  count?: CountMode
  endsAt?: string
  liveResults?: boolean
  openVote?: boolean
  showOnSite?: boolean
  ruleOption?: number
  rulePercent?: number
  ruleBase?: RuleBase
}

export type PollTab = 'drafts' | 'open' | 'finished'

const json = (method: string, body?: unknown): RequestInit => ({ method, body: body === undefined ? undefined : JSON.stringify(body) })

/** Query keys of polls: admin ones under 'admin', the resident's under 'cabinet'. */
export const qkp = {
  admin: ['admin', 'polls'] as const,
  list: (tab: PollTab, page: number) => ['admin', 'polls', 'list', tab, page] as const,
  poll: (id: number) => ['admin', 'polls', 'poll', id] as const,
  ballots: (id: number, f: BallotFilter = {}) => ['admin', 'polls', 'ballots', id, f] as const,
  cabinet: ['cabinet', 'polls'] as const,
  cabinetList: (tab: 'open' | 'finished', page: number) => ['cabinet', 'polls', 'list', tab, page] as const,
  cabinetPoll: (id: number) => ['cabinet', 'polls', 'poll', id] as const,
}

const retryUnless404 = (count: number, err: unknown) => !(err instanceof ApiError && err.status === 404) && count < 1

function pollsChanged(qc: QueryClient, poll?: AdminPoll) {
  if (poll) qc.setQueryData(qkp.poll(poll.id), poll)
  void qc.invalidateQueries({ queryKey: qkp.admin })
  void qc.invalidateQueries({ queryKey: qkp.cabinet })
}

export const pageSize = 20

export function usePolls(tab: PollTab, page: number) {
  return useQuery({
    queryKey: qkp.list(tab, page),
    queryFn: () => api<Page<AdminPoll>>(`/admin/polls?tab=${tab}&page=${page}&pageSize=${pageSize}`),
    placeholderData: keepPreviousData,
  })
}

/** One poll; refreshed every 10 s while it is open (turnout moves). */
export function usePoll(id: number | null) {
  return useQuery({
    queryKey: qkp.poll(id ?? 0),
    queryFn: () => api<AdminPoll>(`/admin/polls/${id}`),
    enabled: id !== null,
    refetchInterval: (q) => (q.state.data?.state === 'open' ? 10000 : false),
  })
}

/** Which votes to list: a page, a house ("common": community premises), an answer, a premise number or a name. */
export interface BallotFilter {
  page?: number
  house?: number | 'common'
  option?: number
  q?: string
}

export const ballotsPageSize = 50

/** One page of a poll's votes, filtered on the server. */
export function usePollBallots(id: number, f: BallotFilter, enabled: boolean) {
  const qs = new URLSearchParams({ page: String(f.page ?? 1), pageSize: String(ballotsPageSize) })
  if (f.house) qs.set('house', String(f.house))
  if (f.option !== undefined) qs.set('option', String(f.option))
  if (f.q) qs.set('q', f.q)
  return useQuery({
    queryKey: qkp.ballots(id, f),
    queryFn: () => api<Page<PollBallot>>(`/admin/polls/${id}/ballots?${qs}`),
    enabled,
    placeholderData: keepPreviousData,
  })
}

/** A report's level: open (what residents see, fit for chats) or closed (admins). */
export type ReportLevel = 'open' | 'closed'
export type ReportFormat = 'pdf' | 'png' | 'svg' | 'csv'

/** The admin path of a poll's report in a format, level and language (the page's). */
export const pollReportPath = (id: number, format: ReportFormat, level: ReportLevel, lang: string) =>
  `/admin/polls/${id}/report/${format}?level=${level}&lang=${lang}`

/** The file name a report downloads as. */
export const pollReportFile = (id: number, format: ReportFormat, level: ReportLevel) => `poll-${id}-report-${level}.${format}`

/** A blob as a data: URL, which needs no revoking. */
function dataUrl(blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const r = new FileReader()
    r.onload = () => resolve(String(r.result))
    r.onerror = () => reject(r.error)
    r.readAsDataURL(blob)
  })
}

/** The report's card as an SVG data: URL, for the preview. */
export function usePollReportPreview(id: number, level: ReportLevel, lang: string) {
  return useQuery<string, ApiError>({
    queryKey: ['admin', 'polls', id, 'report', level, lang],
    queryFn: async () => dataUrl(await apiBlob(pollReportPath(id, 'svg', level, lang))),
    retry: false,
  })
}

export function useCreatePoll() {
  const qc = useQueryClient()
  return useMutation<AdminPoll, ApiError, PollInput>({
    mutationFn: (body) => api<AdminPoll>('/admin/polls', json('POST', body)),
    onSuccess: (p) => pollsChanged(qc, p),
  })
}

export function useUpdatePoll() {
  const qc = useQueryClient()
  return useMutation<AdminPoll, ApiError, { id: number; input: PollInput }>({
    mutationFn: ({ id, input }) => api<AdminPoll>(`/admin/polls/${id}`, json('PATCH', input)),
    onSuccess: (p) => pollsChanged(qc, p),
  })
}

/** Publishes, closes or cancels (with a reason) a poll. */
export function usePollAction() {
  const qc = useQueryClient()
  return useMutation<AdminPoll, ApiError, { id: number; action: 'publish' | 'close' | 'cancel'; reason?: string }>({
    mutationFn: ({ id, action, reason }) =>
      api<AdminPoll>(`/admin/polls/${id}/${action}`, json('POST', action === 'cancel' ? { reason } : undefined)),
    onSuccess: (p) => pollsChanged(qc, p),
  })
}

export function useDeletePoll() {
  const qc = useQueryClient()
  return useMutation<null, ApiError, number>({
    mutationFn: (id) => api<null>(`/admin/polls/${id}`, json('DELETE')),
    onSuccess: (_, id) => {
      qc.removeQueries({ queryKey: qkp.poll(id) })
      pollsChanged(qc)
    },
  })
}

export const cabinetPageSize = 20

/** One page of the community's polls of a tab. */
export function useCabinetPolls(tab: 'open' | 'finished', page = 1, enabled = true) {
  return useQuery({
    enabled,
    queryKey: qkp.cabinetList(tab, page),
    queryFn: () => api<Page<CabinetPoll>>(`/polls?tab=${tab}&page=${page}&pageSize=${cabinetPageSize}`),
    retry: retryUnless404,
    placeholderData: keepPreviousData,
  })
}

export function useCabinetPoll(id: number) {
  return useQuery({
    queryKey: qkp.cabinetPoll(id),
    queryFn: () => api<CabinetPoll>(`/polls/${id}`),
    enabled: id > 0,
    retry: retryUnless404,
  })
}

/** A vote was refused because someone of the same flat changed it first. */
export class VoteConflict extends Error {
  readonly current: UnitBallot
  constructor(current: UnitBallot) {
    super('vote conflict')
    this.current = current
  }
}

export interface VoteInput {
  unit: string
  options: number[]
  version: number
}

/** Votes for a unit; a 409 with the flat's current vote rejects with VoteConflict. */
export function useVote(id: number) {
  const qc = useQueryClient()
  return useMutation<UnitBallot, Error, VoteInput>({
    mutationFn: async (body) => {
      const res = await fetch(`/api/v1/polls/${id}/vote`, {
        method: 'POST', body: JSON.stringify(body), credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json', 'X-Requested-With': 'homelander', Accept: 'application/json' },
      })
      const data: unknown = await res.json().catch(() => null)
      const conflict = (data as { conflict?: UnitBallot } | null)?.conflict
      if (res.status === 409 && conflict) throw new VoteConflict(conflict)
      if (!res.ok) {
        const e = (data as { error?: { code?: string; fields?: Record<string, string>; details?: Record<string, string> } } | null)?.error
        throw new ApiError(res.status, e?.code ?? 'unknown', e?.fields ?? {}, e?.details ?? {})
      }
      return data as UnitBallot
    },
    onSettled: () => void qc.invalidateQueries({ queryKey: qkp.cabinet }),
  })
}
