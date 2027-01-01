import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { api, ApiError } from './client'

/** A resident's car: the plate as typed, and its one form that searches and calls match. */
export interface Vehicle {
  id: number
  name: string
  plate: string
  plateNorm: string
  createdAt: string
  updatedAt: string
}

/** A car with its owner, as admins see it. */
export interface AdminVehicle extends Vehicle {
  owner: { id: number; firstName: string; lastName: string }
}

/** One's own car with its QR code: qrOn says the community lets outsiders call by one, qrLink is empty until it is made. */
export interface MyVehicle extends Vehicle {
  qrOn: boolean
  qrLink: string
}

export interface VehicleInput {
  name: string
  plate: string
}

export const qkv = {
  mine: ['me', 'vehicles'] as const,
  admin: ['admin', 'vehicles'] as const,
}

const body = (method: string, v?: unknown): RequestInit => ({ method, body: v === undefined ? undefined : JSON.stringify(v) })

export function useMyVehicles() {
  return useQuery({ queryKey: qkv.mine, queryFn: () => api<MyVehicle[]>('/me/vehicles') })
}

export function useAddMyVehicle() {
  const qc = useQueryClient()
  return useMutation<Vehicle, ApiError, VehicleInput>({
    mutationFn: (v) => api('/me/vehicles', body('POST', v)),
    onSuccess: () => void qc.invalidateQueries({ queryKey: qkv.mine }),
  })
}

export function useUpdateMyVehicle() {
  const qc = useQueryClient()
  return useMutation<Vehicle, ApiError, VehicleInput & { id: number }>({
    mutationFn: ({ id, ...v }) => api(`/me/vehicles/${id}`, body('PATCH', v)),
    onSuccess: () => void qc.invalidateQueries({ queryKey: qkv.mine }),
  })
}

export function useRemoveMyVehicle() {
  const qc = useQueryClient()
  return useMutation<null, ApiError, number>({
    mutationFn: (id) => api(`/me/vehicles/${id}`, body('DELETE')),
    onSuccess: () => void qc.invalidateQueries({ queryKey: qkv.mine }),
  })
}

/** Makes a car's QR code; replace makes a new one, and the printed one stops working. */
export function useMakeVehicleQr() {
  const qc = useQueryClient()
  return useMutation<MyVehicle, ApiError, { id: number; replace: boolean }>({
    mutationFn: ({ id, replace }) => api(`/me/vehicles/${id}/qr`, body('POST', { replace })),
    onSuccess: () => qc.invalidateQueries({ queryKey: qkv.mine }),
  })
}

export function useRemoveVehicleQr() {
  const qc = useQueryClient()
  return useMutation<null, ApiError, number>({
    mutationFn: (id) => api(`/me/vehicles/${id}/qr`, body('DELETE')),
    onSuccess: () => qc.invalidateQueries({ queryKey: qkv.mine }),
  })
}

/** What a printed code is of, with a door's place or the phone a pet's owner chose to show, and the bot's link; an error for a code that doesn't work. */
export function useCarQr(code: string) {
  const { i18n } = useTranslation()
  return useQuery({ queryKey: ['car-qr', code, i18n.language], retry: false,
    queryFn: () => api<{ kind: 'car' | 'door' | 'pet'; phone?: string; place?: string; rings?: boolean; botLink: string }>(`/public/car-qr/${encodeURIComponent(code)}?lang=${i18n.language}`) })
}

/** One page of everyone's cars; q matches any part of the plate or the owner's name. */
export function useAdminVehicles(f: { q?: string; userId?: number; limit?: number; offset?: number }, enabled = true) {
  const p = new URLSearchParams()
  if (f.q) p.set('q', f.q)
  if (f.userId) p.set('userId', String(f.userId))
  if (f.limit) p.set('limit', String(f.limit))
  if (f.offset) p.set('offset', String(f.offset))
  const qs = p.toString()
  return useQuery({
    queryKey: [...qkv.admin, qs] as const,
    enabled,
    placeholderData: keepPreviousData,
    queryFn: () => api<{ items: AdminVehicle[]; total: number }>(`/admin/vehicles${qs ? `?${qs}` : ''}`),
  })
}

export function useAdminUpdateVehicle() {
  const qc = useQueryClient()
  return useMutation<Vehicle, ApiError, VehicleInput & { id: number }>({
    mutationFn: ({ id, ...v }) => api(`/admin/vehicles/${id}`, body('PATCH', v)),
    onSuccess: () => void qc.invalidateQueries({ queryKey: qkv.admin }),
  })
}

