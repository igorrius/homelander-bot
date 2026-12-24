import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from './client'

/** Per-language text ({ uk: "…", en: "…" }). */
export type Texts = Record<string, string>

export interface RequestCategory {
  id: number
  name: string
  icon: string
  defaultUrgencyId: number | null
  residentsMayFile: boolean
  process: string
  /** The roles that work the category's requests (empty for residents). */
  teamRoleIds: number[]
  /** Who hands out its new requests: the dispatcher assigns, the team takes them itself, or both. */
  distribution: RequestDistribution
  /** A label its new requests are also posted to (a team's chat); it grants no rights. */
  notifyLabelId: number | null
  archived: boolean
}

export type RequestDistribution = 'dispatcher' | 'team' | 'both'

export interface RequestUrgency {
  id: number
  name: string
  /** One of the colours the setup offers (red, orange, yellow, blue, gray…). */
  color: string
  archived: boolean
}

export type RequestScope = 'premise' | 'entrance' | 'house' | 'community'

/** Where a request is: one premise, an entrance, a house or the whole community. */
export interface RequestPlace {
  scope: RequestScope
  houseId?: number
  houseName?: string
  entranceId?: number
  entranceNumber?: number
  entranceName?: string
  premiseId?: number
  premiseNumber?: string
  floor?: number
  text?: string
}

export interface ProcessNode {
  id: string
  kind?: 'start' | 'final' | 'normal' | ''
  name: Texts
  public_name?: Texts
  /** A dispatcher may move a request past this node's approvals by hand. */
  manual_skip?: boolean
  /** The step a request stands on while a project leads it (#459); one per process. */
  project?: boolean
  /** The clock of a deadline from filing to closing stands while a request is here. */
  pauses_deadline?: boolean
  x?: number
  y?: number
}

export type ProcessFieldType = 'assignee' | 'text' | 'textarea' | 'files' | 'number' | 'select' | 'checkbox' | 'date' | 'urgency'

export interface ProcessOption {
  value: string
  label: Texts
}

export interface ProcessField {
  key: string
  type: ProcessFieldType
  label?: Texts
  required?: boolean
  public?: boolean
  options?: ProcessOption[]
}

export type ConditionOp = 'eq' | 'ne' | 'in' | 'not_in' | 'gt' | 'lt' | 'set' | 'unset'

/** A test an edge needs to be offered: a field set on an earlier step, the urgency or the category. */
export interface ProcessCondition {
  field: string
  op: ConditionOp
  value?: string
  values?: string[]
}

/** The edge is a vote: count distinct people named by who approve it. */
export interface ProcessApprovals {
  who: string[]
  count: number
  allow_requester?: boolean
  reject_to?: string
}

export interface ProcessEdge {
  id: string
  from: string
  to: string
  who?: string[]
  require?: ProcessField[]
  label: Texts
  when?: ProcessCondition[]
  approvals?: ProcessApprovals
}

export interface Process {
  id?: string
  version?: number
  name?: Texts
  nodes: ProcessNode[]
  edges: ProcessEdge[]
}

/** One thing wrong with a graph, naming where. */
export interface ProcessProblem {
  node?: string
  edge?: string
  field?: string
  code: string
}

/** A process as its editors see it. */
export interface ProcessInfo {
  key: string
  name: Texts
  published: Process | null
  draft: Process | null
  versions: { version: number; publishedAt: string | null; publishedBy: number | null }[]
  categories: number[]
  open: { version: number; state: string; count: number }[]
  builtIn: boolean
  updatedAt: string | null
}

export interface PublishPreview {
  key: string
  version: number
  problems: ProcessProblem[]
  open: { version: number; state: string; count: number; missing: boolean }[]
}

