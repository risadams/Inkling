import { describe, expect, it } from 'vitest'
import { glyphOf, labelOf, letterOf, readLooks, withLook } from './accountLook'

describe('an account as shown', () => {
  it('shows its address until it has a name', () => {
    expect(labelOf(undefined, 'you@example.org')).toBe('you@example.org')
    expect(labelOf({ name: '  ' }, 'you@example.org')).toBe('you@example.org')
    expect(labelOf({ name: 'Work' }, 'you@example.org')).toBe('Work')
  })

  it("wears its provider's icon until another is chosen", () => {
    expect(glyphOf(undefined, 'google')).toBe('gmail')
    expect(glyphOf(undefined, 'microsoft')).toBe('microsoft')
    expect(glyphOf(undefined, 'imap')).toBe('at')
    expect(glyphOf({ icon: 'home' }, 'google')).toBe('home')
  })

  it('takes its initial from what it is called', () => {
    expect(letterOf('work')).toBe('W')
    expect(letterOf('')).toBe('?')
  })
})

describe('looks kept', () => {
  it('keeps only what Inkling could have written', () => {
    const kept = JSON.stringify({ a: { name: 'Work', icon: 'star' }, b: { icon: 'teapot' }, c: 'odd', d: { name: 'x'.repeat(41) } })
    expect(readLooks(kept)).toEqual({ a: { name: 'Work', icon: 'star' } })
    expect(readLooks('not json')).toEqual({})
    expect(readLooks(null)).toEqual({})
  })

  it('forgets an account back at its start', () => {
    const looks = withLook({}, 'a', { name: 'Work' })
    expect(looks).toEqual({ a: { name: 'Work' } })
    expect(withLook(looks, 'a', { icon: 'book' })).toEqual({ a: { name: 'Work', icon: 'book' } })
    expect(withLook(looks, 'a', { name: '' })).toEqual({})
    expect(withLook({ a: { icon: 'book' } }, 'a', { icon: 'provider' })).toEqual({})
  })
})
