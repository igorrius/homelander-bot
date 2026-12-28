import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from './client'
import type { ActionResult, MyAction } from './moduleActions'
import type { CallAnswer, CallState } from './vehicles'

/** A module's action a code offers to those who may use it. */
export interface PointAction {
  module: string
  action: string
  /** It lets a visitor in: residents get it as a button on a ring. */
  opens: boolean
  moduleName?: Record<string, string> | null
  label?: Record<string, string> | null
  /** False: no running module offers it now. */
  available?: boolean
}

/** Why a person's rings of a flat come or don't. */
export type RingReason = 'on' | 'tenant' | 'chosen' | 'muted' | 'no_bot'

/** What is saved of the chosen actions. */
export const plainActions = (v: readonly PointAction[]) => v.map(({ module, action, opens }) => ({ module, action, opens }))

/** One of the person's flats with its doorbell. */
export interface MyDoor {
  premiseId: number
  title: string
  rings: boolean
  reason: RingReason
  /** The person's own switch; null: by the rule for owners and tenants. */
  choice: boolean | null
  mutedUntil: string | null
  /** Empty: the flat has no code of its own. */
  qrLink: string
  actions: PointAction[]
}

/** A ring that reached the person. */
export interface DoorCall {
  id: number
  place: string
  visitor: string
  state: CallState
  answer: '' | CallAnswer | 'opened'
  /** What the person may still answer. */
  answers: CallAnswer[]
  /** What lets the visitor in. */
  open: { key: string; label: Record<string, string>; confirm: boolean }[]
  createdAt: string
  expiresAt: string
}

/** Everything the browser needs to draw a sign: the code, the words and the designs. */
export interface Sign {
  link: string
  title: string
  modules: string[]
  values: Record<string, string>
  templates: { key: string; name: string; svg: string }[]
}

export type SignKind = 'entrance' | 'flat'

/** A design of signs; id 0: shipped with Homelander. */
export interface SignTemplate {
  id: number
  key: string
  name: string
  kind: SignKind
  /** 0: every house. */
  houseId: number
  enabled: boolean
  svg: string
}

export type SignTemplateInput = Omit<SignTemplate, 'key'>

export interface SignTemplates {
  items: SignTemplate[]
  samples: Record<SignKind, Sign>
  houses: { id: number; name: string }[]
}

/** A place with a code that everyone passes. */
export interface DoorPoint {
  id: number
  kind: 'entrance' | 'house' | 'community'
  /** Only of a community's point. */
  name: string
  title: string
  link: string
  /** Rings in the last 30 days. */
  calls: number
  /** A visitor may ring a flat. */
  rings: boolean
  actions: PointAction[]
}

export interface PointInput {
  entranceId?: number
  houseId?: number
  name?: string
}

export interface DoorSettings {
  callsPerDay: number
}

export interface DoorbellAdmin {
  points: DoorPoint[]
  free: { entranceId?: number; houseId?: number; title: string }[]
  settings: DoorSettings
  stats: { calls: number; answered: number; declined: number; missed: number; spam: number; flatSigns: number }
  /** Every action the running modules offer. */
  offered: MyAction[]
}

const qk = {
  mine: ['me', 'doorbell'] as const,
  mySign: ['me', 'door-sign'] as const,
  admin: ['admin', 'doorbell'] as const,
  sign: ['admin', 'door-sign'] as const,
  templates: ['admin', 'signs'] as const,
}

const body = (method: string, v?: unknown): RequestInit => ({ method, body: v === undefined ? undefined : JSON.stringify(v) })

/** The person's doorbells and the rings of the last 30 days; refreshed while the page is open. */
export function useMyDoorbell(enabled = true) {
  return useQuery({ queryKey: qk.mine, enabled, refetchInterval: 15_000, queryFn: () => api<{ doors: MyDoor[]; calls: DoorCall[]; offered: MyAction[] }>('/me/doorbell') })
}

function useMyDoorChange<V extends { premiseId: number }>(run: (v: V) => Promise<null>) {
  const qc = useQueryClient()
  return useMutation<null, ApiError, V>({
    mutationFn: run,
    onSuccess: () => Promise.all([qc.invalidateQueries({ queryKey: qk.mine }), qc.invalidateQueries({ queryKey: qk.mySign })]),
  })
}

/** The person's own switch; null goes back to the rule. */
export const useSetRing = () => useMyDoorChange<{ premiseId: number; ring: boolean | null }>(({ premiseId, ring }) => api(`/me/doorbell/${premiseId}/ring`, body('PUT', { ring })))