/** A request in a list. */
export interface RequestItem {
  id: number
  number: number
  title: string
  categoryId: number
  urgencyId: number
  state: string
  process: string
  processVersion: number
  place: RequestPlace
  source: string
  authorUserId: number | null
  authorModule?: string
  onBehalfUserId: number | null
  callerName?: string
  callerPhone?: string
  assignees: number[]
  /** The viewer works it and sees its closed part. */
  team: boolean
  /** The viewer filed it, it was filed for them, or it is about their premise. */
  own: boolean
  createdAt: string
  updatedAt: string
  closedAt: string | null
  /** Merged into that request (its id; null to a viewer who can't open it, or not merged). */
  duplicateOf: number | null
  /** How many requests were merged into this one. */
  duplicates: number
  /** The project it is done in; null when it is in none. */
  project: RequestProject | null
  /** Its nearest deadline (team only); null: none. */
  due: RequestDue | null
}

/** When a request is due by one rule. */
export interface RequestDue {
  /** null while the clock stands (paused). */
  at: string | null
  paused: boolean
  overdue: boolean
  /** From filing to closing; otherwise the present step's limit. */
  whole: boolean
  /** The edge the deadline takes by itself, if it does. */
  autoEdge?: string
}

/**
 * The project a request is done in (#459): the project leads it. A resident gets the id and title only once the
 * project is published; a draft is "work is planned".
 */
export interface RequestProject {
  id?: number
  title?: string
  stageId?: number | null
  stageTitle?: string
  published: boolean
}

/** Another request by number; id, title and state only when the viewer may open it. */
export interface RequestRef {
  id?: number
  number: number
  title?: string
  state?: string
}

export interface RequestFile {
  id: number
  name: string
  fileName: string
  contentType: string
  size: number
}

export type EntryKind = 'comment' | 'transition' | 'assignment' | 'system' | 'follow' | 'field' | 'approval'

export interface RequestEntry {
  id: number
  kind: EntryKind
  /** false: the team's closed part. */
  public: boolean
  authorUserId: number | null
  authorModule?: string
  text: string
  data: Record<string, unknown> | null
  files: RequestFile[]
  createdAt: string
  erased: boolean
}

/** An edge the viewer may take now. */
export interface RequestEdge {
  id: string
  to: string
  label: Texts
  require: ProcessField[]
}

/** A step the request waits on until enough people approve it. */
export interface RequestVote {
  edge: string
  to: string
  label: Texts
  approved: number[]
  need: number
  canVote: boolean
  voted: boolean
}

export interface RequestView extends RequestItem {
  category: RequestCategory
  urgency: RequestUrgency
  /** People's names by id, as the viewer may see them. */
  names: Record<string, string>
  /** The phone of the person it was filed for; team only, masked without people.contacts. */
  onBehalfPhone?: string
  following: boolean
  followers: number
  entries: RequestEntry[]
  edges: RequestEdge[]
  /** The votes the request waits on (team only). */
  approvals: RequestVote[]
  /** Values its steps set, by field key (team only). */
  fields: Record<string, string>
  canMove: boolean
  canAssign: boolean
  canComment: boolean
  canFollow: boolean
  /** The viewer's team takes this category's requests and this one is still new: "Take it". */
  canTake: boolean
  /** A dispatcher may mark it a duplicate of another request, or undo that. */
  canMerge: boolean
  canUnmerge: boolean
  /** A dispatcher may move it into a project, or take it out. */
  canLinkProject: boolean
  /** Its deadlines, the nearest first (team only). */
  dues: RequestDue[]
  /** The request this one was merged into. */
  main: RequestRef | null
  /** The requests merged into this one (team only). */
  duplicateList: RequestRef[]
  processGraph: Process
}

export interface RequestCatalog {
  categories: RequestCategory[]
  urgencies: RequestUrgency[]
  /** Every published version of every process; find a request's with processOf. */
  processes: Process[]
  /** The person files or works as staff. */
  staff: boolean
  /** The person files for others (any place, a caller). */
  fileFor: boolean
  /** Where the person may file: their own places, or for staff every house and entrance. */
  places: RequestPlace[]
}

export interface RequestFilter {
  open?: boolean
  state?: string
  categoryId?: number
  urgencyId?: number
  assignee?: 'me'
  /** Only open requests past a deadline. */
  overdue?: boolean
  entranceId?: number
  q?: string
  limit?: number
  offset?: number
}

