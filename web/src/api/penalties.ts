import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from './client'
import type { AuditEntry, PremiseType } from './types'

export type PenaltyKind = 'warning' | 'mute' | 'no_media' | 'kick' | 'ban' | 'delete'
export type PenaltyState = 'pending' | 'active' | 'expired' | 'lifted' | 'lifted_in_telegram' | 'replaced' | 'failed' | 'cancelled' | 'done'

/** The messenger account a penalty is on; userId when it is linked to a registered user. */
export interface PenaltyPerson {
  messenger: string
  externalId: string
  name: string
  username: string
  userId: number | null
}

/** A penalty in one chat, with its own state. */
export interface PenaltyChat {
  id: number
  chatId: number
  title: string
  state: PenaltyState
  endsAt: string | null
  liftedAt: string | null
  liftedBy: { id: number; name: string } | null
  liftReason: string
  /** The last error Telegram gave for this chat. */
  error?: string
}

/** One cited item of the rules, as it reads in the cited edition. */
export interface CitedItem {
  anchor: string
  text: string
  url: string
}

/** The chat-rules items a penalty cites, resolved against the cited edition. */
export interface PenaltyRule {
  pageId: number
  edition: number
  anchor: string
  /** The item's text in that edition. */
  text: string
  /** The rules page's title. */
  title: string
  /** Opens that edition at the item. */
  url: string
  /** The cited edition is the page's live one. */
  isCurrent: boolean
  /** The page is unpublished or deleted; the link still opens the edition. */
  pageGone: boolean
  /** Every cited item, in page order; anchor and text above sum them up. */
  items?: CitedItem[]
}

export interface Penalty {
  id: number
  kind: PenaltyKind
  /** Active while any chat is; else the last chat's state. */
  state: PenaltyState
  person: PenaltyPerson
  chats: PenaltyChat[]
  startsAt: string
  endsAt: string | null
  note: string
  issuedBy: { id: number; name: string } | null
  issuedVia: 'telegram' | 'panel'
  createdAt: string
  rule: PenaltyRule | null
  /** A /ban from the chat waits for the admin's answer until then. */
  confirmBy: string | null
  /** An appeal against it was accepted then: it no longer counts. */
  annulledAt: string | null
}

export type AppealState = 'open' | 'accepted' | 'rejected'

/** The punished person's appeal, as admins see it. */
export interface PenaltyAppeal {
  id: number
  via: 'telegram' | 'cabinet'
  state: AppealState
  text: string
  answer: string
  createdAt: string
  decidedAt: string | null
  decidedBy: { id: number; name: string } | null
  /** How the decision reached the person: '' before a decision. */
  delivery: '' | 'pending' | 'sent' | 'failed'
}

export interface AppealRow {
  appeal: PenaltyAppeal
  penalty: Penalty
}

/** A copy of the punished message, admins only. */
export interface Evidence {
  kind: string
  text: string
  at: string
  chatId: number
  messageId: string
}

export interface PenaltyDetail extends Penalty {
  evidence: Evidence | null
  /** The private notice to the person: '' when none is sent. */
  notice: '' | 'pending' | 'sent' | 'failed'
  /** No notice was queued: notices were off when it was given. */
  noticeOff: boolean
  audit: AuditEntry[]
  /** The person's appeal; null when none. */
  appeal: PenaltyAppeal | null
}

export interface PenaltyPersonPage {
  person: PenaltyPerson & { chats: { chatId: number; title: string; lastSeenAt: string }[] }
  items: Penalty[]
  total: number
}

/** Someone an admin can pick when issuing: a registered user or a member seen in a chat. */
export interface PersonHit {
  messenger: string
  externalId: string
  name: string
  username: string
  userId: number | null
  /** The user's first premise: its house and number; '' for people who are not registered. */
  house: string
  premise: string
  premiseType: PremiseType | ''
  /** Chats the person was seen writing in. */
  chatIds: number[]
}

/** A chat offered when issuing, and why it cannot take the penalty. */
export interface PersonChat {
  chatId: number
  title: string
  kind: string
  seen: boolean
  disabledReason: '' | 'chat_admin' | 'needs_supergroup' | 'no_restrict'
}

/** A rules page the chosen chats use, with the items that can be cited. */
export interface RulePage {
  pageId: number
  edition: number
  title: string
  chatIds: number[]
  items: { anchor: string; text: string; level: number; kind: string }[]
}

