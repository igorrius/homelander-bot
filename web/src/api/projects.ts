import { keepPreviousData, useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { createContext, useContext } from 'react'
import { api, ApiError } from './client'
import type { ReportFormat, ReportLevel } from './reports'
import type { RequestPlace } from './requests'
import type { CabinetPost, Page, PremiseHit, PremiseType } from './types'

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
/** A request done in a project, as its page lists it for the team. */
export interface LinkedRequest {
  id: number
  number: number
  title: string
  state: string
  process: string
  processVersion: number
  place: RequestPlace
  /** The stage it is linked to; null: the whole project. */
  stageId: number | null
  duplicates: number
}

export interface ProjectStage {
  id: number
  title: string
  status: ProjectStatus
  /** Minor units (kopecks); null: no target. */
  target?: number | null
  /** The target is the total of the stage's estimate, always. */
  targetFromEstimate?: boolean
  collectionOpen?: boolean
  suggest?: SuggestMode
  collected?: number
  otherSources?: OtherSource[]
  /** Premises that count and gave to this stage. */
  contributed?: number
  pending?: Pending
  spent?: number
  /** A Done stage's closing record (signed-in viewers only). */
  closing?: StageClosing
}

/** A receipt or a closing photo; url is the place's own authorised address. */
export interface ProjectFile {
  id: number
  name: string
  contentType: string
  size: number
  url: string
}

/** Who closed a stage, when, the note and the photos / acts (§7). */
export interface StageClosing {
  note: string
  closedBy: string
  closedAt: string | null
  files: ProjectFile[]
}

export type ExpenseState = 'live' | 'deleted'

/** An expense; who recorded and changed it only for the Money and Project team and admins. */
export interface Expense {
  id: number
  stageId: number
  what: string
  amount: number
  day: string
  state: ExpenseState
  reason: string
  files: ProjectFile[]
  createdBy?: string
  updatedBy?: string
  deletedBy?: string
  createdAt?: string
  updatedAt?: string
  deletedAt?: string | null
  /** The estimate line it pays for (for the team); absent: outside the estimate. */
  estimateLineId?: number
}

/** A line of the estimate (#460): qty in thousandths of the unit, money in minor units; spent by its expenses. */
export interface EstimateLine {
  id: number
  stageId: number
  what: string
  qty: number
  unit: string
  price: number
  sum: number
  spent: number
}

export interface Estimate {
  lines: EstimateLine[]
  /** Contractors' files: only for the Money and Project team and admins (full). */
  files: ProjectFile[]
  full: boolean
}

export interface EstimateEvent {
  at: string
  by: string
  action: 'created' | 'updated' | 'deleted'
  lineId: number
  stageId: number
  what: string
  qty: number
  unit: string
  price: number
}

export interface EstimateLineInput {
  stageId?: number
  what: string
  qty: number
  unit: string
  price: number
}

export interface ExpenseEvent {
  at: string
  by: string
  action: 'created' | 'updated' | 'deleted'
  reason: string
  stageId: number
  what: string
  amount: number
  day: string
  state: ExpenseState
  fileIds: number[]
  estimateLineId?: number
}

/** What the expense form sends: new files, and on an edit the files to remove and the reason. */
export interface ExpenseInput {
  stageId?: number
  what: string
  amount: number
  day: string
  /** 0: outside the estimate; absent: as it is. */
  estimateLineId?: number
  files: File[]
  removeFiles?: number[]
  reason?: string
}

/** The largest file and the counts (§7): PDF, JPEG, PNG or WebP. */
export const maxFileSize = 10 * 1024 * 1024
export const maxExpenseFiles = 5
export const maxClosingFiles = 10
export const fileAccept = 'application/pdf,image/jpeg,image/png,image/webp'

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
  /** Show the balance to residents, the site and the chats; takes effect only while balanceAllowed. */
  showBalance: boolean
  /** The module's settings allow projects to show their balance. */
  balanceAllowed: boolean
  sitePage: string
  polls: { id: number; question: string; state: string }[]
  stages: ProjectStage[]
  /** The parts of the project (§4.3): while the collection is off no money is anywhere in it. */
  collectionOn: boolean
  expensesOn: boolean
  /** The project keeps an estimate; showEstimate: residents see it. */
  estimateOn: boolean
  showEstimate: boolean
  /** The project's own collection while it has no stages and collects; null otherwise. */
  collection: { target: number | null; targetFromEstimate?: boolean; open: boolean; suggest: SuggestMode } | null
  /** The collection's totals; null while the collection is off. */
  totals: {
    target: number | null; collected: number; otherSources: number; others: OtherSource[]; contributed: number
    pending?: Pending
  } | null
  /** Premises that count for the collection; null while it is off. */
  counted: number | null
  /** Spent on expenses; null while they are off. */
  spent: number | null
  /** Collected − spent while both parts are on: for the Money and Project team and admins, and for everyone while
   * the project shows it (showBalance, allowed in the module's settings). */
  balance?: number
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
    /** Record, edit and delete expenses. */
    expenses: boolean
    /** See the expense lines and receipts. */
    seeExpenses: boolean
    /** Change the estimate's lines and files. */
    estimate: boolean
    /** See the estimate with plan and fact. */
    seeEstimate: boolean
    /** Download the CSVs. */
    export: boolean
    /** Post the status message to the chats (the Project tick and admins; published, not finished). */
    postStatus: boolean
    /** Write an update: a Feed post linked to the project (the Feed on). */
    postUpdate: boolean
  }
  myPerms: ProjectPerms
  /** Residents' requests done in this project (#459): everyone sees the count, only those who work requests the list. */
  requests?: { count: number; items?: LinkedRequest[] }
  /** The collection "I contributed" goes to; title '' for the project's own; null when none is open. */
  openCollection: { stageId: number; title: string; target: number | null; suggest: SuggestMode } | null
  mine: ProjectHome[]
  mySubmissions: MySubmission[]
  /** Premises that contributed: for the team, and for residents with Open collection. */
  contributors?: PremiseHit[]
  /** For the team: the equal suggestion and how many premises have no area in "by area" mode. */
  teamSuggest?: { perPremise: number | null; areaMissing: number }
  /** The levels and files of the project's report this person may get; null: none (a draft). */
  report: { levels: ReportLevel[]; formats: ReportFormat[]; post: boolean } | null
  /** Every stage not cancelled is Done but the project is not: suggest finishing it (the team and admins). */
  readyToFinish: boolean
  /** Announce to: the labels whose chats get the status message (for those who may change it). */
  labelIds: number[]
  /** The Feed is on: updates are written and shown. */
  feedOn: boolean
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
  showBalance?: boolean
  sitePage?: string
  pollIds?: number[]
  collection?: StageInput
  collectionOn?: boolean
  expensesOn?: boolean
  estimateOn?: boolean
  showEstimate?: boolean
  /** null clears it. */
  progressPercent?: number | null
  labelIds?: number[]
}