export function useAdminRemoveVehicle() {
  const qc = useQueryClient()
  return useMutation<null, ApiError, number>({
    mutationFn: (id) => api(`/admin/vehicles/${id}`, body('DELETE')),
    onSuccess: () => void qc.invalidateQueries({ queryKey: qkv.admin }),
  })
}

/** Why someone calls a car's owner; "other" needs a note. */
export const callReasons = ['blocking', 'touched', 'lights', 'alarm', 'other'] as const
export type CallReason = (typeof callReasons)[number]
export type CallAnswer = 'coming' | 'phone' | 'cant' | 'spam'
export type CallState = 'open' | 'answered' | 'declined' | 'expired'

/** A person in a call as the other side sees them; the phone only once its owner chose to send it. */
export interface CallPerson {
  id: number
  name: string
  premises: string
  phone?: string
  /** Not one of the community: called by the car's QR code, so id is 0. */
  outsider?: boolean
  /** An outsider whose name and phone are erased. */
  erased?: boolean
}

export interface VehicleCall {
  id: number
  plate: string
  plateNorm: string
  reason: CallReason
  note: string
  state: CallState
  answer: '' | 'coming' | 'phone'
  escalated: boolean
  createdAt: string
  expiresAt: string
}

/** A call the person made. */
export interface OutgoingCall extends VehicleCall {
  live: boolean
  answeredBy: CallPerson | null
  owners: number
  declined: number
}

/** A call that reached the person, with what they may still answer. */
export interface IncomingCall extends VehicleCall {
  carName: string
  carPlate: string
  myAnswer: '' | CallAnswer
  caller: CallPerson | null
  /** The name of the module that called (a plate camera, say), when no person did. */
  module?: string
  answers: CallAnswer[]
}

export interface CallInput {
  plate: string
  reason: CallReason
  note: string
}

/** A call in the admins' log. */
export interface AdminCall extends VehicleCall {
  caller: CallPerson | null
  module?: string
  owners: (CallPerson & { answer: '' | CallAnswer })[]
}

export interface VehicleSettings {
  callsPerHour: number
  callsPerDay: number
  samePlateMinutes: number
  escalateTo: 'admins' | 'label' | 'none'
  escalateLabelId: number
  announceLabelId: number
  escalateAfterMinutes: number
  callMinutes: number
  qrCalls: boolean
  qrCallerPerDay: number
  qrCarPerDay: number
}

const qkc = {
  mine: ['me', 'vehicle-calls'] as const,
  admin: ['admin', 'vehicle-calls'] as const,
  settings: ['admin', 'vehicles', 'settings'] as const,
}

/** The person's calls of the last day, both ways; refreshed while the page is open so answers show up. */
export function useMyVehicleCalls(enabled = true) {
  return useQuery({
    queryKey: qkc.mine,
    enabled,
    refetchInterval: 15_000,
    queryFn: () => api<{ outgoing: OutgoingCall[]; incoming: IncomingCall[] }>('/me/vehicle-calls'),
  })
}

export function useCallOwner() {
  const qc = useQueryClient()
  return useMutation<OutgoingCall, ApiError, CallInput>({
    mutationFn: (v) => api('/me/vehicle-calls', body('POST', v)),
    onSuccess: () => void qc.invalidateQueries({ queryKey: qkc.mine }),
  })
}

export function useAnswerCall() {
  const qc = useQueryClient()
  return useMutation<null, ApiError, { id: number; answer: CallAnswer }>({
    mutationFn: ({ id, answer }) => api(`/me/vehicle-calls/${id}/answer`, body('POST', { answer })),
    onSettled: () => void qc.invalidateQueries({ queryKey: qkc.mine }),
  })
}

export function useAdminVehicleCalls(f: { limit?: number; offset?: number }) {
  const p = new URLSearchParams()
  if (f.limit) p.set('limit', String(f.limit))
  if (f.offset) p.set('offset', String(f.offset))
  const qs = p.toString()
  return useQuery({
    queryKey: [...qkc.admin, qs] as const,
    placeholderData: keepPreviousData,
    queryFn: () => api<{ items: AdminCall[]; total: number }>(`/admin/vehicle-calls${qs ? `?${qs}` : ''}`),
  })
}

export function useVehicleSettings() {
  return useQuery({ queryKey: qkc.settings, queryFn: () => api<VehicleSettings>('/admin/vehicles/settings') })
}

export function useSaveVehicleSettings() {
  const qc = useQueryClient()
  return useMutation<VehicleSettings, ApiError, VehicleSettings>({
    mutationFn: (v) => api('/admin/vehicles/settings', body('PUT', v)),
    onSuccess: (v) => qc.setQueryData(qkc.settings, v),
  })
}
