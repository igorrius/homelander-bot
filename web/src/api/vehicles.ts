import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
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
  return useQuery({ queryKey: qkv.mine, queryFn: () => api<Vehicle[]>('/me/vehicles') })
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
