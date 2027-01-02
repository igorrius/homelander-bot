import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, type ApiError } from './client'
import type { CallAnswer, CallPerson, CallState } from './vehicles'

export const petKinds = ['dog', 'cat', 'other'] as const
export type PetKind = (typeof petKinds)[number]

export interface PetInput {
  kind: PetKind
  /** One description, the name included if the owner wants: "Lara, a red dachshund". */
  about: string
  /** An uploaded photo; 0 for none. */
  photoId: number
  /** The code of another service's tag; empty for none. */
  tag: string
  /** Whether the page of the pet's own code shows the owner's phone. */
  showPhone: boolean
  /** Whether the people the owner lives with see the pet and are called too. */
  household: boolean
}

export interface Pet extends PetInput {
  id: number
  photoUrl: string
  hasQr: boolean
  createdAt: string
}

/** One's own pet with its code: qrOn says the community lets people call by one, qrLink is empty until it is made. */
export interface MyPet extends Pet {
  qrOn: boolean
  qrLink: string
  /** Who added a pet shared with the viewer; empty for the viewer's own. */
  owner: string
}

export interface AdminPet extends Pet {
  owner: { id: number; firstName: string; lastName: string }
}

export interface PetPhoto {
  photoId: number
  photoUrl: string
}

export interface PetCall {
  id: number
  via: 'code' | 'tag' | 'photo'
  kind: PetKind
  note: string
  photoUrl: string
  mapLink: string
  state: CallState
  answer: '' | 'coming' | 'phone'
  announced: boolean
  createdAt: string
  expiresAt: string
}

/** A call as its finder or an owner sees it. */
export interface MyPetCall extends PetCall {
  live: boolean
  /** Of a call the person made: how many owners it reached. */
  owners: number
  /** Only once that owner sent their number. */
  answeredBy: CallPerson | null
  /** Of a call about the person's own pet: which one. */
  about: string
  myAnswer: '' | CallAnswer
  answers: CallAnswer[]
  finder: CallPerson | null
}

export interface MyPetCalls {
  made: MyPetCall[]
  received: MyPetCall[]
  /** Other animals found lately that the person may claim. */
  found: MyPetCall[]
  /** Whether an unanswered photo goes to the community's chat. */
  announces: boolean
}

/** A found animal: by its code, or by its kind and a photo. */
export type FoundInput = { note: string } & ({ code: string } | { kind: PetKind; photoId: number })

export interface AdminPetCall extends PetCall {
  finder: CallPerson | null
  owners: (CallPerson & { answer: '' | CallAnswer })[]
}

export interface PetSettings {
  qrCalls: boolean
  personPerDay: number
  waitMinutes: number
  announceLabelId: number
  callHours: number
}

const keys = {
  mine: ['me', 'pets'] as const,
  household: ['me', 'pets-household'] as const,
  calls: ['me', 'pet-calls'] as const,
  admin: ['admin', 'pets'] as const,
  adminCalls: ['admin', 'pet-calls'] as const,
  settings: ['admin', 'pets-settings'] as const,
}

const body = (method: string, v?: unknown): RequestInit => ({ method, body: v === undefined ? undefined : JSON.stringify(v) })

export function useMyPets() {
  return useQuery({ queryKey: keys.mine, queryFn: () => api<MyPet[]>('/me/pets') })
}

/** The first names of the people a pet would be shared with. */
export function usePetHousehold(enabled = true) {
  return useQuery({ queryKey: keys.household, enabled, queryFn: () => api<{ names: string[] }>('/me/pets/household') })
}

/** Adds a pet, or changes the one with the id. */
export function useSaveMyPet() {
  const qc = useQueryClient()
  return useMutation<Pet, ApiError, PetInput & { id?: number }>({
    mutationFn: ({ id, ...v }) => api(id ? `/me/pets/${id}` : '/me/pets', body(id ? 'PATCH' : 'POST', v)),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.mine }),
  })
}

export function useRemoveMyPet() {
  const qc = useQueryClient()
  return useMutation<null, ApiError, number>({
    mutationFn: (id) => api(`/me/pets/${id}`, body('DELETE')),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.mine }),
  })
}

