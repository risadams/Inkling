import { describe, expect, test } from 'vitest'
import { complete, readAddresses, typing, writeAddresses } from './addresses'

describe('addresses', () => {
  test('read as typed', () => {
    expect(readAddresses('ada@example.com, Bob <bob@example.org>; "Smith, Jo" <jo@example.net>')).toEqual({
      addresses: [
        { name: '', email: 'ada@example.com' },
        { name: 'Bob', email: 'bob@example.org' },
        { name: 'Smith, Jo', email: 'jo@example.net' },
      ],
      wrong: [],
    })
  })
  test('what isn\'t an address is said so', () => {
    expect(readAddresses('ada, bob@, @x.com, ok@example.com').wrong).toEqual(['ada', 'bob@', '@x.com'])
    expect(readAddresses('  ,, ').addresses).toEqual([])
  })
  test('written back as they are read', () => {
    const typed = 'ada@example.com, Bob <bob@example.org>, "Smith, Jo" <jo@example.net>'
    expect(writeAddresses(readAddresses(typed).addresses)).toBe(typed)
  })
})

describe('completing an address', () => {
  test('finds the address being typed, after the last comma outside quotes', () => {
    expect(typing('')).toBe('')
    expect(typing('ad')).toBe('ad')
    expect(typing('Ada <ada@example.com>, bo')).toBe('bo')
    expect(typing('"Lovelace, Ada" <ada@example.com>; "Smith, J')).toBe('"Smith, J')
  })
  test('puts the one chosen in its place, ready for the next', () => {
    expect(complete('bo', { name: 'Bo Ek', email: 'bo@example.org' })).toBe('Bo Ek <bo@example.org>, ')
    expect(complete('Ada <ada@example.com>,bo', { name: '', email: 'bo@example.org' })).toBe('Ada <ada@example.com>, bo@example.org, ')
    expect(complete('x; "Smith, J', { name: 'Smith, Jo', email: 'jo@example.net' })).toBe('x; "Smith, Jo" <jo@example.net>, ')
  })
})
