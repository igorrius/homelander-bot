import { useMutation, useQuery, useQueryClient, keepPreviousData } from '@tanstack/react-query'
import type { PickedFile } from '../lib/files'
import { api, type ApiError } from './client'
import type { Signature, SignatureStatus } from './signatures'
import type { PremiseType } from './types'

/** General meetings of co-owners: the agenda, the voting's settings, the sheet people fill in and who votes. */

export type MeetingState = 'draft' | 'open' | 'closed' | 'cancelled'

export interface MeetingRow {
  id: number
  title: string
  state: MeetingState
  heldOn: string
  surveyFrom: string
  surveyTo: string
  questionCount: number
  /** A rehearsal: only the people of its labels take part, for invented apartments. */
  trial: boolean
  startedAt: string | null
  cancelledAt: string | null
  closedAt: string | null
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
  trial: boolean
  /** Whom the bot invites and reminds; never who may vote. */
  tell: 'voters' | 'labels' | 'nobody'
  /** For a trial or tell: labels. */
  labelIds: number[]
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
  /** How many people the bot will invite when a draft starts. */
  tell: number
  protocol: MeetingProtocol
}

/** What the board writes in the protocol; documentId is the document for signature made of it, 0 for none. */
export interface MeetingProtocol {
  number: string
  date: string
  chair: string
  secretary: string
  course: string
  documentId: number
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

// ---- votes ----

export type Answer = 'for' | 'against' | 'abstain'
export type BallotWay = 'sheet' | 'meeting'
export const invalidReasons = ['incomplete', 'words', 'no_signature', 'not_owner', 'late', 'other'] as const
export type InvalidReason = (typeof invalidReasons)[number]

/** The count of a question: hundredths of m² when base is "area", else people. */
export interface QuestionResult {
  questionId: number
  number: number
  base: 'area' | 'owners' | 'present'
  majority: number
  for: number
  against: number
  abstain: number
  /** What 100 % is; 0 when it is not known. */
  total: number
  missing: number
  verdict: 'accepted' | 'rejected' | 'waiting' | 'no_owners' | 'withdrawn'
}

export interface MeetingTurnout {
  premises: number
  full: number
  part: number
  area: number
  voted: number
  owners: number
  sheets: number
  atMeeting: number
  /** Signed in the cabinet, among the sheets. */
  electronic: number
  /** Signed in the cabinet, but the signature is still being checked. */
  checking: number
  /** Signed in the cabinet, without the surveyor's signature yet. */
  unsigned: number
  noScan: number
  invalid: number
  annulled: number
}

export interface MeetingResults {
  questions: QuestionResult[]
  turnout: MeetingTurnout
  ownersTotal: number
  /** The register covers every premise, so the number of owners is known without asking. */
  ownersKnown: boolean
  needOwners: boolean
  /** Who can vote in the cabinet and has not yet, and when they were last told. */
  reminders: { people: number; invitedAt: string | null; remindedAt: string | null }
}

export interface MeetingPremise {
  premiseId: number
  house: string
  number: string
  type: PremiseType
  area: number
}

export type TurnoutState = 'full' | 'part' | 'none'
export type PremiseTurnout = MeetingPremise & { state: TurnoutState; voted: number }

export interface VoterStatus {
  /** 0: not in the list of voters, entered by hand before. */
  ownershipId: number
  ownerId: number
  name: string
  rep: string
  share: string
  weight: number
  voted: BallotWay | ''
  ballotId: number
  /** The questions of the sheet are already answered. */
  sheetDone: boolean
}

export type FoundPremise = MeetingPremise & { voters: VoterStatus[]; free: string }

export interface Ballot {
  id: number
  way: BallotWay
  /** Signed in the cabinet: the signed sheet is the scan. */
  electronic: boolean
  signedOn: string
  signer: string
  document: string
  shares: (MeetingPremise & { ownershipId: number; owner: string; share: string; weight: number })[]
  weight: number
  answers: { questionId: number; answer: Answer }[]
  invalid: InvalidReason | ''
  note: string
  files: (MeetingFile & { url: string })[]
  createdAt: string
  annulledAt: string | null
  annulReason: string
  /** The surveyor's signature under a sheet signed in the cabinet, '' for none. */
  countersign: SignatureStatus | ''
}

export interface NewBallot {
  way: BallotWay
  signedOn: string
  signer: string
  document: string
  shares: { ownershipId?: number; premiseId?: number; ownerName?: string; share?: string }[]
  answers: { questionId: number; answer: Answer }[]
  invalid: InvalidReason | ''
  note: string
  fileIds: number[]
  replace: boolean
}

const votesKey = (id: number) => [...qkm.one(id), 'votes'] as const

export function useMeetingResults(id: number, enabled: boolean) {
  return useQuery({ queryKey: [...votesKey(id), 'results'], enabled, queryFn: () => api<MeetingResults>(`/admin/meetings/${id}/results`) })
}

const paged = (v: Record<string, string>, page: number) =>
  new URLSearchParams({ ...v, limit: String(votersPage), offset: String((page - 1) * votersPage) }).toString()

export function useMeetingTurnout(id: number, q: string, state: string, page: number, mine: boolean) {
  return useQuery({
    queryKey: [...(mine ? qkmm.one(id) : votesKey(id)), 'turnout', q, state, page], placeholderData: keepPreviousData,
    queryFn: () => api<{ items: PremiseTurnout[]; total: number }>(`/${mine ? 'me' : 'admin'}/meetings/${id}/turnout?${paged({ q, state }, page)}`),
  })
}

export function useBallots(id: number, q: string, state: string, page: number) {
  return useQuery({
    queryKey: [...votesKey(id), 'ballots', q, state, page], placeholderData: keepPreviousData,
    queryFn: () => api<{ items: Ballot[]; total: number }>(`/admin/meetings/${id}/ballots?${paged({ q, state }, page)}`),
  })
}

export function useFindVoters(id: number, q: string) {
  return useQuery({
    queryKey: [...votesKey(id), 'find', q], enabled: q !== '', placeholderData: (old) => (q === '' ? undefined : old),
    queryFn: () => api<{ items: FoundPremise[] }>(`/admin/meetings/${id}/find-voters?q=${encodeURIComponent(q)}`),
  })
}

/** A change of the votes: the totals, lists and statuses are read again. */
function useVoteChange<T, V>(id: number, mutationFn: (v: V) => Promise<T>) {
  const qc = useQueryClient()
  return useMutation<T, ApiError, V>({ mutationFn, onSuccess: () => qc.invalidateQueries({ queryKey: votesKey(id) }) })
}

export const useAddBallot = (id: number) =>
  useVoteChange(id, (v: NewBallot) => api<Ballot>(`/admin/meetings/${id}/ballots`, json('POST', v)))
export const useAnnulBallot = (id: number) =>
  useVoteChange(id, (v: { ballot: number; reason: string }) => api(`/admin/meetings/${id}/ballots/${v.ballot}/annul`, json('POST', { reason: v.reason })))
export const useAddScans = (id: number) =>
  useVoteChange(id, (v: { ballot: number; fileIds: number[] }) => api(`/admin/meetings/${id}/ballots/${v.ballot}/scans`, json('POST', { fileIds: v.fileIds })))

export function uploadScan(file: File): Promise<MeetingFile> {
  const body = new FormData()
  body.set('file', file)
  return api('/admin/meetings/scans', { method: 'POST', body })
}

function useMeetingAction<V>(id: number, call: (v: V) => Promise<Meeting>) {
  const changed = useChanged()
  const qc = useQueryClient()
  return useMutation<Meeting, ApiError, V>({ mutationFn: call, onSuccess: (m) => { changed(m); void qc.invalidateQueries({ queryKey: votesKey(id) }) } })
}

export const useCloseMeeting = (id: number) => useMeetingAction<void>(id, () => api(`/admin/meetings/${id}/close`, json('POST')))
export const useReopenMeeting = (id: number) => useMeetingAction<void>(id, () => api(`/admin/meetings/${id}/reopen`, json('POST')))
export const useSetOwners = (id: number) => useMeetingAction<number>(id, (owners) => api(`/admin/meetings/${id}/owners`, json('PUT', { owners })))

/** Reminds everyone who can vote in the cabinet and has not yet, once a day at most. */
export const useRemindVoters = (id: number) =>
  useVoteChange(id, () => api<{ people: number }>(`/admin/meetings/${id}/remind`, json('POST')))

/** The signed sheet with stamps, and the sheet with its signature file: opening them is journalled. */
export const ballotCopyURL = (id: number, ballot: number, lang: string) =>
  `/api/v1/admin/meetings/${id}/ballots/${ballot}/copy?lang=${encodeURIComponent(lang)}`
export const ballotBundleURL = (id: number, ballot: number) => `/api/v1/admin/meetings/${id}/ballots/${ballot}/bundle`

// ---- the surveyor's signature and the protocol ----

export interface Countersigns {
  sheets: number
  signed: number
  waiting: number
  /** The document whose certificate waits for an admin, 0 for none: until then nobody signs on. */
  confirmDoc: number
  left: { ballotId: number; reason: string }[]
  surveyor: string
  /** The caller's own certificate name an admin confirmed before, '' for none. */
  certName: string
}

export const useCountersigns = (id: number, enabled: boolean) =>
  useQuery({ queryKey: [...votesKey(id), 'countersign'], enabled, queryFn: () => api<Countersigns>(`/admin/meetings/${id}/countersign`) })

/** Reads the votes again after signatures were sent one by one. */
export function useVotesChanged(id: number) {
  const qc = useQueryClient()
  return () => qc.invalidateQueries({ queryKey: votesKey(id) })
}

/** The sheet the surveyor signs. */
export async function countersignPDF(id: number, ballot: number): Promise<Uint8Array> {
  const res = await fetch(`/api/v1/admin/meetings/${id}/countersign/${ballot}/document`, { credentials: 'same-origin' })
  if (!res.ok) throw new Error(`sheet: HTTP ${res.status}`)
  return new Uint8Array(await res.arrayBuffer())
}

export function sendCountersign(id: number, ballot: number, signature: Uint8Array): Promise<Signature> {
  const body = new FormData()
  body.set('file', new File([signature as Uint8Array<ArrayBuffer>], `sheet-${ballot}.pdf.p7s`, { type: 'application/pkcs7-signature' }))
  return api(`/admin/meetings/${id}/countersign/${ballot}`, { method: 'POST', body })
}

export const useSaveProtocol = (id: number) =>
  useMeetingAction<MeetingProtocol>(id, (p) => api(`/admin/meetings/${id}/protocol`, json('PUT', p)))
export const useSendProtocol = (id: number) =>
  useMeetingAction<{ userIds: number[]; lang: string }>(id, (v) => api(`/admin/meetings/${id}/protocol/send`, json('POST', v)))

/** The protocol, and the list of who voted how: opening the list is journalled. */
export const protocolURL = (id: number, lang: string) => `/api/v1/admin/meetings/${id}/protocol?lang=${encodeURIComponent(lang)}`
export const voteListURL = (id: number, lang: string) => `/api/v1/admin/meetings/${id}/protocol/votes?lang=${encodeURIComponent(lang)}`

// ---- the cabinet ----

export interface GivenAnswer {
  questionId: number
  answer: Answer
}

export type MySheetState = 'unsigned' | 'checking' | 'confirm' | 'counted' | 'refused'

/** One sheet a person votes with: their own parts of the premises, or those of an owner they represent. */
export interface MyVote {
  id: number
  owner: string
  rep: boolean
  shares: Ballot['shares']
  weight: number
  /** The vote that counts now; answers is null when a representative looks at the owner's own vote. */
  ballot: { way: BallotWay; electronic: boolean; documentId: number; signedOn: string; answers: GivenAnswer[] | null } | null
  /** The last sheet made here. */
  sheet: { documentId: number; state: MySheetState; refused: string; answers: GivenAnswer[]; createdAt: string } | null
  /** Why a new sheet can't be signed now (cabinet.meetings.no.*); "" when it can. */
  no: string
}

export interface MyMeetingRow extends MeetingRow {
  votes: MyVote[]
}

export type MyQuestion = MeetingQuestion & {
  /** The draft decision as the server rendered it. */
  html: string
}

export interface MyMeeting extends MyMeetingRow {
  organisation: string
  heldAt: string
  place: string
  introHtml: string
  surveyor: string
  cancelReason: string
  answers: MeetingSettings['answers']
  revote: boolean
  questions: MyQuestion[]
  /** null: residents don't see the count yet. */
  results: QuestionResult[] | null
  turnout: Pick<MeetingTurnout, 'premises' | 'full' | 'part' | 'area' | 'voted'> | null
  seeTurnout: boolean
}

export const qkmm = {
  all: ['me', 'meetings'] as const,
  one: (id: number) => ['me', 'meetings', id] as const,
}

/** A signature being checked settles on its own: look again while one is. */
const settles = (vs: MyVote[] | undefined) => (vs?.some((v) => v.sheet?.state === 'checking' || v.sheet?.state === 'confirm') ? 30_000 : false)

export function useMyMeetings(enabled = true) {
  return useQuery({ queryKey: qkmm.all, enabled, queryFn: () => api<MyMeetingRow[]>('/me/meetings') })
}

export function useMyMeeting(id: number) {
  return useQuery({ queryKey: qkmm.one(id), queryFn: () => api<MyMeeting>(`/me/meetings/${id}`), refetchInterval: (q) => settles(q.state.data?.votes) })
}

/** Makes the sheet with the person's answers, to look through and sign. */
export function usePrepareSheet(id: number, vote: number) {
  const qc = useQueryClient()
  return useMutation<unknown, ApiError, GivenAnswer[]>({
    mutationFn: (answers) => api(`/me/meetings/${id}/votes/${vote}/sheet`, json('POST', { answers })),
    onSettled: () => qc.invalidateQueries({ queryKey: qkmm.all }),
  })
}

/** The person's own sheet with their data and no answers, to print and fill in by hand. */
export const mySheetURL = (id: number, vote: number) => `/api/v1/me/meetings/${id}/votes/${vote}/sheet`

/** This vote waits for the person: nothing counted yet, and nothing stands in the way. */
export const voteWaits = (v: MyVote) => !v.ballot && v.no === ''

/** Whether people answer this question on the sheet. */
export const isVoted = (q: MyQuestion) => q.onSheet && !q.withdrawn

/** Paper is still worth offering: the voting runs and nothing counts for these premises yet. */
export const paperFits = (v: MyVote) => voteWaits(v) || (!v.ballot && v.no === 'signing_off')
