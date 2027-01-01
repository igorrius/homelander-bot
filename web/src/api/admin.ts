import { keepPreviousData, useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { api, ApiError } from './client'
import type { MobileMenu } from '../cabinet/bottomBar'
import type { SettingField } from './installedModules'
import { qk } from './public'
import type { AdminCommunity, AdminUser, AuditEntry, House, HouseStats, HomeItem, Locale, LocalizedText, Page, ResidencyStatus, Site, Summary, User, UserCard, UserStatus } from './types'

/** Query keys of the admin API; all start with 'admin' so logout can drop them together. */
export const qka = {
  all: ['admin'] as const,
  summary: ['admin', 'summary'] as const,
  community: ['admin', 'community'] as const,
  users: (q?: UserQuery) => (q ? (['admin', 'users', q] as const) : (['admin', 'users'] as const)),
  user: (id: number) => ['admin', 'user', id] as const,
  houses: (archived = false) => ['admin', 'houses', archived] as const,
  statuses: ['admin', 'statuses'] as const,
  house: (id: number) => ['admin', 'house', id] as const,
  site: ['admin', 'site'] as const,
  siteSettings: ['admin', 'site', 'settings'] as const,
  audit: (q: AuditQuery) => ['admin', 'audit', q] as const,
}

export interface UserQuery {
  q?: string
  houseId?: number
  status?: UserStatus
  /** The holders of the role with this key. */
  role?: string
  /** true: residents (active, with a residency); false: everyone else. */
  resident?: boolean
  /** The people whose data was erased are hidden by default: "include" shows them too, "only" just them. */
  erased?: 'include' | 'only'
  /** "newest" orders by application time, newest first; the default is by name. */
  sort?: 'newest'
  page?: number
  pageSize?: number
}

/** Query string of the defined values of q, e.g. "?status=active&page=2". */
export function queryString(q: object): string {
  const p = new URLSearchParams()
  for (const [k, v] of Object.entries(q)) {
    if (v !== undefined && v !== null && v !== '') p.set(k, String(v))
  }
  const s = p.toString()
  return s ? `?${s}` : ''
}

const json = (method: string, body?: unknown): RequestInit => ({ method, body: body === undefined ? undefined : JSON.stringify(body) })

/** How often the admin summary (the menu badges) is refreshed, in ms. */
export const summaryEvery = 30_000

export function useSummary() {
  // The menu badges read it, and things arrive while the panel stays open (an agent's proposal, a new
  // application), so it is asked again every half minute while the tab is visible.
  return useQuery({ queryKey: qka.summary, queryFn: () => api<Summary>('/admin/summary'), refetchInterval: summaryEvery })
}

/** The community indicators of the Overview: apartments with residents and confirmed ownership. */
export function useAdminCommunity() {
  return useQuery({ queryKey: qka.community, queryFn: () => api<AdminCommunity>('/admin/community') })
}

/** The users matching q; enabled: false while the list is not shown. */
export function useUsers(q: UserQuery, enabled = true) {
  return useQuery({
    enabled,
    queryKey: qka.users(q),
    queryFn: () => api<Page<AdminUser>>(`/admin/users${queryString(q)}`),
    placeholderData: keepPreviousData,
  })
}

/** After a change to a user: store the returned card, refresh lists and the counter. */
export function cardChanged(qc: QueryClient, card: UserCard) {
  qc.setQueryData(qka.user(card.user.id), card)
  void qc.invalidateQueries({ queryKey: qka.users() })
  void qc.invalidateQueries({ queryKey: qka.summary })
}

export type UserAction = 'approve' | 'reject' | 'disable' | 'enable' | 'activate' | 'erase' | 'erase/decline'

export function useUserAction() {
  const qc = useQueryClient()
  return useMutation<UserCard, ApiError, { id: number; action: UserAction; /** Why an application is rejected, for the person. */ reason?: string }>({
    mutationFn: ({ id, action, reason }) =>
      api<UserCard>(`/admin/users/${id}/${action}`, reason ? json('POST', { reason }) : json('POST')),
    onSuccess: (card) => cardChanged(qc, card),
  })
}

/** Marks a person as moved out; ownershipEnd ("YYYY-MM-DD") also ends their ownership records on that day. */
export function useMoveOut() {
  const qc = useQueryClient()
  return useMutation<UserCard, ApiError, { id: number; ownershipEnd: string }>({
    mutationFn: ({ id, ownershipEnd }) => api<UserCard>(`/admin/users/${id}/move-out`, json('POST', { ownershipEnd })),
    onSuccess: (card) => {
      cardChanged(qc, card)
      void qc.invalidateQueries({ queryKey: ['admin', 'erase-requests'] })
    },
  })
}

export interface EraseRequest {
  id: number
  name: string
  requestedAt: string
}

/** The people who asked to have their data erased, oldest first. */
export function useEraseRequests() {
  return useQuery({ queryKey: ['admin', 'erase-requests'], queryFn: () => api<EraseRequest[]>('/admin/users/erase-requests') })
}

export function useHouses(includeArchived = false) {
  return useQuery({
    queryKey: qka.houses(includeArchived),
    queryFn: () => api<House[]>(`/admin/houses${includeArchived ? '?archived=true' : ''}`),
  })
}

export function useUserCard(id: number) {
  return useQuery({ queryKey: qka.user(id), queryFn: () => api<UserCard>(`/admin/users/${id}`) })
}

export type UserPatch = Partial<Pick<User, 'firstName' | 'lastName' | 'phone' | 'locale'>> & { isMcp?: boolean }

export function usePatchUser(id: number) {
  const qc = useQueryClient()
  return useMutation<UserCard, ApiError, UserPatch>({
    mutationFn: (body) => api<UserCard>(`/admin/users/${id}`, json('PATCH', body)),
    onSuccess: (card) => cardChanged(qc, card),
  })
}

/** Disconnects an AI agent from the user (revokes its tokens). */
export function useRevokeGrant(userId: number) {
  const qc = useQueryClient()
  return useMutation<UserCard, ApiError, number>({
    mutationFn: (grantId) => api<UserCard>(`/admin/users/${userId}/mcp-grants/${grantId}`, json('DELETE')),
    onSuccess: (card) => cardChanged(qc, card),
  })
}

/** Narrows what one of the user's agents may do (widening needs a new consent). */
export function useSetGrantScopes(userId: number) {
  const qc = useQueryClient()
  return useMutation<UserCard, ApiError, { grantId: number; scopes: string[] }>({
    mutationFn: ({ grantId, scopes }) =>
      api<UserCard>(`/admin/users/${userId}/mcp-grants/${grantId}`, json('PATCH', { scopes })),
    onSuccess: (card) => cardChanged(qc, card),
  })
}

export function useUnlinkChannel(userId: number) {
  const qc = useQueryClient()
  return useMutation<UserCard, ApiError, number>({
    mutationFn: (channelId) => api<UserCard>(`/admin/users/${userId}/channels/${channelId}`, json('DELETE')),
    onSuccess: (card) => cardChanged(qc, card),
  })
}

export interface ResidencyInput {
  premiseId: number
  statusId: number
}

export function useAddResidency(userId: number) {
  const qc = useQueryClient()
  return useMutation<UserCard, ApiError, ResidencyInput>({
    mutationFn: (body) => api<UserCard>(`/admin/users/${userId}/residencies`, json('POST', body)),
    onSuccess: (card) => cardChanged(qc, card),
  })
}

export function useUpdateResidency() {
  const qc = useQueryClient()
  return useMutation<UserCard, ApiError, ResidencyInput & { id: number }>({
    mutationFn: ({ id, ...body }) => api<UserCard>(`/admin/residencies/${id}`, json('PATCH', body)),
    onSuccess: (card) => cardChanged(qc, card),
  })
}

/** Changes the status (owner, tenant, ...) a pending applicant claimed for one premise: approving with a correction. */
export function useSetApplicationStatus() {
  const qc = useQueryClient()
  return useMutation<UserCard, ApiError, { residencyId: number; statusId: number }>({
    mutationFn: ({ residencyId, statusId }) => api<UserCard>(`/admin/applications/residencies/${residencyId}/status`, json('PUT', { statusId })),
    onSuccess: (card) => cardChanged(qc, card),
  })
}

export function useDeleteResidency() {
  const qc = useQueryClient()
  return useMutation<UserCard, ApiError, number>({
    mutationFn: (id) => api<UserCard>(`/admin/residencies/${id}`, json('DELETE')),
    onSuccess: (card) => cardChanged(qc, card),
  })
}

export function useStatuses() {
  return useQuery({ queryKey: qka.statuses, queryFn: () => api<ResidencyStatus[]>('/admin/statuses') })
}

export type HouseInput = Omit<House, 'id' | 'premises' | 'floors'>

/** After a house change: refresh house lists, details and the public register options. */
function housesChanged(qc: QueryClient) {
  void qc.invalidateQueries({ queryKey: ['admin', 'houses'] })
  void qc.invalidateQueries({ queryKey: ['admin', 'house'] })
  void qc.invalidateQueries({ queryKey: ['admin', 'stock'] })
  void qc.invalidateQueries({ queryKey: qk.registerOptions })
}

export function useCreateHouse() {
  const qc = useQueryClient()
  return useMutation<House, ApiError, HouseInput>({
    mutationFn: (body) => api<House>('/admin/houses', json('POST', body)),
    onSuccess: () => housesChanged(qc),
  })
}

export function useUpdateHouse(id: number) {
  const qc = useQueryClient()
  return useMutation<House, ApiError, HouseInput>({
    mutationFn: (body) => api<House>(`/admin/houses/${id}`, json('PATCH', body)),
    onSuccess: () => housesChanged(qc),
  })
}

export function useHouse(id: number) {
  return useQuery({ queryKey: qka.house(id), queryFn: () => api<{ house: House; stats: HouseStats }>(`/admin/houses/${id}`) })
}

export type StatusInput = Omit<ResidencyStatus, 'id'>

function statusesChanged(qc: QueryClient) {
  void qc.invalidateQueries({ queryKey: qka.statuses })
  void qc.invalidateQueries({ queryKey: qk.registerOptions })
}

export function useCreateStatus() {
  const qc = useQueryClient()
  return useMutation<ResidencyStatus, ApiError, StatusInput>({
    mutationFn: (body) => api<ResidencyStatus>('/admin/statuses', json('POST', body)),
    onSuccess: () => statusesChanged(qc),
  })
}

export function useUpdateStatus(id: number) {
  const qc = useQueryClient()
  return useMutation<ResidencyStatus, ApiError, StatusInput>({
    mutationFn: (body) => api<ResidencyStatus>(`/admin/statuses/${id}`, json('PATCH', body)),
    onSuccess: () => statusesChanged(qc),
  })
}

export interface SiteInput {
  communityName: LocalizedText
  welcomeText: LocalizedText
  defaultLocale: Locale
  languages?: Locale[]
  homeItems: HomeItem[]
}

export function useAdminSite() {
  return useQuery({ queryKey: qka.site, queryFn: () => api<Site>('/admin/site') })
}

/** Every site mutation answers with the settings: store them, refresh the public view. */
function useSiteMutation<V>(fn: (v: V) => Promise<Site>) {
  const qc = useQueryClient()
  return useMutation<Site, ApiError, V>({
    mutationFn: fn,
    onSuccess: (site) => {
      qc.setQueryData(qka.site, site)
      void qc.invalidateQueries({ queryKey: qk.site })
    },
  })
}

/** The published site's own settings (its homelander.json) and their values. */
export interface SiteSettingsView {
  published: boolean
  fields: SettingField[]
  values: Record<string, unknown>
}

export function useSiteSettings() {
  return useQuery({ queryKey: qka.siteSettings, queryFn: () => api<SiteSettingsView>('/admin/site/settings') })
}

/** Saves the whole form: a field left out gets its default. */
export function useSaveSiteSettings() {
  const qc = useQueryClient()
  return useMutation<SiteSettingsView, ApiError, { values: Record<string, unknown> }>({
    mutationFn: (body) => api<SiteSettingsView>('/admin/site/settings', json('PUT', body)),
    onSuccess: (v) => qc.setQueryData(qka.siteSettings, v),
  })
}

export function useSaveSite() {
  return useSiteMutation((body: SiteInput) => api<Site>('/admin/site', json('PUT', body)))
}

/** Makes a picture the community's icon: the browser tab, the headers' logo, the home-screen icon. */
/** Replaces the residents' bottom bar on phones. */
export function useSaveSiteMenu() {
  return useSiteMutation((menu: MobileMenu) => api<Site>('/admin/site/menu', json('PUT', menu)))
}

export function useUploadSiteIcon() {
  return useSiteMutation((file: File) => {
    const body = new FormData()
    body.append('file', file)
    return api<Site>('/admin/site/icon', { method: 'POST', body })
  })
}

/** Goes back to the default icon. */
export function useResetSiteIcon() {
  return useSiteMutation(() => api<Site>('/admin/site/icon', { method: 'DELETE' }))
}

export interface AuditQuery {
  userId?: number
  page: number
}

export function useAudit(q: AuditQuery) {
  return useQuery({
    queryKey: qka.audit(q),
    queryFn: () => api<Page<AuditEntry>>(`/admin/audit${queryString({ ...q, pageSize: 25 })}`),
    placeholderData: keepPreviousData,
  })
}

export { json }

/** A language the server speaks: shipped, or a language pack and how far it is translated. */
export interface LanguageInfo {
  code: string
  name: string
  builtin: boolean
  bot: { done: number; total: number }
  web: { done: number; total: number }
  /** Every text translated well: only then can a pack be turned on. */
  complete: boolean
}

export const qkLanguages = ['admin', 'languages'] as const

export function useLanguagePacks() {
  return useQuery({ queryKey: qkLanguages, queryFn: () => api<LanguageInfo[]>('/admin/languages') })
}

/** A pack change also changes the languages the site settings offer. */
function languagesChanged(qc: QueryClient) {
  void qc.invalidateQueries({ queryKey: qkLanguages })
  void qc.invalidateQueries({ queryKey: qka.site })
  void qc.invalidateQueries({ queryKey: qk.site })
}

export function useAddLanguage() {
  const qc = useQueryClient()
  return useMutation<LanguageInfo, ApiError, { code: string; name: string }>({
    mutationFn: (body) => api<LanguageInfo>('/admin/languages', json('POST', body)),
    onSuccess: () => languagesChanged(qc),
  })
}

/** Replaces a pack's texts with a file exported before (or written by an agent). */
export function useImportLanguage() {
  const qc = useQueryClient()
  return useMutation<LanguageInfo, ApiError, { code: string; file: File }>({
    mutationFn: async ({ code, file }) => {
      let body: unknown
      try {
        body = JSON.parse(await file.text())
      } catch {
        throw new ApiError(422, 'validation', { file: 'invalid' })
      }
      return api<LanguageInfo>(`/admin/languages/${code}/file`, { method: 'PUT', body: JSON.stringify(body) })
    },
    onSuccess: () => languagesChanged(qc),
  })
}

export function useDeleteLanguage() {
  const qc = useQueryClient()
  return useMutation<void, ApiError, string>({
    mutationFn: (code) => api<void>(`/admin/languages/${code}`, json('DELETE')),
    onSuccess: () => languagesChanged(qc),
  })
}

/** One side of a merge of duplicate accounts (#497). */
export interface MergePerson {
  id: number
  name: string
  phone: string
  status: UserStatus
}

/** What a merge moves to the kept account, and what stays with the duplicate because the kept one already has it (…Kept). */
export interface MergeMoves {
  residencies: number
  residenciesKept: number
  roles: number
  rolesKept: number
  labels: number
  owners: number
  poas: number
  vehicles: number
  vehiclesKept: number
  pets: number
  requests: number
  requestFollows: number
  requestAssigned: number
  projectTeam: number
  fieldValues: number
  fieldValuesKept: number
  signIdentity: boolean
  ballots: number
  ballotsDropped: number
  responses: number
  responsesDropped: number
}

/** What merging the duplicate (from) into the kept account (into) does, or would do. */
export interface MergeReport {
  from: MergePerson
  into: MergePerson
  moves: MergeMoves
  /** Each of the duplicate's messenger accounts, by kind: moved to the kept account, or unlinked (it has its own). */
  channels: Record<string, 'moved' | 'unlinked'>
  note: boolean
  noteKept: boolean
}

/** What merging user id into `into` would do; nothing while into is not chosen. */
export function useMergePreview(id: number, into: number | null) {
  return useQuery<MergeReport, ApiError>({
    enabled: into !== null,
    queryKey: ['admin', 'merge', id, into],
    queryFn: () => api<MergeReport>(`/admin/users/${id}/merge?into=${into}`),
    retry: false,
  })
}

/** Merges user id into `into`, for good. */
export function useMergeUser(id: number) {
  const qc = useQueryClient()
  return useMutation<MergeReport, ApiError, number>({
    mutationFn: (into) => api<MergeReport>(`/admin/users/${id}/merge`, json('POST', { into })),
    onSuccess: (rep) => {
      void qc.invalidateQueries({ queryKey: qka.user(rep.from.id) })
      void qc.invalidateQueries({ queryKey: qka.user(rep.into.id) })
      void qc.invalidateQueries({ queryKey: qka.users() })
      void qc.invalidateQueries({ queryKey: qka.summary })
    },
  })
}