export interface PenaltySettings {
  notifyPerson: boolean
  quickDurations: string[]
  /** Who hears about new appeals: every admin privately, or the places with the chosen labels. */
  appealsTo: 'admins' | 'labels'
  appealLabelIds: number[]
}

/** A penalty as the panel gives it. duration: '1d', 'forever' or '' (not timed). */
export interface IssueInput {
  kind: Exclude<PenaltyKind, 'delete'>
  messenger: string
  externalId: string
  name: string
  username: string
  chatIds: number[]
  duration: string
  rule: { pageId: number; edition: number; anchors: string[] } | null
  note: string
  purgeHours: number
}

/** What issuing would send the person (null when notices are off) and their last 30 days. */
export interface PenaltyPreview {
  notice: string | null
  recent: { warnings: number; mutes: number }
}

/** Penalties per page in the panel lists. */
export const penaltyPageSize = 50
const pageQuery = (page: number) => `limit=${penaltyPageSize}&offset=${(page - 1) * penaltyPageSize}`

const qk = {
  all: ['admin', 'penalties'] as const,
  list: (active: boolean, page: number) => ['admin', 'penalties', 'list', active, page] as const,
  one: (id: number) => ['admin', 'penalties', 'one', id] as const,
  person: (m: string, ext: string, page: number) => ['admin', 'penalties', 'person', m, ext, page] as const,
  user: (id: number, page: number) => ['admin', 'penalties', 'user', id, page] as const,
  people: (q: string) => ['admin', 'penalties', 'people', q] as const,
  personChats: (m: string, ext: string, kind: string) => ['admin', 'penalties', 'personChats', m, ext, kind] as const,
  rules: (chatIds: number[]) => ['admin', 'penalties', 'rules', ...chatIds] as const,
  preview: (input: IssueInput) => ['admin', 'penalties', 'preview', input] as const,
  settings: ['admin', 'penalties', 'settings'] as const,
  appeals: (page: number) => ['admin', 'penalties', 'appeals', page] as const,
  appealCount: ['admin', 'penalties', 'appeals', 'count'] as const,
}

const json = (method: string, body: unknown): RequestInit => ({ method, body: JSON.stringify(body) })

const noRetry404 = (count: number, err: unknown) => !(err instanceof ApiError && err.status === 404) && count < 1

/** One page (from 1) of penalties, newest first: active ones, or all of them. */
export function usePenalties(active: boolean, page = 1) {
  return useQuery({
    queryKey: qk.list(active, page),
    queryFn: () => api<{ items: Penalty[]; total: number }>(`/admin/penalties?${pageQuery(page)}${active ? '&active=1' : ''}`),
    placeholderData: keepPreviousData,
    retry: noRetry404,
  })
}

export function usePenalty(id: number) {
  return useQuery({ queryKey: qk.one(id), queryFn: () => api<PenaltyDetail>(`/admin/penalties/${id}`), retry: noRetry404 })
}

const personPath = (m: string, ext: string) => `/admin/penalties/people/${encodeURIComponent(m)}/${encodeURIComponent(ext)}`

export function usePenaltyPerson(messenger: string, externalId: string, page = 1) {
  return useQuery({
    queryKey: qk.person(messenger, externalId, page),
    queryFn: () => api<PenaltyPersonPage>(`${personPath(messenger, externalId)}?${pageQuery(page)}`),
    placeholderData: keepPreviousData,
    retry: noRetry404,
  })
}

/** A user's penalties; only asked while the module is on. */
export function useUserPenalties(userId: number, enabled: boolean, page = 1) {
  return useQuery({
    queryKey: qk.user(userId, page),
    queryFn: () => api<{ items: Penalty[]; total: number }>(`/admin/users/${userId}/penalties?${pageQuery(page)}`),
    placeholderData: keepPreviousData,
    enabled,
    retry: noRetry404,
  })
}

/** People matching a search, once it has two letters. */
export function usePeopleSearch(q: string) {
  const query = q.trim()
  return useQuery({
    queryKey: qk.people(query),
    queryFn: () => api<{ items: PersonHit[] }>(`/admin/penalties/people?q=${encodeURIComponent(query)}`),
    enabled: query.length >= 2,
    placeholderData: keepPreviousData,
  })
}

