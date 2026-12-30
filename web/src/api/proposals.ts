import type { DocumentKind } from './documents'
import type { GuestPassTypeInput } from './guestPasses'
import { keepPreviousData, useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { qka } from './admin'
import { api, ApiError } from './client'
import type { NoticeKind, PremiseType, UserStatus, Visibility } from './types'

export type ProposalStatus = 'pending' | 'applied' | 'rejected' | 'superseded' | 'expired' | 'failed'

/** What a data proposal would do (kinds data.visibility and data.delete). */
export interface DataProposalPreview {
  key: string
  kind: 'value' | 'table'
  description: string
  owner?: string
  rows: number
  from?: Visibility
  to?: Visibility
}

/** The document a document.publish or document.delete proposal is about. */
export interface DocumentProposalPreview {
  documentId: number
  editionId: number
  title: string
  from: Visibility
  kind: DocumentKind
  fileName?: string
  size?: number
  url?: string
  /** It is public already and gets another file. */
  replaces?: boolean
}

/** What a stock.apply proposal would do: numbers as ranges ("470–607"). */
export interface StockApplyPreview {
  houseId: number
  house: string
  rules: number
  create: string[]
  update: string[]
  remove: string[]
  kept: string[]
  createCount: number
  updateCount: number
  removeCount: number
  keptCount: number
  newEntrances: number[]
  byType: Record<string, number>
  /** Entrance number ("0" = none) → its numbers as ranges. */
  byEntrance: Record<string, string[]>
}

/** What deleting a premise or an entrance would remove. */
export interface StockDeletePreview {
  houseId: number
  house: string
  premise?: string
  type?: string
  floor?: number
  entrance?: number
  name?: string
}

/** A questionnaire to publish, close or cancel, as it is now. */
export interface QuestionnaireProposalPreview {
  id: number
  title: string
  state: string
  audience: 'premise' | 'person' | 'labels'
  units: number
  submitted: number
  questions: number
  labels: number
  reason?: string
}

export interface ChatLeavePreview {
  chatId: number
  title: string
  kind: string
  state: string
}

export interface LabelDeletePreview {
  labelId: number
  name: string
  chats: number
  topics: number
  users: number
  usedByNotices: NoticeKind[]
}

/** The last sandbox test of a module draft. */
export interface ModuleTestSummary {
  hash: string
  at: string
  passed: boolean
  runs: { type: string; result: string; error?: string }[]
  /** What the module would have done, by host call. */
  actions?: Record<string, number>
}

/** What installing a module an agent built would do (kind module.install). */
export interface ModuleInstallPreview {
  code: string
  version: string
  previous?: string
  name: Record<string, string>
  description?: Record<string, string>
  events: string[]
  publishes: string[]
  webhooks: string[]
  own: string[]
  read: string[]
  http: string[]
  settings: string[]
  actions?: string[]
  /** "send" when the module may post to the chats an admin chooses. */
  messages: string[]
  /** Additional fields it reads or writes, "code (read)" / "code (write)". */
  fields?: string[]
  source: string
  lines: number
  test: ModuleTestSummary | null
  hash: string
  /** An update: what it may do that the installed version may not. */
  added?: ModulePermissions
  /** An update: its code change ("~" stands for unchanged lines left out). */
  diff?: ModuleDiffLine[]
  /** The permissions it declares for roles, each with how many roles hold it now (a reinstalled module's kept ones). */
  rolePermissions?: ModulePermissionPreview[]
  /** Ids of the request categories it may open and move requests in. */
  requests?: string[]
  /** What other modules may ask it to do. */
  methods?: string[]
  /** The methods of other modules it calls, "code.method". */
  calls?: string[]
  callsInfo?: ModuleCallsInfo
}

/** What to know about a module's calls before installing it. */
export interface ModuleCallsInfo {
  /** Calls no installed module answers now. */
  missing: string[]
  /** Calls of modules that may see something about people. */
  people: string[]
  /** It offers methods and may see something about people itself. */
  shares: boolean
  /** Calls of installed modules this version leaves without their method, "caller → code.method". */
  broken: string[]
}

/** A permission a module to install declares for roles; key is short. */
export interface ModulePermissionPreview {
  key: string
  name: Record<string, string>
  description?: Record<string, string>
  risk: boolean
  /** How many roles hold it now. */
  roles: number
}

/** What removing a module would do (kind module.remove). */
/** What saving a role would do (kind role.save): names before and after, permission keys added and removed, who it reaches. */
export interface RoleSavePreview {
  roleId: number
  name: string
  oldName: string
  description: string
  /** The stored description (missing in a preview made before it was added). */
  oldDescription?: string
  added: string[]
  removed: string[]
  /** The sensitive ones among the added. */
  risky: string[]
  holders: number
  invitations: number
}

/** What deleting a role would do (kind role.delete). */
export interface RoleDeletePreview {
  roleId: number
  name: string
  holders: number
  invitations: number
}

/** What saving a type of guest pass would do (kind guest_pass_type.save): the type before (null: a new one) and after, and its live passes. */
export interface GuestPassTypeSavePreview {
  old: (GuestPassTypeInput & { id: number }) | null
  new: GuestPassTypeInput & { id: number }
  active: number
}

/** The place that would lose its QR code (kind qr_point.remove) and its rings in the last 30 days. */
export interface QRPointRemovePreview {
  pointId: number
  title: string
  calls: number
}

/** What deleting a type of guest pass would do (kind guest_pass_type.delete): its live passes end. */
export interface GuestPassTypeDeletePreview {
  typeId: number
  name: string
  active: number
}

/** What giving a role to the person with a phone would do (kind role.assign); person is null when nobody has the phone. */
export interface RoleAssignPreview {
  roleId: number
  roleName: string
  permissions: string[]
  /** Masked. */
  phone: string
  /** When the role ends by itself; absent: never. */
  until?: string
  person: { id: number; name: string; status: UserStatus; premises: { houseId: number; number: string; type: PremiseType }[] } | null
}

export interface ModuleRemovePreview {
  code: string
  version: string
  name: Record<string, string>
  /** Keys of the data it leaves: hidden, deleted after graceDays unless kept. */
  data: string[]
  graceDays: number
}

export interface ModulePermissions {
  events: string[]
  own: string[]
  read: string[]
  publishes: string[]
  webhooks: string[]
  http: string[]
  settings: string[]
  messages: string[]
  /** Resident actions, "name (permission: key)". */
  actions?: string[]
  /** Additional fields, "code (read)" / "code (write)". */
  fields?: string[]
  /** Ids of the request categories it may open and move requests in. */
  requests?: string[]
  /** The module's own permissions for roles, "key" or "key (risk)". */
  rolePermissions?: string[]
  methods?: string[]
  calls?: string[]
}

export interface ModuleDiffLine {
  op: ' ' | '+' | '-' | '~'
  text?: string
  skipped?: number
}

/** A change an admin's AI agent asked for, waiting for an admin or decided. */
export interface Proposal {
  id: number
  kind: string
  target: string
  status: ProposalStatus
  /** One line written by the server, in the community's language. */
  summary: string
  /** The agent's reason. */
  note: string
  /** The agent's name. */
  agent: string
  /** The admin who connected the agent. */
  user: { id: number; name: string } | null
  createdAt: string
  decidedAt: string | null
  decidedBy: { id: number; name: string } | null
  comment: string
  preview: unknown
  /** Sent back on apply: the server applies only what the admin saw. */
  previewHash: string
  result: unknown
}

export const qkp = {
  all: ['admin', 'proposals'] as const,
  list: (status: string, page: number) => ['admin', 'proposals', 'list', status, page] as const,
  one: (id: number) => ['admin', 'proposals', id] as const,
}

const changed = (qc: QueryClient) => {
  void qc.invalidateQueries({ queryKey: qkp.all })
  void qc.invalidateQueries({ queryKey: qka.summary })
}

export const proposalPageSize = 25

export function useProposals(status: string, page: number) {
  const q = new URLSearchParams({ page: String(page), pageSize: String(proposalPageSize) })
  if (status) q.set('status', status)
  return useQuery({
    queryKey: qkp.list(status, page),
    queryFn: () => api<{ items: Proposal[]; total: number }>(`/admin/proposals?${q}`),
    placeholderData: keepPreviousData,
  })
}

export function useProposal(id: number) {
  return useQuery({ queryKey: qkp.one(id), queryFn: async () => (await api<{ proposal: Proposal }>(`/admin/proposals/${id}`)).proposal })
}

/** Applies a proposal as seen; a 409 proposal_changed means it now does something else: the page reloads it. */
export function useApplyProposal(id: number) {
  const qc = useQueryClient()
  return useMutation<Proposal, ApiError, string>({
    mutationFn: async (previewHash) =>
      (await api<{ proposal: Proposal }>(`/admin/proposals/${id}/apply`, { method: 'POST', body: JSON.stringify({ previewHash }) })).proposal,
    onSettled: () => changed(qc),
  })
}

export function useRejectProposal(id: number) {
  const qc = useQueryClient()
  return useMutation<Proposal, ApiError, string>({
    mutationFn: async (comment) =>
      (await api<{ proposal: Proposal }>(`/admin/proposals/${id}/reject`, { method: 'POST', body: JSON.stringify({ comment }) })).proposal,
    onSettled: () => changed(qc),
  })
}
