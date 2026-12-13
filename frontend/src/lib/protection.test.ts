import { describe, expect, it } from 'vitest'
import type { Protection } from '../../bindings/github.com/risadams/inkling/internal/accounts/models'
import { protectionSaid, shortKey } from './protection'

const p = (fields: Partial<Protection>): Protection => ({
  encrypted: false,
  problem: '',
  locked: [],
  signature: '',
  signer: '',
  key: '',
  trust: '',
  partial: false,
  unprotected: '',
  ...fields,
})

describe('protectionSaid', () => {
  it('says encrypted mail was opened, and by whose key it was signed', () => {
    expect(protectionSaid(p({ encrypted: true, signature: 'good', signer: 'ben@example.test', trust: 'verified' }), 'ben@example.test')).toEqual({
      warn: false,
      lines: ['Encrypted.', 'Signed by ben@example.test with a key you verified.'],
      unlock: '',
    })
  })
  it('asks for the passphrase of the key a message is for', () => {
    const said = protectionSaid(p({ encrypted: true, problem: 'locked', locked: ['AAAA', 'BBBB'] }), 'ben@example.test')
    expect(said.unlock).toBe('AAAA')
    expect(said.warn).toBe(false)
  })
  it('warns of mail that was changed, has no integrity check, or is for someone else', () => {
    for (const problem of ['tampered', 'unprotected', 'notForMe', 'unreadable']) {
      const said = protectionSaid(p({ encrypted: true, problem }), 'ben@example.test')
      expect(said.warn).toBe(true)
      expect(said.lines).toHaveLength(1)
    }
  })
  it('warns of a key held for someone other than the sender, and of a bad signature', () => {
    const other = protectionSaid(p({ signature: 'good', signer: 'carol@example.test', trust: 'seen' }), 'ben@example.test')
    expect(other.warn).toBe(true)
    expect(other.lines[1]).toContain('carol@example.test, not for the sender, ben@example.test')
    expect(protectionSaid(p({ signature: 'bad' }), 'ben@example.test').warn).toBe(true)
  })
  it('names a key not held by its short form, and says when only part is covered', () => {
    const said = protectionSaid(p({ signature: 'unknown', key: '0123456789ABCDEF0123456789ABCDEF01234567', partial: true }), 'x@example.test')
    expect(said.lines).toEqual([
      "Signed with a key not held here (89AB CDEF 0123 4567), so the signature can't be checked.",
      'The signature covers only part of this message.',
    ])
    expect(said.warn).toBe(true)
  })
})

describe('shortKey', () => {
  it('keeps the last sixteen characters, in fours', () => {
    expect(shortKey('0123456789ABCDEF0123456789ABCDEF01234567')).toBe('89AB CDEF 0123 4567')
    expect(shortKey('ABCDEF0123')).toBe('ABCD EF01 23')
  })
})
