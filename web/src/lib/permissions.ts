import { useMe } from '../api/public'

/**
 * A permission key of the catalog (internal/domain/permissions.go), plus "staff": holds any role. The server's
 * access table (internal/httpapi/testdata/admin_route_permissions.txt) names one for every admin route; the panel
 * shows only what the person's /me permissions open (roles and access, spec §7).
 */
export type Permission =
  | 'staff'
  | 'people.view' | 'people.contacts' | 'people.manage' | 'people.notes' | 'applications.review' | 'property.manage' | 'property.sensitive' | 'people.erase' | 'roles.assign'
  | 'feed.publish' | 'polls.manage' | 'polls.results.view' | 'questionnaires.manage' | 'chats.manage' | 'pages.manage' | 'invite.send'
  | 'penalties.manage' | 'projects.manage' | 'vehicles.manage' | 'pets.manage' | 'reports.view' | 'signs.manage'
  | 'requests.file_for' | 'requests.dispatch' | 'requests.work' | 'requests.manage'
  | 'signatures.manage' | 'meetings.manage' | 'meetings.votes' | 'documents.manage'
  | 'roles.manage' | 'stock.manage' | 'labels.manage' | 'site.manage' | 'modules.manage' | 'data.manage'
  | 'notifications.manage' | 'privacy.manage' | 'backups.manage' | 'audit.view' | 'integrations.manage'

/** A module's own permission (module:<code>.<key>): declared by its manifest, held by roles like a core one. */
export type ModulePermission = `module:${string}`

/** The key of the Administrator role. */
export const adminRoleKey = 'admin'

/** The key of Residents, the automatic role every resident holds. */
export const residentRoleKey = 'resident'

/**
 * A role's name for display. The system roles (Administrator, Residents) are stored with their English names, so the
 * panel names them in the viewer's language; other roles are the community's own and show as written.
 */
export function roleName(t: (key: string) => string, r: { key: string; name: string }): string {
  if (r.key === adminRoleKey) return t('admin.user.administrator')
  if (r.key === residentRoleKey) return t('admin.roles.residents.name')
  return r.name
}

/** Whether the person may do p: "*" (the Administrator) matches every permission. */
export function can(me: { permissions?: readonly string[] } | null | undefined, p: Permission | ModulePermission): boolean {
  const have = me?.permissions
  return !!have && (have.includes('*') || have.includes(p))
}

/** Whether the person holds every permission, now and later: the Administrator role. */
export function canAll(me: { permissions?: readonly string[] } | null | undefined): boolean {
  return !!me?.permissions?.includes('*')
}

/** Whether the person holds the role with this key ("admin": the Administrator). */
export function holdsRole(u: { roles?: readonly { key: string }[] } | null | undefined, key: string): boolean {
  return !!u?.roles?.some((r) => r.key === key)
}

/**
 * Whether the viewer's rights cover every permission of the target's roles. The server refuses to let anyone change
 * a person with more rights than their own (an Administrator included); roles are the community's list.
 */
export function coversRoles(me: { permissions?: readonly string[] } | null | undefined, target: { roles?: readonly { id: number; key: string }[] },
  roles: readonly { id: number; permissions: readonly string[] }[] | undefined): boolean {
  if (canAll(me)) return true
  const have = me?.permissions ?? []
  return (target.roles ?? []).every((r) => {
    if (r.key === adminRoleKey) return false
    const role = roles?.find((x) => x.id === r.id)
    return !!role && role.permissions.every((p) => have.includes(p))
  })
}

/**
 * The permissions perms give: themselves and, through the catalog's implies, everything they bring with them (spec
 * §4: polls.manage gives polls.results.view). The role editor ticks and greys out what a granted permission implies.
 */
export function effective(perms: Iterable<string>, catalog: readonly { key: string; implies: readonly string[] }[]): Set<string> {
  const implies = new Map(catalog.map((d) => [d.key, d.implies]))
  const out = new Set<string>()
  const queue = [...perms]
  while (queue.length > 0) {
    const p = queue.pop() as string
    if (out.has(p)) continue
    out.add(p)
    queue.push(...(implies.get(p) ?? []))
  }
  return out
}

/** Whether the signed-in person may do p (false while loading). */
export function useCan(p: Permission): boolean {
  return can(useMe().data, p)
}

/**
 * The permission each admin panel page needs: the one of the page's main GET route in the server's access table.
 * Editors of a dictionary every staff role reads (roles, statuses, chat labels, property fields) and pages that only write
 * (the stock import, a new poll) need their write permission. A path takes the entry of its longest prefix. A list
 * means any of them opens the page (the polls page lists both kinds, each for whoever may read it); its first element
 * is the permission of the page's main GET route.
 */
export const pagePermission: Record<string, Permission | readonly Permission[]> = {
  '/admin': 'staff',
  '/admin/applications': 'applications.review',
  '/admin/resident-list': 'applications.review',
  '/admin/users': 'people.view',
  '/admin/guests': ['people.manage', 'roles.manage'],
  '/admin/roles': 'roles.manage',
  '/admin/houses': 'staff',
  '/admin/stock': 'staff',
  '/admin/stock/import': 'stock.manage',
  '/admin/stock/reports': 'reports.view',
  '/admin/premises': 'staff',
  '/admin/property': 'property.manage',
  '/admin/modules/property/settings': 'labels.manage',
  '/admin/property/export': 'privacy.manage',
  '/admin/chats': 'staff',
  '/admin/chats/labels': 'labels.manage',
  '/admin/statuses': 'labels.manage',
  '/admin/site': 'site.manage',
  '/admin/pages': 'site.manage',
  '/admin/languages': 'site.manage',
  '/admin/notifications': 'notifications.manage',
  '/admin/modules': 'modules.manage',
  '/admin/proposals': 'staff',
  '/admin/service-accounts': 'integrations.manage',
  '/admin/data': 'data.manage',
  '/admin/privacy': 'privacy.manage',
  '/admin/backups': 'backups.manage',
  '/admin/audit': 'audit.view',
  '/api/v1/admin/metrics': 'audit.view',
  '/admin/modules/feed': 'feed.publish',
  '/admin/modules/polls': ['polls.results.view', 'questionnaires.manage'],
  '/admin/modules/polls/new': 'polls.manage',
  '/admin/modules/questionnaires': 'questionnaires.manage',
  '/admin/modules/pages': 'pages.manage',
  '/admin/modules/projects': 'projects.manage',
  '/admin/modules/penalties': 'penalties.manage',
  '/admin/modules/vehicles': 'vehicles.manage',
  '/admin/modules/pets': 'pets.manage',
  '/admin/modules/doorbell': ['stock.manage', 'signs.manage'],
  '/admin/requests': ['requests.work', 'requests.manage', 'requests.file_for'],
  '/admin/signatures': 'signatures.manage',
  '/admin/meetings': 'meetings.manage',
  '/admin/documents': 'documents.manage',
}

/** The permission (or any-of list) a panel path needs (query and trailing slash ignored); "staff" for a path not listed. */
export function pagePermissionOf(path: string): Permission | readonly Permission[] {
  const p = path.split(/[?#]/)[0].replace(/\/+$/, '') || '/'
  let best = ''
  for (const k of Object.keys(pagePermission)) {
    if ((p === k || p.startsWith(k + '/')) && k.length > best.length) best = k
  }
  return best ? pagePermission[best] : 'staff'
}

/** Whether the person may open the panel page at path. */
export function canOpen(me: { permissions?: readonly string[] } | null | undefined, path: string): boolean {
  const need = pagePermissionOf(path)
  return typeof need === 'string' ? can(me, need) : need.some((p) => can(me, p))
}
