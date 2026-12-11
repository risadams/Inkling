import { describe, expect, test } from 'vitest'
import { readAddresses, writeAddresses } from './addresses'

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
