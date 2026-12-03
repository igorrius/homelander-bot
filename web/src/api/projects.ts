import { keepPreviousData, useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { api, ApiError } from './client'
import type { Page, PremiseHit, PremiseType } from './types'

export type ProjectStatus = 'idea' | 'preparation' | 'execution' | 'done' | 'cancelled'
export const projectStatuses: ProjectStatus[] = ['idea', 'preparation', 'execution', 'done', 'cancelled']
export const isFinished = (s: ProjectStatus) => s === 'done' || s === 'cancelled'
export type ProjectScope = 'community' | 'houses' | 'entrances'
export type SuggestMode = 'none' | 'equal' | 'area'
export type PayWayKind = 'jar' | 'account' | 'cash' | 'other'
export const payWayKinds: PayWayKind[] = ['jar', 'account', 'cash', 'other']
export const maxPayWays = 5

/** One way to pay: a jar has a url, an account recipient / iban / purpose, cash and other a text. */
export interface PayWay {
  kind: PayWayKind
  url?: string
  recipient?: string
  iban?: string
  purpose?: string
  text?: string
}

/** Money still waiting for the team's confirmation: only the Money and Project team and admins get it. */
export interface Pending {
  amount: number
  count: number
}

/** An other source (a sponsor, state aid) with its confirmed money. */
export interface OtherSource {
  name: string
  amount: number
}

/** A stage. Its money fields are there only while the project's collection is on; spent only with expenses. */
export interface ProjectStage {
  id: number
  title: string
  status: ProjectStatus
  /** Minor units (kopecks); null: no target. */
  target?: number | null
  collectionOpen?: boolean
  suggest?: SuggestMode
  collected?: number
  otherSources?: OtherSource[]
  /** Premises that count and gave to this stage. */
  contributed?: number
  pending?: Pending
  spent?: number
}

/** How far the work is: Done of the stages not cancelled, or the team's percentage without stages. */
export type WorkProgress = { kind: 'stages'; done: number; total: number; percent: number } | { kind: 'percent'; percent: number }

export type ContributionState = 'pending' | 'confirmed' | 'rejected' | 'cancelled' | 'withdrawn'
export type ContributionWay = PayWayKind

/** One of the viewer's homes as the project sees it. */
export interface ProjectHome {
  premise: PremiseHit
  /** The premise counts for the project: its residents may say "I contributed". */
  counted: boolean
  /** Its confirmed money to the whole project. */
  contributed: number
  /** The open collection's suggested amount; null: none. */
  suggested: number | null
}

/** The viewer's own "I contributed". */
export interface MySubmission {
  id: number
  premise: PremiseHit | null
  amount: number
  day: string
  way: ContributionWay
  note: string
  state: ContributionState
  reason: string
  createdAt: string
}

/** A contribution as the Money and Project team and admins see it. */
export interface Contribution {
  id: number
  stageId: number
  premise: PremiseHit | null
  otherName: string
  amount: number
  day: string
  way: ContributionWay
  note: string
  state: ContributionState
  reason: string
  origin: 'resident' | 'team'
  createdBy: string
  confirmedBy: string
  updatedBy: string
  createdAt: string
  decidedAt: string | null
  updatedAt: string
}

export interface ContributionEvent {
  at: string
  by: string
  action: 'submitted' | 'recorded' | 'confirmed' | 'rejected' | 'withdrawn' | 'updated' | 'cancelled'
  reason: string
  premise: PremiseHit | null
  otherName: string
  stageId: number
  amount: number
  day: string
  way: ContributionWay
  note: string
  state: ContributionState
}

export interface QueueItem extends Contribution {
  project: { id: number; title: string; currency: string }
  stageTitle: string
}

/** What a contribution form sends: a premise or another source's name. */
export interface ContributionInput {
  stageId?: number
  premiseId?: number | null
  otherName?: string
  amount: number
  day: string
  way: ContributionWay
  note: string
  reason?: string
}

/** Ticks of a team member: money, work, and "Project" (manage). */
export interface ProjectPerms {
  money: boolean
  work: boolean
  manage: boolean
}

export interface ProjectMember extends ProjectPerms {
  /** Only for admins. */
  userId?: number
  name: string
}

/** A project as the signed-in person may see it, with what they may do. */
export interface Project {
  id: number
  title: string
  summary: string
  description: string
  coverUrl: string | null
  status: ProjectStatus
  published: boolean
  publishedAt: string | null
  scope: ProjectScope
  houseIds: number[]
  entranceIds: number[]
  /** Who it is for, in words: "the whole community", house names, or "house · entrance". */
  scopeText: string
  premiseTypes: PremiseType[]
  /** Days "YYYY-MM-DD"; '' = not set. */
  plannedStart: string
  plannedEnd: string
  actualEnd: string
  payWays: PayWay[]
  showContributors: boolean
  showExpenses: boolean
  showOnSite: boolean
  sitePage: string
  polls: { id: number; question: string; state: string }[]
  stages: ProjectStage[]
  /** The parts of the project (§4.3): while the collection is off no money is anywhere in it. */
  collectionOn: boolean
  expensesOn: boolean
  /** The project's own collection while it has no stages and collects; null otherwise. */
  collection: { target: number | null; open: boolean; suggest: SuggestMode } | null
  /** The collection's totals; null while the collection is off. */
  totals: {
    target: number | null; collected: number; otherSources: number; others: OtherSource[]; contributed: number
    pending?: Pending
  } | null
  /** Premises that count for the collection; null while it is off. */
  counted: number | null
  /** Spent on expenses; null while they are off. */
  spent: number | null
  /** How far the work is; null when only the status says it. */
  progress: WorkProgress | null
  /** The team's percentage for a project without stages. */
  progressPercent: number | null
  team: ProjectMember[]
  currency: string
  can: {
    manage: boolean; edit: boolean; stageStatus: boolean; admin: boolean
    /** Record, confirm, reject, edit and cancel contributions. */
    money: boolean
    /** See who gave how much, pending money and history. */
    seeMoney: boolean
    /** Say "I contributed" now. */
    contribute: boolean
  }
  myPerms: ProjectPerms
  /** The collection "I contributed" goes to; title '' for the project's own; null when none is open. */
  openCollection: { stageId: number; title: string; target: number | null; suggest: SuggestMode } | null
  mine: ProjectHome[]
  mySubmissions: MySubmission[]
  /** Premises that contributed: for the team, and for residents with Open collection. */
  contributors?: PremiseHit[]
  /** For the team: the equal suggestion and how many premises have no area in "by area" mode. */
  teamSuggest?: { perPremise: number | null; areaMissing: number }
  /** Every stage is Done or Cancelled but the project is not. */
  allStagesFinished: boolean
  createdAt: string
  updatedAt: string
}

/** What a change sends; absent fields stay as they are. */
export interface ProjectInput {
  title?: string
  summary?: string
  description?: string
  status?: ProjectStatus
  scope?: ProjectScope
  houseIds?: number[]
  entranceIds?: number[]
  premiseTypes?: PremiseType[]
  plannedStart?: string
  plannedEnd?: string
  actualEnd?: string
  payWays?: PayWay[]
  showContributors?: boolean
  showExpenses?: boolean
  showOnSite?: boolean
  sitePage?: string
  pollIds?: number[]
  collection?: StageInput
  collectionOn?: boolean
  expensesOn?: boolean
  /** null clears it. */
  progressPercent?: number | null
}

/** A stage's change; target 0 clears it. */
export interface StageInput {
  title?: string
  status?: ProjectStatus
  target?: number
  collectionOpen?: boolean
  suggest?: SuggestMode
}

export interface ProjectOptions {
  houses: { id: number; name: string }[]
  entrances: { id: number; houseId: number; houseName: string; label: string }[]
  polls: { id: number; question: string; state: string }[]
}

export type CabinetTab = 'active' | 'finished' | 'mine'
export type AdminTab = 'drafts' | 'active' | 'finished'

const json = (method: string, body?: unknown): RequestInit => ({ method, body: body === undefined ? undefined : JSON.stringify(body) })

export const qkProjects = {
  admin: ['admin', 'projects'] as const,
  adminList: (tab: AdminTab, page: number) => ['admin', 'projects', 'list', tab, page] as const,
  adminOne: (id: number) => ['admin', 'projects', 'one', id] as const,
  settings: ['admin', 'projects', 'settings'] as const,
  cabinet: ['cabinet', 'projects'] as const,
  list: (tab: CabinetTab, page: number) => ['cabinet', 'projects', 'list', tab, page] as const,
  one: (id: number) => ['cabinet', 'projects', 'one', id] as const,
  options: ['cabinet', 'projects', 'options'] as const,
  queue: ['cabinet', 'projects', 'queue'] as const,
  contributions: (id: number, state: string) => ['cabinet', 'projects', 'contributions', id, state] as const,
  contribution: (id: number, cid: number) => ['cabinet', 'projects', 'contribution', id, cid] as const,
}

const retryUnless404 = (count: number, err: unknown) => !(err instanceof ApiError && err.status === 404) && count < 1

/** After a change: store the project where both views read it and refresh the lists. */
function changed(qc: QueryClient, p?: Project) {
  if (p) {
    qc.setQueryData(qkProjects.one(p.id), p)
    qc.setQueryData(qkProjects.adminOne(p.id), p)
  }
  void qc.invalidateQueries({ queryKey: qkProjects.admin })
  void qc.invalidateQueries({ queryKey: qkProjects.cabinet })
}

export const pageSize = 20

export function useAdminProjects(tab: AdminTab, page: number) {
  return useQuery({
    queryKey: qkProjects.adminList(tab, page),
    queryFn: () => api<Page<Project>>(`/admin/projects?tab=${tab}&page=${page}&pageSize=${pageSize}`),
    placeholderData: keepPreviousData,
  })
}

export function useAdminProject(id: number) {
  return useQuery({ queryKey: qkProjects.adminOne(id), queryFn: () => api<Project>(`/admin/projects/${id}`), retry: retryUnless404 })
}

export function useCreateProject() {
  const qc = useQueryClient()
  return useMutation<Project, ApiError, { title: string; summary: string }>({
    mutationFn: (body) => api<Project>('/admin/projects', json('POST', body)),
    onSuccess: (p) => changed(qc, p),
  })
}

export function useSetTeam(id: number) {
  const qc = useQueryClient()
  return useMutation<Project, ApiError, { userId: number; money: boolean; work: boolean; manage: boolean }[]>({
    mutationFn: (members) => api<Project>(`/admin/projects/${id}/team`, json('PUT', { members })),
    onSuccess: (p) => changed(qc, p),
  })
}

/** Publish, reopen (with a status) or delete (with a reason): the admin's own actions. */
export function useProjectAdminAction(id: number) {
  const qc = useQueryClient()
  return useMutation<Project | null, ApiError, { action: 'publish' } | { action: 'reopen'; status: ProjectStatus } | { action: 'delete'; reason: string }>({
    mutationFn: (a) => {
      const body = a.action === 'reopen' ? { status: a.status } : a.action === 'delete' ? { reason: a.reason } : undefined
      return api<Project | null>(`/admin/projects/${id}/${a.action}`, json('POST', body))
    },
    onSuccess: (p, a) => {
      if (a.action === 'delete') {
        qc.removeQueries({ queryKey: qkProjects.adminOne(id) })
        qc.removeQueries({ queryKey: qkProjects.one(id) })
        changed(qc)
      } else changed(qc, p ?? undefined)
    },
  })
}

export function useProjectSettings() {
  return useQuery({ queryKey: qkProjects.settings, queryFn: () => api<{ currency: string }>('/admin/projects/settings') })
}

export function useSaveProjectSettings() {
  const qc = useQueryClient()
  return useMutation<{ currency: string }, ApiError, { currency: string }>({
    mutationFn: (body) => api<{ currency: string }>('/admin/projects/settings', json('PUT', body)),
    onSuccess: (s) => {
      qc.setQueryData(qkProjects.settings, s)
      changed(qc)
    },
  })
}

export interface CabinetPage extends Page<Project> {
  /** The person manages at least one project (shows "My projects"). */
  managesAny: boolean
}

export function useProjects(tab: CabinetTab, page = 1) {
  return useQuery({
    queryKey: qkProjects.list(tab, page),
    queryFn: () => api<CabinetPage>(`/projects?tab=${tab}&page=${page}&pageSize=${pageSize}`),
    retry: retryUnless404,
    placeholderData: keepPreviousData,
  })
}

export function useProject(id: number) {
  return useQuery({ queryKey: qkProjects.one(id), queryFn: () => api<Project>(`/projects/${id}`), enabled: id > 0, retry: retryUnless404 })
}

export function useProjectOptions(enabled = true) {
  return useQuery({ queryKey: qkProjects.options, queryFn: () => api<ProjectOptions>('/projects/options'), enabled, staleTime: 60_000 })
}

export function useUpdateProject(id: number) {
  const qc = useQueryClient()
  return useMutation<Project, ApiError, ProjectInput>({
    mutationFn: (input) => api<Project>(`/projects/${id}`, json('PATCH', input)),
    onSuccess: (p) => changed(qc, p),
  })
}

export function useAddStage(id: number) {
  const qc = useQueryClient()
  return useMutation<Project, ApiError, StageInput>({
    mutationFn: (input) => api<Project>(`/projects/${id}/stages`, json('POST', input)),
    onSuccess: (p) => changed(qc, p),
  })
}

export function useUpdateStage(id: number) {
  const qc = useQueryClient()
  return useMutation<Project, ApiError, { stageId: number; input: StageInput }>({
    mutationFn: ({ stageId, input }) => api<Project>(`/projects/${id}/stages/${stageId}`, json('PATCH', input)),
    onSuccess: (p) => changed(qc, p),
  })
}

export function useDeleteStage(id: number) {
  const qc = useQueryClient()
  return useMutation<Project, ApiError, number>({
    mutationFn: (stageId) => api<Project>(`/projects/${id}/stages/${stageId}`, json('DELETE')),
    onSuccess: (p) => changed(qc, p),
  })
}

/** Uploads a cover image, or removes it with null. */
export function useSetCover(id: number) {
  const qc = useQueryClient()
  return useMutation<Project, ApiError, File | null>({
    mutationFn: (file) => {
      if (!file) return api<Project>(`/projects/${id}/cover`, json('DELETE'))
      const body = new FormData()
      body.set('file', file)
      return api<Project>(`/projects/${id}/cover`, { method: 'POST', body })
    },
    onSuccess: (p) => changed(qc, p),
  })
}

/** A resident's "I contributed"; answers with the project as they now see it. */
export function useContribute(id: number) {
  const qc = useQueryClient()
  return useMutation<Project, ApiError, ContributionInput>({
    mutationFn: (input) => api<Project>(`/projects/${id}/contribute`, json('POST', input)),
    onSuccess: (p) => changed(qc, p),
  })
}

export function useWithdraw(id: number) {
  const qc = useQueryClient()
  return useMutation<Project, ApiError, number>({
    mutationFn: (cid) => api<Project>(`/projects/${id}/contributions/${cid}/withdraw`, json('POST')),
    onSuccess: (p) => changed(qc, p),
  })
}

export type ContributionFilter = 'all' | 'pending' | 'confirmed' | 'rejected' | 'cancelled'

export function useContributions(id: number, state: ContributionFilter, enabled = true) {
  return useQuery({
    queryKey: qkProjects.contributions(id, state),
    queryFn: () => api<Page<Contribution>>(`/projects/${id}/contributions?pageSize=200${state === 'all' ? '' : `&state=${state}`}`),
    enabled,
    placeholderData: keepPreviousData,
  })
}

export function useContributionHistory(id: number, cid: number | null) {
  return useQuery({
    queryKey: qkProjects.contribution(id, cid ?? 0),
    queryFn: () => api<{ contribution: Contribution; history: ContributionEvent[] }>(`/projects/${id}/contributions/${cid}`),
    enabled: cid !== null,
  })
}

export function useQueue() {
  return useQuery({ queryKey: qkProjects.queue, queryFn: () => api<{ items: QueueItem[]; canConfirm: boolean }>('/projects/queue'), retry: retryUnless404 })
}

/** After a money change: refresh the project, its lists and the queue. */
function moneyChanged(qc: QueryClient, id: number) {
  void qc.invalidateQueries({ queryKey: qkProjects.one(id) })
  void qc.invalidateQueries({ queryKey: qkProjects.adminOne(id) })
  void qc.invalidateQueries({ queryKey: qkProjects.cabinet })
  void qc.invalidateQueries({ queryKey: qkProjects.admin })
}

/** The team records a contribution, confirmed at once. */
export function useRecordContribution(id: number) {
  const qc = useQueryClient()
  return useMutation<Contribution, ApiError, ContributionInput>({
    mutationFn: (input) => api<Contribution>(`/projects/${id}/contributions`, json('POST', input)),
    onSuccess: () => moneyChanged(qc, id),
  })
}

export function useEditContribution(id: number) {
  const qc = useQueryClient()
  return useMutation<Contribution, ApiError, { cid: number; input: ContributionInput }>({
    mutationFn: ({ cid, input }) => api<Contribution>(`/projects/${id}/contributions/${cid}`, json('PATCH', input)),
    onSuccess: () => moneyChanged(qc, id),
  })
}

export type Decision = { action: 'confirm' } | { action: 'reject'; reason: string } | { action: 'cancel'; reason: string }

/** Confirm, reject (with a reason) or cancel (with a reason) a contribution of project `id`. */
export function useDecide() {
  const qc = useQueryClient()
  return useMutation<Contribution, ApiError, { id: number; cid: number; decision: Decision }>({
    mutationFn: ({ id, cid, decision }) => api<Contribution>(`/projects/${id}/contributions/${cid}/${decision.action}`,
      json('POST', decision.action === 'confirm' ? undefined : { reason: decision.reason })),
    onSuccess: (_, { id }) => moneyChanged(qc, id),
  })
}

/** Any premise by number, for the team's record form. */
export function searchProjectPremises(q: string): Promise<PremiseHit[]> {
  return api<{ items: PremiseHit[] }>(`/projects/premises?q=${encodeURIComponent(q)}`).then((r) => r.items)
}