/** Silences the flat for the person for some hours; off ends it. */
export const useMuteDoor = () => useMyDoorChange<{ premiseId: number; off: boolean }>(({ premiseId, off }) => api(`/me/doorbell/${premiseId}/mute`, body('POST', { off })))

/** Makes the flat's code; replace makes a new one, and the printed one stops working. */
export const useMakeDoorQr = () => useMyDoorChange<{ premiseId: number; replace: boolean }>(({ premiseId, replace }) => api(`/me/doorbell/${premiseId}/qr`, body('POST', { replace })))

export const useRemoveDoorQr = () => useMyDoorChange<{ premiseId: number }>(({ premiseId }) => api(`/me/doorbell/${premiseId}/qr`, body('DELETE')))

export function useAnswerDoorCall() {
  const qc = useQueryClient()
  return useMutation<null, ApiError, { id: number; answer: CallAnswer }>({
    mutationFn: ({ id, answer }) => api(`/me/door-calls/${id}/answer`, body('POST', { answer })),
    onSettled: () => qc.invalidateQueries({ queryKey: qk.mine }),
  })
}

/** Lets the visitor of a ring in; the module's answer comes back. */
export function useOpenDoor() {
  const qc = useQueryClient()
  return useMutation<ActionResult, ApiError, { id: number; key: string }>({
    mutationFn: ({ id, key }) => api(`/me/door-calls/${id}/open`, body('POST', { key })),
    onSettled: () => qc.invalidateQueries({ queryKey: qk.mine }),
  })
}

/** Chooses the actions of the flat's own code. */
export const useSetDoorActions = () => useMyDoorChange<{ premiseId: number; actions: PointAction[] }>(({ premiseId, actions }) => api(`/me/doorbell/${premiseId}/actions`, body('PUT', { actions })))

/** Whose sign to draw: the person's own flat's, or a shared point's. */
export type SignOwner = { premiseId: number } | { pointId: number }

export function useSign(of: SignOwner, lang: string) {
  const mine = 'premiseId' in of
  const path = mine ? `/me/doorbell/${of.premiseId}/sign` : `/admin/doorbell/points/${of.pointId}/sign`
  return useQuery({ queryKey: [...(mine ? qk.mySign : qk.sign), path, lang], queryFn: () => api<Sign>(`${path}?lang=${lang}`) })
}

export function useDoorbellAdmin(lang: string) {
  return useQuery({ queryKey: [...qk.admin, lang], queryFn: () => api<DoorbellAdmin>(`/admin/doorbell?lang=${lang}`) })
}

function useAdminChange<V, R = null>(run: (v: V) => Promise<R>) {
  const qc = useQueryClient()
  return useMutation<R, ApiError, V>({
    mutationFn: run,
    onSuccess: () => Promise.all([qk.admin, qk.sign, qk.templates].map((queryKey) => qc.invalidateQueries({ queryKey }))),
  })
}

export const useCreatePoint = () => useAdminChange<PointInput, { id: number }>((v) => api('/admin/doorbell/points', body('POST', v)))
export const useRenamePoint = () => useAdminChange<{ id: number; name: string }>(({ id, name }) => api(`/admin/doorbell/points/${id}`, body('PATCH', { name })))
export const useSetPointUse = () => useAdminChange<{ id: number; rings: boolean; actions: PointAction[] }>(({ id, ...v }) => api(`/admin/doorbell/points/${id}/use`, body('PUT', v)))
export const useReplacePoint = () => useAdminChange<number>((id) => api(`/admin/doorbell/points/${id}/replace`, body('POST')))
export const useRemovePoint = () => useAdminChange<number>((id) => api(`/admin/doorbell/points/${id}`, body('DELETE')))
export const useSaveDoorSettings = () => useAdminChange<DoorSettings, DoorSettings>((v) => api('/admin/doorbell/settings', body('PUT', v)))

export function useSignTemplates(lang: string) {
  return useQuery({ queryKey: [...qk.templates, lang], queryFn: () => api<SignTemplates>(`/admin/signs?lang=${lang}`) })
}

export const useSaveSignTemplate = () => useAdminChange<SignTemplateInput, SignTemplate>(({ id, ...v }) => api(id ? `/admin/signs/${id}` : '/admin/signs', body(id ? 'PUT' : 'POST', v)))
export const useRemoveSignTemplate = () => useAdminChange<number>((id) => api(`/admin/signs/${id}`, body('DELETE')))