/** Uploads a photo; the form saved next takes it by its id. */
export function useUploadPetPhoto() {
  return useMutation<PetPhoto, ApiError, File>({
    mutationFn: (file) => {
      const form = new FormData()
      form.append('file', file)
      return api('/me/pets/photo', { method: 'POST', body: form })
    },
  })
}

/** Makes a pet's code; replace makes a new one, and the printed one stops working. */
export function useMakePetQr() {
  const qc = useQueryClient()
  return useMutation<MyPet, ApiError, { id: number; replace: boolean }>({
    mutationFn: ({ id, replace }) => api(`/me/pets/${id}/qr`, body('POST', { replace })),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.mine }),
  })
}

export function useRemovePetQr() {
  const qc = useQueryClient()
  return useMutation<null, ApiError, number>({
    mutationFn: (id) => api(`/me/pets/${id}/qr`, body('DELETE')),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.mine }),
  })
}

/** The calls that concern the person; refreshed while the page is open so answers show up. */
export function useMyPetCalls(enabled = true) {
  return useQuery({ queryKey: keys.calls, enabled, refetchInterval: 15_000, queryFn: () => api<MyPetCalls>('/me/pet-calls') })
}

export function useFoundPet() {
  const qc = useQueryClient()
  return useMutation<MyPetCall, ApiError, FoundInput>({
    mutationFn: (v) => api('/me/pet-calls', body('POST', v)),
    onSuccess: () => void qc.invalidateQueries({ queryKey: keys.calls }),
  })
}

export function useAnswerPetCall() {
  const qc = useQueryClient()
  return useMutation<null, ApiError, { id: number; answer: CallAnswer }>({
    mutationFn: ({ id, answer }) => api(`/me/pet-calls/${id}/answer`, body('POST', { answer })),
    onSettled: () => void qc.invalidateQueries({ queryKey: keys.calls }),
  })
}

/** The finder ends their own call: the animal is home. */
export function useClosePetCall() {
  const qc = useQueryClient()
  return useMutation<null, ApiError, number>({
    mutationFn: (id) => api(`/me/pet-calls/${id}/close`, body('POST')),
    onSettled: () => void qc.invalidateQueries({ queryKey: keys.calls }),
  })
}

const query = (f: Record<string, string | number | undefined>) => {
  const p = new URLSearchParams()
  for (const [k, v] of Object.entries(f)) if (v) p.set(k, String(v))
  const qs = p.toString()
  return qs && `?${qs}`
}

/** One page of everyone's pets; q matches the description, the tag or the owner's name. */
export function useAdminPets(f: { q?: string; userId?: number; limit?: number; offset?: number }, enabled = true) {
  const qs = query(f)
  return useQuery({
    queryKey: [...keys.admin, qs] as const, enabled, placeholderData: keepPreviousData,
    queryFn: () => api<{ items: AdminPet[]; total: number }>(`/admin/pets${qs}`),
  })
}

export function useAdminRemovePet() {
  const qc = useQueryClient()
  return useMutation<null, ApiError, number>({
    mutationFn: (id) => api(`/admin/pets/${id}`, body('DELETE')),
    onSuccess: () => void qc.invalidateQueries({ queryKey: keys.admin }),
  })
}

export function useAdminPetCalls(f: { limit?: number; offset?: number }) {
  const qs = query(f)
  return useQuery({
    queryKey: [...keys.adminCalls, qs] as const, placeholderData: keepPreviousData,
    queryFn: () => api<{ items: AdminPetCall[]; total: number }>(`/admin/pet-calls${qs}`),
  })
}

export function usePetSettings() {
  return useQuery({ queryKey: keys.settings, queryFn: () => api<PetSettings>('/admin/pets/settings') })
}

export function useSavePetSettings() {
  const qc = useQueryClient()
  return useMutation<PetSettings, ApiError, PetSettings>({
    mutationFn: (v) => api('/admin/pets/settings', body('PUT', v)),
    onSuccess: (v) => qc.setQueryData(keys.settings, v),
  })
}
