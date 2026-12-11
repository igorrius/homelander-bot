import { describe, expect, it } from 'vitest'
import { othersPapers } from './adminAttestation'

describe('othersPapers', () => {
  const me = 1
  it('takes an ownership as the admin\'s own or the uploader\'s own, else someone else\'s', () => {
    expect(othersPapers('ownership', me, me, me)).toBe(false)
    expect(othersPapers('ownership', 7, 7, me)).toBe(false) // the person sent them themselves
    expect(othersPapers('ownership', 7, me, me)).toBe(true)
    expect(othersPapers('ownership', null, me, me)).toBe(true) // an owner without an account
  })
  it('takes a power of attorney as someone else\'s unless its representative sent the papers', () => {
    expect(othersPapers('poa', 7, 7, me)).toBe(false)
    expect(othersPapers('poa', me, me, me)).toBe(true) // the grantor's data
    expect(othersPapers('poa', null, me, me)).toBe(true)
  })
})
