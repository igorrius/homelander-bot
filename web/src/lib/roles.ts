import { useMe } from '../api/public'

/** Someone with a role in the admin panel. */
interface RoleHolder {
  isAdmin: boolean
  isOperator?: boolean
}

export type Role = 'admin' | 'operator' | 'none'

/** An admin or an operator: they open the admin panel. */
export function isStaff(u: RoleHolder | null | undefined): boolean {
  return !!u && (u.isAdmin || !!u.isOperator)
}

/** The person's panel role. */
export function roleOf(u: RoleHolder): Role {
  if (u.isAdmin) return 'admin'
  return u.isOperator ? 'operator' : 'none'
}

/** The patch that gives a person a role: one role at a time. */
export function rolePatch(r: Role): { isAdmin: boolean; isOperator: boolean } {
  return { isAdmin: r === 'admin', isOperator: r === 'operator' }
}

/** Whether the signed-in person is an admin (false while loading). Operators see no system settings. */
export function useIsAdmin(): boolean {
  return useMe().data?.isAdmin === true
}

// The admin panel pages operators work in; every other page is for admins only.
// It mirrors the server's list (internal/httpapi/roles.go), which is what really decides.
const operatorPages = [
  '/admin/applications', '/admin/users', '/admin/property', '/admin/chats', '/admin/modules/feed', '/admin/modules/polls',
  '/admin/modules/questionnaires', '/admin/modules/projects', '/admin/modules/vehicles', '/admin/modules/penalties',
  '/admin/modules/pages',
]
const adminOnlyPages = [
  '/admin/property/export', '/admin/property/fields', '/admin/chats/labels', '/admin/modules/pages/settings', '/admin/modules/projects/settings',
]

/** Whether an operator may open this admin panel path. */
export function operatorMayOpen(pathname: string): boolean {
  const p = pathname.replace(/\/+$/, '') || '/'
  if (p === '/admin') return true
  const under = (base: string) => p === base || p.startsWith(base + '/')
  if (adminOnlyPages.some(under)) return false
  return operatorPages.some(under)
}