/** A stage's change; target 0 clears it. */
export interface StageInput {
  title?: string
  status?: ProjectStatus
  target?: number
  targetFromEstimate?: boolean
  collectionOpen?: boolean
  suggest?: SuggestMode
}

export interface ProjectOptions {
  houses: { id: number; name: string }[]
  entrances: { id: number; houseId: number; houseName: string; label: string }[]
  polls: { id: number; question: string; state: string }[]
  labels: { id: number; name: string }[]
  /** The Feed's default labels: an update's labels start with them. */
  feedLabelIds: number[]
}

export type CabinetTab = 'active' | 'finished' | 'mine'
export type AdminTab = 'drafts' | 'active' | 'finished'

/**
 * Where a project is managed: the team in the resident cabinet, admins in the admin panel (owner, 2026-12-03). The
 * shared management screens read it to pick the API (`/projects` or `/admin/projects`), the cache and the links.
 */
export type ProjectsPlace = 'cabinet' | 'admin'
export const ProjectsPlaceContext = createContext<ProjectsPlace>('cabinet')
export const useProjectsPlace = () => useContext(ProjectsPlaceContext)
const apiBase = (place: ProjectsPlace) => (place === 'admin' ? '/admin/projects' : '/projects')

/** The path of a project's report in a place, format, level and language. */
export const projectReportPath = (place: ProjectsPlace, id: number, format: ReportFormat, level: ReportLevel, lang: string) =>
  `${apiBase(place)}/${id}/report/${format}?level=${level}&lang=${lang}`