/** The chats a person can be punished in for a kind; asks Telegram who is a chat admin. */
export function usePersonChats(messenger: string, externalId: string, kind: string) {
  return useQuery({
    queryKey: qk.personChats(messenger, externalId, kind),
    queryFn: () => api<{ items: PersonChat[] }>(`${personPath(messenger, externalId)}/chats?kind=${encodeURIComponent(kind)}`),
    enabled: externalId !== '',
    // Keep the list while only the kind changes; another person's chats must never show.
    placeholderData: (prev, prevQuery) => (prevQuery?.queryKey[4] === messenger && prevQuery.queryKey[5] === externalId ? prev : undefined),
  })
}

/** The rules pages of the chosen chats with their citable items. */
export function useRulePages(chatIds: number[]) {
  return useQuery({
    queryKey: qk.rules(chatIds),
    queryFn: () => api<{ pages: RulePage[] }>(`/admin/penalties/rules?${chatIds.map((id) => `chatId=${id}`).join('&')}`),
    // With no chats the server offers the default rules page; keep the list while the chats change.
    placeholderData: (prev) => prev,
  })
}

/** What the person would receive; pass null while there is nothing to preview. */
export function usePenaltyPreview(input: IssueInput | null) {
  return useQuery({
    queryKey: input ? qk.preview(input) : ['admin', 'penalties', 'preview', null],
    queryFn: () => api<PenaltyPreview>('/admin/penalties/preview', json('POST', input)),
    enabled: input !== null,
    placeholderData: keepPreviousData,
  })
}

export function useIssuePenalty() {
  const qc = useQueryClient()
  return useMutation<Penalty, ApiError, IssueInput>({
    mutationFn: (input) => api<Penalty>('/admin/penalties', json('POST', input)),
    onSuccess: () => void qc.invalidateQueries({ queryKey: qk.all }),
  })
}

/** Gives an active penalty a new end, counted from now ('forever' allowed). */
export function useChangePenaltyEnd() {
  const qc = useQueryClient()
  return useMutation<Penalty, ApiError, { id: number; duration: string; reason: string }>({
    mutationFn: ({ id, ...body }) => api<Penalty>(`/admin/penalties/${id}/end`, json('POST', body)),
    onSuccess: () => void qc.invalidateQueries({ queryKey: qk.all }),
  })
}

export function usePenaltySettings() {
  return useQuery({ queryKey: qk.settings, queryFn: () => api<PenaltySettings>('/admin/penalties/settings'), retry: noRetry404 })
}

export function useSavePenaltySettings() {
  const qc = useQueryClient()
  return useMutation<PenaltySettings, ApiError, PenaltySettings>({
    mutationFn: (body) => api<PenaltySettings>('/admin/penalties/settings', json('PUT', body)),
    onSuccess: (data) => qc.setQueryData(qk.settings, data),
  })
}

/** Lifts a penalty in one chat, or everywhere it is active. */
export function useLiftPenalty() {
  const qc = useQueryClient()
  return useMutation<void, ApiError, { id: number; chatId?: number }>({
    mutationFn: ({ id, chatId }) => api<void>(`/admin/penalties/${id}/lift`, { method: 'POST', body: JSON.stringify(chatId ? { chatId } : {}) }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: qk.all }),
  })
}

/** One page (from 1) of appeals, open ones first, with how many are open. */
export function useAppeals(page = 1) {
  return useQuery({
    queryKey: qk.appeals(page),
    queryFn: () => api<{ items: AppealRow[]; total: number; open: number }>(`/admin/penalties/appeals?${pageQuery(page)}`),
    placeholderData: keepPreviousData,
    retry: noRetry404,
  })
}

/** Accepts (answer optional) or rejects (answer required) a penalty's open appeal. */
export function useDecideAppeal() {
  const qc = useQueryClient()
  return useMutation<PenaltyAppeal, ApiError, { id: number; accept: boolean; answer: string }>({
    mutationFn: ({ id, ...body }) => api<PenaltyAppeal>(`/admin/penalties/${id}/appeal`, json('POST', body)),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: qk.all })
      // The menu badge counts open appeals.
      void qc.invalidateQueries({ queryKey: ['admin', 'summary'] })
    },
  })
}

/** How many appeals wait for a decision (one row asked for: the count comes with any page). */
export function useAppealCount() {
  return useQuery({
    queryKey: qk.appealCount,
    queryFn: () => api<{ open: number }>('/admin/penalties/appeals?limit=1'),
    select: (d) => d.open,
    retry: noRetry404,
  })
}
