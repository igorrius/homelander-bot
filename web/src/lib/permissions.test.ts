import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'
import { can, canOpen, effective, pagePermission, pagePermissionOf } from './permissions'

describe('permissions', () => {
  it('lets the Administrator do everything', () => {
    expect(can({ permissions: ['*'] }, 'people.erase')).toBe(true)
    expect(can({ permissions: ['*'] }, 'staff')).toBe(true)
  })

  it('holds a person to the permissions they have', () => {
    expect(can({ permissions: ['feed.publish'] }, 'people.view')).toBe(false)
    expect(can({ permissions: ['feed.publish', 'staff'] }, 'staff')).toBe(true)
    expect(can({ permissions: [] }, 'staff')).toBe(false)
    expect(can(undefined, 'staff')).toBe(false)
    expect(can(null, 'staff')).toBe(false)
  })

  it('closes granted permissions over what they imply', () => {
    const catalog = [
      { key: 'polls.manage', implies: ['polls.results.view'] },
      { key: 'privacy.manage', implies: ['people.contacts'] },
      { key: 'roles.assign', implies: ['people.view'] },
    ]
    expect([...effective(['polls.manage', 'roles.assign'], catalog)].sort()).toEqual(['people.view', 'polls.manage', 'polls.results.view', 'roles.assign'])
    expect([...effective([], catalog)]).toEqual([])
    expect([...effective(['feed.publish'], catalog)]).toEqual(['feed.publish'])
  })

  it('names the permission of a page by its path', () => {
    expect(pagePermissionOf('/admin')).toBe('staff')
    expect(pagePermissionOf('/admin/')).toBe('staff')
    expect(pagePermissionOf('/admin/users/5')).toBe('people.view')
    expect(pagePermissionOf('/admin/roles/new')).toBe('roles.manage')
    expect(pagePermissionOf('/admin/modules/feed/posts/new')).toBe('feed.publish')
    expect(pagePermissionOf('/admin/modules')).toBe('modules.manage')
    expect(pagePermissionOf('/admin/modules/polls/3')).toEqual(['polls.results.view', 'questionnaires.manage'])
    expect(pagePermissionOf('/admin/modules/questionnaires/3')).toBe('questionnaires.manage')
    expect(pagePermissionOf('/admin/modules/polls/new')).toBe('polls.manage')
    expect(pagePermissionOf('/admin/property/export')).toBe('privacy.manage')
    expect(pagePermissionOf('/admin/property/owners/2')).toBe('property.manage')
    expect(pagePermissionOf('/admin/stock/import')).toBe('stock.manage')
    expect(pagePermissionOf('/admin/stock/2')).toBe('staff')
    expect(pagePermissionOf('/admin/backups')).toBe('backups.manage')
    expect(pagePermissionOf('/admin/site?tab=menu')).toBe('site.manage')
    expect(pagePermissionOf('/api/v1/admin/metrics/')).toBe('audit.view')
  })
})

// The server's access table is the source of truth; the panel's page map must not drift from it.
describe('pagePermission against the server access table', () => {
  const table = new Map<string, string>()
  for (const line of readFileSync(resolve(__dirname, '../../../internal/httpapi/testdata/admin_route_permissions.txt'), 'utf8').split('\n')) {
    const m = line.match(/^(\S+) (\S+) → (\S+)$/)
    if (m) table.set(`${m[1]} ${m[2]}`, m[3])
  }

  // Each panel page and the GET route its page loads first (the page's main route).
  const mainRoute: Record<string, string> = {
    '/admin': '/summary',
    '/admin/applications': '/applications/settings',
    '/admin/resident-list': '/resident-list',
    '/admin/users': '/users',
    '/admin/houses': '/houses',
    '/admin/stock': '/stock/areas',
    '/admin/stock/reports': '/reports/coverage/{format}',
    '/admin/premises': '/premises',
    '/admin/property': '/property/queue',
    '/admin/property/export': '/property/exports',
    '/admin/chats': '/chats',
    '/admin/site': '/site',
    '/admin/pages': '/pages',
    '/admin/languages': '/languages',
    '/admin/notifications': '/settings/notifications',
    '/admin/modules': '/installed-modules',
    '/admin/proposals': '/proposals',
    '/admin/service-accounts': '/service-accounts',
    '/admin/data': '/data',
    '/admin/privacy': '/privacy',
    '/admin/backups': '/backup',
    '/admin/audit': '/audit',
    '/api/v1/admin/metrics': '/metrics/',
    '/admin/modules/feed': '/feed/posts',
    '/admin/modules/polls': '/polls',
    '/admin/modules/questionnaires': '/questionnaires',
    '/admin/modules/pages': '/simple-pages',
    '/admin/modules/projects': '/projects',
    '/admin/modules/penalties': '/penalties',
    '/admin/modules/vehicles': '/vehicles',
    '/admin/modules/pets': '/pets',
    '/admin/modules/doorbell': '/doorbell',
    '/admin/guests': '/guest-passes',
    '/admin/requests': '/requests',
    '/admin/signatures': '/signatures',
    '/admin/meetings': '/meetings',
    '/admin/documents': '/documents',
  }

  // Deliberate exceptions: the page asks for more than its GET route. The editors of a dictionary every staff role
  // reads (roles, statuses, chat labels, property fields: GET is "staff") change it only with its write permission
  // (roles.manage, labels.manage), and pages that only write have no GET route of their own (the stock import, a new poll).
  const exceptions: Record<string, string> = {
    '/admin/roles': 'roles.manage',
    '/admin/statuses': 'labels.manage',
    '/admin/chats/labels': 'labels.manage',
    '/admin/modules/property/settings': 'labels.manage',
    '/admin/stock/import': 'stock.manage',
    '/admin/modules/polls/new': 'polls.manage',
  }

  it('covers every page exactly once', () => {
    expect(Object.keys(pagePermission).sort()).toEqual([...Object.keys(mainRoute), ...Object.keys(exceptions)].sort())
  })

  it('gives each page the permission of its main GET route', () => {
    for (const [page, route] of Object.entries(mainRoute)) {
      const want = table.get(`GET /api/v1/admin${route}`)
      expect(want, `${page}: no GET ${route} in the access table`).toBeDefined()
      // An any-of entry matches when its first element is the main GET route's permission.
      const got = pagePermission[page]
      expect(Array.isArray(got) ? got[0] : got, page).toBe(want)
    }
  })

  it('keeps the exceptions as listed', () => {
    for (const [page, p] of Object.entries(exceptions)) expect(pagePermission[page], page).toBe(p)
  })
})

describe('canOpen with an any-of page', () => {
  it('opens when any listed permission is held', () => {
    for (const p of ['polls.results.view', 'questionnaires.manage', '*']) expect(canOpen({ permissions: [p] }, '/admin/modules/polls'), p).toBe(true)
    expect(canOpen({ permissions: ['feed.publish', 'staff'] }, '/admin/modules/polls')).toBe(false)
    expect(canOpen({ permissions: ['questionnaires.manage'] }, '/admin/modules/polls/new')).toBe(false)
  })
})