export interface NewRequestInput {
  categoryId: number
  urgencyId?: number
  title: string
  text: string
  scope: RequestScope
  premiseId?: number
  entranceId?: number
  houseId?: number
  placeText?: string
  fileIds: number[]
  onBehalfUserId?: number
  callerName?: string
  callerPhone?: string
}

export interface TransitionInput {
  edge: string
  assignees?: number[]
  texts?: Record<string, string>
  files?: Record<string, number[]>
  values?: Record<string, string>
  urgencyId?: number
}

export interface RequestSetup {
  categories: RequestCategory[]
  urgencies: RequestUrgency[]
  processes: ProcessInfo[]
  fieldTypes: ProcessFieldType[]
  conditionOps: ConditionOp[]
  deadlines: RequestDeadline[]
  workHours: RequestWorkHours
  /** Rules that open requests from modules' events, and what the installed modules publish. */
  rules: RequestRule[]
  topics: PublishedTopic[]
  icons: string[]
  colors: string[]
}

export interface PublishedTopic {
  topic: string
  module: string
  name: Record<string, string>
  /** The payload's fields and their types. */
  fields: Record<string, string>
}

export interface RuleCondition {
  field: string
  op: ConditionOp
  value?: string
  values?: string[]
}

/** Opens a request when a module publishes an event the conditions hold for. */
export interface RequestRule {
  id: number
  name: string
  enabled: boolean
  topic: string
  only: RuleCondition[]
  when: RuleCondition[]
  /** Minutes the condition must hold first. */
  hold: number
  key: string
  categoryId: number
  urgencyId?: number
  title: string
  text?: string
  /** A fixed place (id), the one an event's field holds (from), or the community. */
  place: { scope: RequestScope; id?: number; from?: string; text?: string }
  until?: RuleCondition[]
  untilText?: string
  untilEdge?: string
  firedAt?: string | null
  lastError?: string
}

export interface RuleTrial {
  only: boolean
  when: boolean
  until: boolean
  key: string
  title: string
  text: string
  placeFound: boolean
  untilText: string
}

export type DeadlineAction = 'remind' | 'dispatchers' | 'label' | 'urgency' | 'edge'

export interface RequestDeadlineStep {
  /** Minutes from the deadline; negative is before it. */
  after: number
  do: DeadlineAction
  labelId?: number
  urgencyId?: number
  edge?: string
  text?: string
}

/** A rule: how long a request may stand on a step, or (no process and state) take from filing to closing. */
export interface RequestDeadline {
  id: number
  categoryId: number | null
  urgencyId: number | null
  process: string
  state: string
  /** Minutes. */
  limit: number
  workHours: boolean
  steps: RequestDeadlineStep[]
  enabled: boolean
}

export interface RequestWorkHours {
  /** Monday to Sunday; null: a day off. */
  days: ({ from: string; to: string } | null)[]
  /** Dates nobody works, YYYY-MM-DD. */
  daysOff: string[]
}

export interface RequestStats {
  open: number
  closed: number
  byState: Record<string, number>
  byCategory: Record<string, number>
  byUrgency: Record<string, number>
  medianCloseHours: number
  /** Open requests past a deadline. */
  overdue: number
}

export const qkr = {
  all: ['requests'] as const,
  catalog: ['requests', 'catalog'] as const,
  mine: (f: RequestFilter) => ['requests', 'mine', f] as const,
  board: (f: RequestFilter) => ['requests', 'board', f] as const,
  one: (id: number) => ['requests', 'one', id] as const,
  setup: ['requests', 'setup'] as const,
  assignable: (categoryId: number) => ['requests', 'assignable', categoryId] as const,
}

const json = (method: string, v?: unknown): RequestInit => ({ method, body: v === undefined ? undefined : JSON.stringify(v) })

function queryString(f: RequestFilter): string {
  const p = new URLSearchParams()
  for (const [k, v] of Object.entries(f)) if (v !== undefined && v !== '' && v !== null) p.set(k, String(v))
  const s = p.toString()
  return s ? `?${s}` : ''
}

/** Where a request's file is served (inline; download=1 saves it). */
export function requestFileUrl(requestId: number, f: RequestFile, download = false): string {
  return `/api/v1/me/requests/${requestId}/files/${encodeURIComponent(f.fileName)}${download ? '?download=1' : ''}`
}

