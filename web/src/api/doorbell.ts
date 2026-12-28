import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from './client'
import type { CallAnswer, CallState } from './vehicles'

/** Why a person's rings of a flat come or don't. */
export type RingReason = 'on' | 'tenant' | 'chosen' | 'muted' | 'no_bot'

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
}

/** A ring that reached the person. */
export interface DoorCall {
  id: number
  place: string
  visitor: string
  state: CallState
  answer: '' | CallAnswer
  /** What the person may still answer. */
  answers: CallAnswer[]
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
  return useQuery({ queryKey: qk.mine, enabled, refetchInterval: 15_000, queryFn: () => api<{ doors: MyDoor[]; calls: DoorCall[] }>('/me/doorbell') })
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
export const useReplacePoint = () => useAdminChange<number>((id) => api(`/admin/doorbell/points/${id}/replace`, body('POST')))
export const useRemovePoint = () => useAdminChange<number>((id) => api(`/admin/doorbell/points/${id}`, body('DELETE')))
export const useSaveDoorSettings = () => useAdminChange<DoorSettings, DoorSettings>((v) => api('/admin/doorbell/settings', body('PUT', v)))

export function useSignTemplates(lang: string) {
  return useQuery({ queryKey: [...qk.templates, lang], queryFn: () => api<SignTemplates>(`/admin/signs?lang=${lang}`) })
}

export const useSaveSignTemplate = () => useAdminChange<SignTemplateInput, SignTemplate>(({ id, ...v }) => api(id ? `/admin/signs/${id}` : '/admin/signs', body(id ? 'PUT' : 'POST', v)))
export const useRemoveSignTemplate = () => useAdminChange<number>((id) => api(`/admin/signs/${id}`, body('DELETE')))
