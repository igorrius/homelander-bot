import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { cardChanged, qka } from './admin'
import { qkc } from './chats'
import { api, ApiError } from './client'
import type { PermissionDef, Role, RoleHolder, UserCard } from './types'

const json = (method: string, body?: unknown): RequestInit => ({ method, body: body === undefined ? undefined : JSON.stringify(body) })

/** Query keys of roles and the permission catalog. */
export const qkr = {
  roles: ['admin', 'roles'] as const,
  catalog: ['admin', 'permissions'] as const,
  holders: (id: number) => ['admin', 'roles', id, 'holders'] as const,
}

/** What the role editor sends: the permissions the role grants, without what they imply. */
export interface RoleInput {
  name: string
  description: string
  permissions: string[]
}

/**
 * After a change to roles: the list (holder counts), the role labels the system keeps in step and, when people lost a
 * role with it (a deleted role), their cards.
 */
function rolesChanged(qc: QueryClient, people = false) {
  void qc.invalidateQueries({ queryKey: qkr.roles })
  void qc.invalidateQueries({ queryKey: qkc.labels })
  if (people) {
    void qc.invalidateQueries({ queryKey: qka.users() })
    void qc.invalidateQueries({ queryKey: ['admin', 'user'] })
  }
}

/** The community's roles, the Administrator first. */
export function useRoles(enabled = true) {
  return useQuery({ queryKey: qkr.roles, queryFn: () => api<Role[]>('/admin/roles'), enabled, staleTime: 60_000 })
}

/** The permission catalog in catalog order; it changes only with a new release. */
export function usePermissionCatalog() {
  return useQuery({ queryKey: qkr.catalog, queryFn: () => api<PermissionDef[]>('/admin/permissions'), staleTime: Infinity })
}

/** Stores a role the server answered with in the list, so its page opens before the list is read again. */
function roleStored(qc: QueryClient, role: Role) {
  qc.setQueryData<Role[]>(qkr.roles, (old) => old && (old.some((r) => r.id === role.id) ? old.map((r) => (r.id === role.id ? role : r)) : [...old, role]))
  rolesChanged(qc)
}

export function useCreateRole() {
  const qc = useQueryClient()
  return useMutation<Role, ApiError, RoleInput>({
    mutationFn: (body) => api<Role>('/admin/roles', json('POST', body)),
    onSuccess: (role) => roleStored(qc, role),
  })
}

export function useUpdateRole(id: number) {
  const qc = useQueryClient()
  return useMutation<Role, ApiError, RoleInput>({
    mutationFn: (body) => api<Role>(`/admin/roles/${id}`, json('PATCH', body)),
    onSuccess: (role) => roleStored(qc, role),
  })
}

/** Deletes a role: every holder loses it at once. */
export function useDeleteRole() {
  const qc = useQueryClient()
  return useMutation<void, ApiError, number>({
    mutationFn: (id) => api<void>(`/admin/roles/${id}`, json('DELETE')),
    onSuccess: () => rolesChanged(qc, true),
  })
}

/** Everyone who holds the role, whatever their status, named as the viewer may see them (needs people.view). */
export function useRoleHolders(id: number, enabled = true) {
  return useQuery({ queryKey: qkr.holders(id), queryFn: () => api<RoleHolder[]>(`/admin/roles/${id}/holders`), enabled })
}

/** A role to give, until a time or (without one) for good. For a role the person holds, only its end changes. */
export interface RoleGrant {
  roleId: number
  until?: string
}

/** Gives the person a role, or changes when one they hold ends; answers with their card. */
export function useAssignRole(userId: number) {
  const qc = useQueryClient()
  return useMutation<UserCard, ApiError, RoleGrant>({
    mutationFn: (grant) => api<UserCard>(`/admin/users/${userId}/roles`, json('POST', grant)),
    onSuccess: (card) => {
      cardChanged(qc, card)
      rolesChanged(qc)
    },
  })
}

/** Takes a role from the person, which ends their sessions; answers with their card. */
export function useUnassignRole(userId: number) {
  const qc = useQueryClient()
  return useMutation<UserCard, ApiError, number>({
    mutationFn: (roleId) => api<UserCard>(`/admin/users/${userId}/roles/${roleId}`, json('DELETE')),
    onSuccess: (card) => {
      cardChanged(qc, card)
      rolesChanged(qc)
    },
  })
}