export function useRequestCatalog(enabled = true) {
  return useQuery({ queryKey: qkr.catalog, queryFn: () => api<RequestCatalog>('/me/requests/catalog'), enabled, staleTime: 60_000 })
}

export function useMyRequests(f: RequestFilter) {
  return useQuery({
    queryKey: qkr.mine(f), placeholderData: keepPreviousData,
    queryFn: () => api<{ items: RequestItem[]; total: number }>(`/me/requests${queryString(f)}`),
  })
}

export function useBoardRequests(f: RequestFilter, enabled = true) {
  return useQuery({
    queryKey: qkr.board(f), placeholderData: keepPreviousData, enabled,
    queryFn: () => api<{ items: RequestItem[]; total: number }>(`/admin/requests${queryString(f)}`),
  })
}

export function useRequest(id: number) {
  return useQuery({ queryKey: qkr.one(id), queryFn: () => api<RequestView>(`/me/requests/${id}`), enabled: id > 0 })
}

function useChanged() {
  const qc = useQueryClient()
  return (v?: RequestView) => {
    if (v) qc.setQueryData(qkr.one(v.id), v)
    void qc.invalidateQueries({ queryKey: qkr.all })
  }
}

/** Files a request: from the cabinet, or (staff) from the panel's intake for anyone. */
export function useFileRequest(staff: boolean) {
  const changed = useChanged()
  return useMutation<{ id: number; number: number }, ApiError, NewRequestInput>({
    mutationFn: (v) => api(staff ? '/admin/requests' : '/me/requests', json('POST', v)),
    onSuccess: () => changed(),
  })
}

/** Uploads one file for a request, comment or step; its id then goes with them. */
export function uploadRequestFile(file: File): Promise<RequestFile> {
  const body = new FormData()
  body.set('file', file)
  return api<RequestFile>('/me/requests/files', { method: 'POST', body })
}

export function useComment(id: number) {
  const changed = useChanged()
  return useMutation<RequestEntry, ApiError, { text: string; public: boolean; fileIds: number[] }>({
    mutationFn: (v) => api(`/me/requests/${id}/comments`, json('POST', v)),
    onSuccess: () => changed(),
  })
}

export function useTransition(id: number) {
  const changed = useChanged()
  return useMutation<RequestView, ApiError, TransitionInput>({
    mutationFn: (v) => api(`/me/requests/${id}/transitions`, json('POST', v)),
    onSuccess: changed,
  })
}

export function useTake(id: number) {
  const changed = useChanged()
  return useMutation<RequestView, ApiError, void>({
    mutationFn: () => api<RequestView>(`/me/requests/${id}/take`, json('POST', {})),
    // Someone else was first (409): reload, so the page shows who has it.
    onSettled: () => changed(),
  })
}

export function useFollow(id: number) {
  const changed = useChanged()
  return useMutation<null, ApiError, boolean>({
    mutationFn: (on) => api(`/me/requests/${id}/follow`, json(on ? 'PUT' : 'DELETE')),
    onSuccess: () => changed(),
  })
}

export function useMove(id: number) {
  const changed = useChanged()
  return useMutation<RequestView, ApiError, { to: string; text: string; public: boolean }>({
    mutationFn: (v) => api(`/admin/requests/${id}/move`, json('POST', v)),
    onSuccess: changed,
  })
}

export function useMerge(id: number) {
  const changed = useChanged()
  return useMutation<RequestView, ApiError, number>({
    mutationFn: (main) => api<RequestView>(`/admin/requests/${id}/merge`, json('PUT', { main })), onSuccess: changed,
  })
}

export function useUnmerge(id: number) {
  const changed = useChanged()
  return useMutation<RequestView, ApiError>({
    mutationFn: () => api<RequestView>(`/admin/requests/${id}/merge`, json('DELETE')), onSuccess: changed,
  })
}

export function useAssign(id: number) {
  const changed = useChanged()
  return useMutation<RequestView, ApiError, number[]>({
    mutationFn: (assignees) => api(`/admin/requests/${id}/assignees`, json('PUT', { assignees })),
    onSuccess: changed,
  })
}