/** The file name a project's report downloads as. */
export const projectReportFile = (id: number, format: ReportFormat, level: ReportLevel) => `project-${id}-report-${level}.${format}`

/** Where a project's management opens in a place. */
export const manageLink = (place: ProjectsPlace, id: number) => (place === 'admin' ? `/admin/modules/projects/${id}` : `/my/projects/${id}/manage`)

const json = (method: string, body?: unknown): RequestInit => ({ method, body: body === undefined ? undefined : JSON.stringify(body) })

export const qkProjects = {
  admin: ['admin', 'projects'] as const,
  adminList: (tab: AdminTab, page: number) => ['admin', 'projects', 'list', tab, page] as const,
  adminOne: (id: number) => ['admin', 'projects', 'one', id] as const,
  settings: ['admin', 'projects', 'settings'] as const,
  cabinet: ['cabinet', 'projects'] as const,
  list: (tab: CabinetTab, page: number) => ['cabinet', 'projects', 'list', tab, page] as const,
  one: (id: number) => ['cabinet', 'projects', 'one', id] as const,
  /** The project as a place's API answers it: the two never share an entry, since the rights differ. */
  oneIn: (place: ProjectsPlace, id: number) => (place === 'admin' ? qkProjects.adminOne(id) : qkProjects.one(id)),
  options: (place: ProjectsPlace) => [place, 'projects', 'options'] as const,
  queue: (place: ProjectsPlace) => [place, 'projects', 'queue'] as const,
  contributions: (place: ProjectsPlace, id: number, state: string) => [place, 'projects', 'contributions', id, state] as const,
  contribution: (place: ProjectsPlace, id: number, cid: number) => [place, 'projects', 'contribution', id, cid] as const,
  expenses: (place: ProjectsPlace, id: number) => [place, 'projects', 'expenses', id] as const,
  expense: (place: ProjectsPlace, id: number, eid: number) => [place, 'projects', 'expense', id, eid] as const,
  estimate: (place: ProjectsPlace, id: number) => [place, 'projects', 'estimate', id] as const,
  estimateHistory: (place: ProjectsPlace, id: number) => [place, 'projects', 'estimate', id, 'history'] as const,
  status: (place: ProjectsPlace, id: number) => [place, 'projects', 'status', id] as const,
  updates: (place: ProjectsPlace, id: number) => [place, 'projects', 'updates', id] as const,
}

const retryUnless404 = (count: number, err: unknown) => !(err instanceof ApiError && err.status === 404) && count < 1

/** After a change: store the project as the place's API answered it, refresh the other place and the lists. */
function changed(qc: QueryClient, place: ProjectsPlace, p?: Project) {
  const own = p ? qkProjects.oneIn(place, p.id).join('/') : ''
  if (p) qc.setQueryData(qkProjects.oneIn(place, p.id), p)
  const rest = (q: { queryKey: readonly unknown[] }) => q.queryKey.join('/') !== own
  void qc.invalidateQueries({ queryKey: qkProjects.admin, predicate: rest })
  void qc.invalidateQueries({ queryKey: qkProjects.cabinet, predicate: rest })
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
    onSuccess: (p) => changed(qc, 'admin', p),
  })
}

