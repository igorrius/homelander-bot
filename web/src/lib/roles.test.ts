import { describe, expect, it } from 'vitest'
import { isStaff, operatorMayOpen, roleOf, rolePatch } from './roles'

describe('roles', () => {
  it('tells staff and roles', () => {
    expect(isStaff({ isAdmin: true })).toBe(true)
    expect(isStaff({ isAdmin: false, isOperator: true })).toBe(true)
    expect(isStaff({ isAdmin: false })).toBe(false)
    expect(isStaff(null)).toBe(false)
    expect(roleOf({ isAdmin: false, isOperator: true })).toBe('operator')
    expect(rolePatch('admin')).toEqual({ isAdmin: true, isOperator: false })
    expect(rolePatch('none')).toEqual({ isAdmin: false, isOperator: false })
  })

  it('keeps operators to the day-to-day pages', () => {
    for (const p of ['/admin', '/admin/', '/admin/users/5', '/admin/modules/penalties/new', '/admin/property/owners', '/admin/chats']) {
      expect(operatorMayOpen(p), p).toBe(true)
    }
    for (const p of ['/admin/site', '/admin/modules', '/admin/modules/installed/x', '/admin/service-accounts', '/admin/backups',
      '/admin/audit', '/admin/property/export', '/admin/chats/labels', '/admin/modules/projects/settings', '/admin/stock']) {
      expect(operatorMayOpen(p), p).toBe(false)
    }
  })
})