export function usePublishEntry(id: number) {
  const changed = useChanged()
  return useMutation<null, ApiError, number>({
    mutationFn: (entry) => api(`/admin/requests/${id}/entries/${entry}/publish`, json('POST')),
    onSuccess: () => changed(),
  })
}

export function useAssignable(categoryId: number, enabled = true) {
  return useQuery({
    queryKey: qkr.assignable(categoryId), enabled: enabled && categoryId > 0,
    queryFn: () => api<{ id: number; name: string }[]>(`/admin/requests/assignable?categoryId=${categoryId}`),
  })
}

/** A premise's resident as the intake form lists them: the phone is masked (•) without people.contacts. */
export interface PremisePerson { id: number; name: string; phone: string; status: string }

export function usePremisePeople(premiseId: number | null) {
  return useQuery({
    queryKey: ['requests', 'premise-people', premiseId], enabled: !!premiseId,
    queryFn: () => api<PremisePerson[]>(`/admin/requests/premise-people?premiseId=${premiseId}`),
  })
}

export function useRequestStats(enabled = true) {
  return useQuery({ queryKey: ['requests', 'stats'], enabled, queryFn: () => api<RequestStats>('/admin/requests/stats') })
}

export function useRequestSetup(enabled = true) {
  return useQuery({ queryKey: qkr.setup, enabled, queryFn: () => api<RequestSetup>('/admin/request-setup') })
}

export type CategoryInput = Omit<RequestCategory, 'id' | 'process'> & { id?: number; process?: string }
export type UrgencyInput = Omit<RequestUrgency, 'id'> & { id?: number }

export function useSaveCategory() {
  const qc = useQueryClient()
  return useMutation<RequestCategory, ApiError, CategoryInput>({
    mutationFn: ({ id, ...v }) => api(id ? `/admin/request-setup/categories/${id}` : '/admin/request-setup/categories', json(id ? 'PUT' : 'POST', v)),
    onSuccess: () => void qc.invalidateQueries({ queryKey: qkr.all }),
  })
}

export function useSaveUrgency() {
  const qc = useQueryClient()
  return useMutation<RequestUrgency, ApiError, UrgencyInput>({
    mutationFn: ({ id, ...v }) => api(id ? `/admin/request-setup/urgencies/${id}` : '/admin/request-setup/urgencies', json(id ? 'PUT' : 'POST', v)),
    onSuccess: () => void qc.invalidateQueries({ queryKey: qkr.all }),
  })
}

export type DeadlineInput = Omit<RequestDeadline, 'id'> & { id?: number }

export function useSaveDeadline() {
  const qc = useQueryClient()
  return useMutation<RequestDeadline, ApiError, DeadlineInput>({
    mutationFn: ({ id, ...v }) => api(id ? `/admin/request-setup/deadlines/${id}` : '/admin/request-setup/deadlines', json(id ? 'PUT' : 'POST', v)),
    onSuccess: () => void qc.invalidateQueries({ queryKey: qkr.all }),
  })
}

export function useDeleteDeadline() {
  const qc = useQueryClient()
  return useMutation<null, ApiError, number>({
    mutationFn: (id) => api(`/admin/request-setup/deadlines/${id}`, json('DELETE')),
    onSuccess: () => void qc.invalidateQueries({ queryKey: qkr.all }),
  })
}

export type RuleInput = Omit<RequestRule, 'id' | 'firedAt' | 'lastError'> & { id?: number }

/** The rule without what the server keeps about it. */
function ruleBody(r: RuleInput & Partial<RequestRule>): Partial<RequestRule> {
  const v: Partial<RequestRule> = { ...r }
  delete v.id
  delete v.firedAt
  delete v.lastError
  return v
}

export function useSaveRule() {
  const qc = useQueryClient()
  return useMutation<RequestRule, ApiError, RuleInput>({
    mutationFn: (v) => api(v.id ? `/admin/request-setup/rules/${v.id}` : '/admin/request-setup/rules', json(v.id ? 'PUT' : 'POST', ruleBody(v))),
    onSuccess: () => void qc.invalidateQueries({ queryKey: qkr.all }),
  })
}