export function useSetTeam(id: number) {
  const qc = useQueryClient()
  return useMutation<Project, ApiError, { userId: number; money: boolean; work: boolean; manage: boolean }[]>({
    mutationFn: (members) => api<Project>(`/admin/projects/${id}/team`, json('PUT', { members })),
    onSuccess: (p) => changed(qc, 'admin', p),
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
        changed(qc, 'admin')
      } else changed(qc, 'admin', p ?? undefined)
    },
  })
}

/** The projects module's settings. balanceAllowed: projects may show their balance to residents (off by default). */
export interface ProjectSettings {
  currency: string
  balanceAllowed: boolean
}

export function useProjectSettings() {
  return useQuery({ queryKey: qkProjects.settings, queryFn: () => api<ProjectSettings>('/admin/projects/settings') })
}

export function useSaveProjectSettings() {
  const qc = useQueryClient()
  return useMutation<ProjectSettings, ApiError, ProjectSettings>({
    mutationFn: (body) => api<ProjectSettings>('/admin/projects/settings', json('PUT', body)),
    onSuccess: (s) => {
      qc.setQueryData(qkProjects.settings, s)
      changed(qc, 'admin')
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
  const place = useProjectsPlace()
  return useQuery({ queryKey: qkProjects.options(place), queryFn: () => api<ProjectOptions>(`${apiBase(place)}/options`), enabled, staleTime: 60_000 })
}

export function useUpdateProject(id: number) {
  const qc = useQueryClient()
  const place = useProjectsPlace()
  return useMutation<Project, ApiError, ProjectInput>({
    mutationFn: (input) => api<Project>(`${apiBase(place)}/${id}`, json('PATCH', input)),
    onSuccess: (p) => changed(qc, place, p),
  })
}

export function useAddStage(id: number) {
  const qc = useQueryClient()
  const place = useProjectsPlace()
  return useMutation<Project, ApiError, StageInput>({
    mutationFn: (input) => api<Project>(`${apiBase(place)}/${id}/stages`, json('POST', input)),
    onSuccess: (p) => changed(qc, place, p),
  })
}

export function useUpdateStage(id: number) {
  const qc = useQueryClient()
  const place = useProjectsPlace()
  return useMutation<Project, ApiError, { stageId: number; input: StageInput }>({
    mutationFn: ({ stageId, input }) => api<Project>(`${apiBase(place)}/${id}/stages/${stageId}`, json('PATCH', input)),
    onSuccess: (p) => changed(qc, place, p),
  })
}

export function useDeleteStage(id: number) {
  const qc = useQueryClient()
  const place = useProjectsPlace()
  return useMutation<Project, ApiError, number>({
    mutationFn: (stageId) => api<Project>(`${apiBase(place)}/${id}/stages/${stageId}`, json('DELETE')),
    onSuccess: (p) => changed(qc, place, p),
  })
}

/** Uploads a cover image, or removes it with null. */
export function useSetCover(id: number) {
  const qc = useQueryClient()
  const place = useProjectsPlace()
  return useMutation<Project, ApiError, File | null>({
    mutationFn: (file) => {
      if (!file) return api<Project>(`${apiBase(place)}/${id}/cover`, json('DELETE'))
      const body = new FormData()
      body.set('file', file)
      return api<Project>(`${apiBase(place)}/${id}/cover`, { method: 'POST', body })
    },
    onSuccess: (p) => changed(qc, place, p),
  })
}

/** A resident's "I contributed"; answers with the project as they now see it. */
export function useContribute(id: number) {
  const qc = useQueryClient()
  return useMutation<Project, ApiError, ContributionInput>({
    mutationFn: (input) => api<Project>(`/projects/${id}/contribute`, json('POST', input)),
    onSuccess: (p) => changed(qc, 'cabinet', p),
  })
}

export function useWithdraw(id: number) {
  const qc = useQueryClient()
  return useMutation<Project, ApiError, number>({
    mutationFn: (cid) => api<Project>(`/projects/${id}/contributions/${cid}/withdraw`, json('POST')),
    onSuccess: (p) => changed(qc, 'cabinet', p),
  })
}

export type ContributionFilter = 'all' | 'pending' | 'confirmed' | 'rejected' | 'cancelled'

/** How many contributions one page of the list shows. */
export const contributionsPageSize = 50

export function useContributions(id: number, state: ContributionFilter, page = 1, enabled = true) {
  const place = useProjectsPlace()
  return useQuery({
    queryKey: [...qkProjects.contributions(place, id, state), page] as const,
    queryFn: () => api<Page<Contribution>>(`${apiBase(place)}/${id}/contributions?pageSize=${contributionsPageSize}&page=${page}${state === 'all' ? '' : `&state=${state}`}`),
    enabled,
    placeholderData: keepPreviousData,
  })
}

export function useContributionHistory(id: number, cid: number | null) {
  const place = useProjectsPlace()
  return useQuery({
    queryKey: qkProjects.contribution(place, id, cid ?? 0),
    queryFn: () => api<{ contribution: Contribution; history: ContributionEvent[] }>(`${apiBase(place)}/${id}/contributions/${cid}`),
    enabled: cid !== null,
  })
}

/**
 * The place's To confirm: in the cabinet the person's Money-tick projects, in the admin panel the projects without
 * an active Money member.
 */
export function useQueue() {
  const place = useProjectsPlace()
  return useQuery({
    queryKey: qkProjects.queue(place),
    queryFn: () => api<{ items: QueueItem[]; canConfirm: boolean }>(`${apiBase(place)}/queue`),
    retry: retryUnless404,
  })
}

/** After a money change: refresh the project in both places, its lists, contributions and the queues. */
function moneyChanged(qc: QueryClient) {
  void qc.invalidateQueries({ queryKey: qkProjects.cabinet })
  void qc.invalidateQueries({ queryKey: qkProjects.admin })
  // The admin menu's badge counts the admins' To confirm.
  void qc.invalidateQueries({ queryKey: ['admin', 'summary'] })
}

/** The team records a contribution, confirmed at once. */
export function useRecordContribution(id: number) {
  const qc = useQueryClient()
  const place = useProjectsPlace()
  return useMutation<Contribution, ApiError, ContributionInput>({
    mutationFn: (input) => api<Contribution>(`${apiBase(place)}/${id}/contributions`, json('POST', input)),
    onSuccess: () => moneyChanged(qc),
  })
}

export function useEditContribution(id: number) {
  const qc = useQueryClient()
  const place = useProjectsPlace()
  return useMutation<Contribution, ApiError, { cid: number; input: ContributionInput }>({
    mutationFn: ({ cid, input }) => api<Contribution>(`${apiBase(place)}/${id}/contributions/${cid}`, json('PATCH', input)),
    onSuccess: () => moneyChanged(qc),
  })
}

export type Decision = { action: 'confirm' } | { action: 'reject'; reason: string } | { action: 'cancel'; reason: string }

/** Confirm, reject (with a reason) or cancel (with a reason) a contribution of project `id`. */
export function useDecide() {
  const qc = useQueryClient()
  const place = useProjectsPlace()
  return useMutation<Contribution, ApiError, { id: number; cid: number; decision: Decision }>({
    mutationFn: ({ id, cid, decision }) => api<Contribution>(`${apiBase(place)}/${id}/contributions/${cid}/${decision.action}`,
      json('POST', decision.action === 'confirm' ? undefined : { reason: decision.reason })),
    onSuccess: () => moneyChanged(qc),
  })
}

/** Any premise by number, for the record form: one search per place. */
export const searchProjectPremises: Record<ProjectsPlace, (q: string) => Promise<PremiseHit[]>> = {
  cabinet: (q) => api<{ items: PremiseHit[] }>(`/projects/premises?q=${encodeURIComponent(q)}`).then((r) => r.items),
  admin: (q) => api<{ items: PremiseHit[] }>(`/admin/projects/premises?q=${encodeURIComponent(q)}`).then((r) => r.items),
}

export function useExpenses(id: number, enabled = true) {
  const place = useProjectsPlace()
  return useQuery({
    queryKey: qkProjects.expenses(place, id),
    queryFn: () => api<{ items: Expense[]; full: boolean }>(`${apiBase(place)}/${id}/expenses`),
    enabled,
    retry: retryUnless404,
  })
}

export function useExpenseHistory(id: number, eid: number | null) {
  const place = useProjectsPlace()
  return useQuery({
    queryKey: qkProjects.expense(place, id, eid ?? 0),
    queryFn: () => api<{ expense: Expense; history: ExpenseEvent[] }>(`${apiBase(place)}/${id}/expenses/${eid}`),
    enabled: eid !== null,
  })
}

function expenseForm(input: ExpenseInput): FormData {
  const body = new FormData()
  if (input.stageId) body.set('stageId', String(input.stageId))
  body.set('what', input.what)
  body.set('amount', String(input.amount))
  body.set('day', input.day)
  if (input.estimateLineId !== undefined) body.set('estimateLineId', String(input.estimateLineId))
  if (input.removeFiles?.length) body.set('removeFiles', input.removeFiles.join(','))
  if (input.reason !== undefined) body.set('reason', input.reason)
  for (const f of input.files) body.append('files', f)
  return body
}

/** Adds an expense (eid null) or corrects one (with a reason). */
export function useSaveExpense(id: number) {
  const qc = useQueryClient()
  const place = useProjectsPlace()
  return useMutation<Expense, ApiError, { eid: number | null; input: ExpenseInput }>({
    mutationFn: ({ eid, input }) => api<Expense>(eid === null ? `${apiBase(place)}/${id}/expenses` : `${apiBase(place)}/${id}/expenses/${eid}`,
      { method: eid === null ? 'POST' : 'PATCH', body: expenseForm(input) }),
    onSuccess: () => moneyChanged(qc),
  })
}

export function useDeleteExpense(id: number) {
  const qc = useQueryClient()
  const place = useProjectsPlace()
  return useMutation<Expense, ApiError, { eid: number; reason: string }>({
    mutationFn: ({ eid, reason }) => api<Expense>(`${apiBase(place)}/${id}/expenses/${eid}/delete`, json('POST', { reason })),
    onSuccess: () => moneyChanged(qc),
  })
}

export function useEstimate(id: number, enabled = true) {
  const place = useProjectsPlace()
  return useQuery({
    queryKey: qkProjects.estimate(place, id),
    queryFn: () => api<Estimate>(`${apiBase(place)}/${id}/estimate`),
    enabled,
    retry: retryUnless404,
  })
}

export function useEstimateHistory(id: number) {
  const place = useProjectsPlace()
  return useQuery({
    queryKey: qkProjects.estimateHistory(place, id),
    queryFn: () => api<{ items: EstimateEvent[] }>(`${apiBase(place)}/${id}/estimate/history`).then((r) => r.items),
  })
}

/** A change of the estimate; the answer is the whole estimate, and targets that follow it are read again. */
function useEstimateChange<T>(id: number, send: (base: string, v: T) => Promise<Estimate>) {
  const qc = useQueryClient()
  const place = useProjectsPlace()
  return useMutation<Estimate, ApiError, T>({
    mutationFn: (v) => send(`${apiBase(place)}/${id}/estimate`, v),
    onSuccess: (e) => {
      qc.setQueryData(qkProjects.estimate(place, id), e)
      moneyChanged(qc)
    },
  })
}

/** Adds a line (lid null) or changes one. */
export const useSaveEstimateLine = (id: number) => useEstimateChange<{ lid: number | null; input: EstimateLineInput }>(id, (base, { lid, input }) =>
  api<Estimate>(lid === null ? `${base}/lines` : `${base}/lines/${lid}`, json(lid === null ? 'POST' : 'PATCH', input)))

export const useDeleteEstimateLine = (id: number) => useEstimateChange<number>(id, (base, lid) => api<Estimate>(`${base}/lines/${lid}`, json('DELETE')))

export const useAddEstimateFiles = (id: number) => useEstimateChange<File[]>(id, (base, files) => {
  const body = new FormData()
  for (const f of files) body.append('files', f)
  return api<Estimate>(`${base}/files`, { method: 'POST', body })
})

/** The estimate as an Excel file in the interface language. */
export const estimateUrl = (place: ProjectsPlace, id: number, lang: string) =>
  `/api/v1${apiBase(place)}/${id}/estimate.xlsx?lang=${lang.startsWith('uk') ? 'uk' : 'en'}`

/** Sets a stage Done with its closing record, or changes a Done stage's note and adds photos. */
export function useCloseStage(id: number) {
  const qc = useQueryClient()
  const place = useProjectsPlace()
  return useMutation<Project, ApiError, { stageId: number; note: string; files: File[] }>({
    mutationFn: ({ stageId, note, files }) => {
      const body = new FormData()
      body.set('note', note)
      for (const f of files) body.append('files', f)
      return api<Project>(`${apiBase(place)}/${id}/stages/${stageId}/close`, { method: 'POST', body })
    },
    onSuccess: (p) => changed(qc, place, p),
  })
}

/** Deletes a closing photo or act, or a file of the estimate. */
export function useDeleteClosingFile(id: number) {
  const qc = useQueryClient()
  const place = useProjectsPlace()
  return useMutation<Project, ApiError, number>({
    mutationFn: (fid) => api<Project>(`${apiBase(place)}/${id}/files/${fid}/delete`, json('POST', { reason: '' })),
    onSuccess: (p) => changed(qc, place, p),
  })
}

/** The download address of a project's CSV in the interface language (§11). */
export const csvUrl = (place: ProjectsPlace, id: number, kind: 'contributions' | 'expenses', lang: string) =>
  `/api/v1${apiBase(place)}/${id}/${kind}.csv?lang=${lang.startsWith('uk') ? 'uk' : 'en'}`

/** The status message as it would be posted now (Telegram HTML: <b> and entities) and the current posting. */
export interface ProjectStatusInfo {
  text: string
  buttons: { text: string; url: string }[]
  posted: { at: string; by: string; pin: boolean; chats: number; final: boolean } | null
}

export function useProjectStatus(id: number, enabled = true) {
  const place = useProjectsPlace()
  return useQuery({ queryKey: qkProjects.status(place, id), queryFn: () => api<ProjectStatusInfo>(`${apiBase(place)}/${id}/status`), enabled })
}

export function usePostStatus(id: number) {
  const qc = useQueryClient()
  const place = useProjectsPlace()
  return useMutation<{ chats: number }, ApiError, { pin: boolean }>({
    mutationFn: (body) => api<{ chats: number }>(`${apiBase(place)}/${id}/status`, json('POST', body)),
    onSuccess: () => void qc.invalidateQueries({ queryKey: qkProjects.status(place, id) }),
  })
}

export function useProjectUpdates(id: number, enabled = true) {
  const place = useProjectsPlace()
  return useQuery({
    queryKey: qkProjects.updates(place, id),
    queryFn: () => api<{ items: CabinetPost[] }>(`${apiBase(place)}/${id}/updates`).then((r) => r.items),
    enabled,
  })
}

export interface UpdateInput {
  body: string
  labelIds: number[]
  important: boolean
}

export function usePostUpdate(id: number) {
  const qc = useQueryClient()
  const place = useProjectsPlace()
  return useMutation<CabinetPost, ApiError, UpdateInput>({
    mutationFn: (body) => api<CabinetPost>(`${apiBase(place)}/${id}/updates`, json('POST', body)),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: [place, 'projects', 'updates', id] })
      void qc.invalidateQueries({ queryKey: ['cabinet', 'feed'] })
      void qc.invalidateQueries({ queryKey: ['admin', 'feed'] })
    },
  })
}
