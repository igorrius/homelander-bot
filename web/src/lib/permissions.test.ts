import { describe, expect, it } from 'vitest'
import { can, pagePermissionOf } from './permissions'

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

  it('names the permission of a page by its path', () => {
    expect(pagePermissionOf('/admin')).toBe('staff')
    expect(pagePermissionOf('/admin/')).toBe('staff')
    expect(pagePermissionOf('/admin/users/5')).toBe('people.view')
    expect(pagePermissionOf('/admin/modules/feed/posts/new')).toBe('feed.publish')
    expect(pagePermissionOf('/admin/modules')).toBe('modules.manage')
    expect(pagePermissionOf('/admin/modules/polls/3')).toBe('polls.results.view')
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