export function useDeleteRule() {
  const qc = useQueryClient()
  return useMutation<null, ApiError, number>({
    mutationFn: (id) => api(`/admin/request-setup/rules/${id}`, json('DELETE')),
    onSuccess: () => void qc.invalidateQueries({ queryKey: qkr.all }),
  })
}

/** What a rule, saved or not, would make of an event. */
export function useTryRule() {
  return useMutation<RuleTrial, ApiError, { rule: RuleInput; payload: unknown }>({
    mutationFn: ({ rule, payload }) => api('/admin/request-setup/rules/try', json('POST', { rule: ruleBody(rule), payload })),
  })
}

export function useSaveWorkHours() {
  const qc = useQueryClient()
  return useMutation<RequestWorkHours, ApiError, RequestWorkHours>({
    mutationFn: (v) => api('/admin/request-setup/work-hours', json('PUT', v)),
    onSuccess: () => void qc.invalidateQueries({ queryKey: qkr.all }),
  })
}

export function useVote(id: number) {
  const changed = useChanged()
  return useMutation<RequestView, ApiError, { edge: string; approve: boolean; text: string }>({
    mutationFn: (v) => api(`/me/requests/${id}/votes`, json('POST', v)),
    onSuccess: changed,
  })
}

// ---- processes (requests.manage) ----

const procURL = (key?: string) => `/admin/request-setup/processes${key ? `/${encodeURIComponent(key)}` : ''}`

export function useProcess(key: string) {
  return useQuery({ queryKey: ['requests', 'process', key], queryFn: () => api<ProcessInfo>(procURL(key)), enabled: !!key })
}

/** Saves a draft (creating the process when key is empty); the answer lists the draft's problems. */
export function useSaveProcess() {
  const qc = useQueryClient()
  return useMutation<{ process: ProcessInfo; problems: ProcessProblem[] }, ApiError, { key?: string; name?: Texts; graph: Process }>({
    mutationFn: ({ key, ...v }) => api(procURL(key), json(key ? 'PUT' : 'POST', v)),
    onSuccess: (r) => { qc.setQueryData(['requests', 'process', r.process.key], r.process); void qc.invalidateQueries({ queryKey: qkr.setup }) },
  })
}

export function useValidateProcess() {
  return useMutation<{ problems: ProcessProblem[] }, ApiError, Process>({
    mutationFn: (graph) => api(`${procURL()}/validate`, json('POST', { graph })),
  })
}

export function usePublishPreview(key: string, enabled: boolean) {
  return useQuery({ queryKey: ['requests', 'process', key, 'preview'], enabled, gcTime: 0,
    queryFn: () => api<PublishPreview>(`${procURL(key)}/publish`) })
}

export function usePublishProcess(key: string) {
  const qc = useQueryClient()
  return useMutation<ProcessInfo, ApiError, { migrate: boolean; mapping: Record<string, string> }>({
    mutationFn: (v) => api(`${procURL(key)}/publish`, json('POST', v)),
    onSuccess: (p) => { qc.setQueryData(['requests', 'process', key], p); void qc.invalidateQueries({ queryKey: qkr.all }) },
  })
}

export function useDiscardDraft(key: string) {
  const qc = useQueryClient()
  return useMutation<null, ApiError, void>({
    mutationFn: () => api(`${procURL(key)}/draft`, json('DELETE')),
    onSuccess: () => void qc.invalidateQueries({ queryKey: qkr.all }),
  })
}

export function useDraftFromVersion(key: string) {
  const qc = useQueryClient()
  return useMutation<ProcessInfo, ApiError, number>({
    mutationFn: (v) => api(`${procURL(key)}/draft-from/${v}`, json('POST', {})),
    onSuccess: (p) => { qc.setQueryData(['requests', 'process', key], p); void qc.invalidateQueries({ queryKey: qkr.setup }) },
  })
}

export function useDeleteProcess() {
  const qc = useQueryClient()
  return useMutation<null, ApiError, string>({
    mutationFn: (key) => api(procURL(key), json('DELETE')),
    onSuccess: () => void qc.invalidateQueries({ queryKey: qkr.all }),
  })
}
