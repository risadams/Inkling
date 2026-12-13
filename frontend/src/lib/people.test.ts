import { describe, expect, it } from 'vitest'
import type { Contact } from '../../bindings/github.com/risadams/inkling/internal/people/models'
import { aToZ, found, gather, lately, letterOf } from './people'

const contact = (over: Partial<Contact>): Contact => ({
  resourceName: 'people/c1',
  etag: 'e1',
  name: '',
  emails: [],
  phones: [],
  company: '',
  title: '',
  notes: '',
  groups: [],
  starred: false,
  ...over,
})

describe('gather', () => {
  it('makes one person of a contact and the mail met with them', () => {
    const people = gather(
      { a: [{ name: 'M. Okafor', email: 'MAYA@example.com', messages: 4, last: 200, wrote: true }], b: [{ name: '', email: 'jonas@example.org', messages: 1, last: 100, wrote: false }] },
      { a: { contacts: [contact({ name: 'Maya Okafor', emails: ['maya@example.com', 'm@example.net'], company: 'Harbour Books', starred: true, groups: ['contactGroups/clients'] })], groups: [] } },
    )
    expect(people).toHaveLength(2)
    const maya = people.find((p) => p.name === 'Maya Okafor')
    expect(maya).toMatchObject({ emails: ['maya@example.com', 'm@example.net'], starred: true, last: 200, company: 'Harbour Books', groups: [{ account: 'a', group: 'contactGroups/clients' }] })
    expect(maya?.met).toEqual([{ account: 'a', messages: 4, last: 200 }])
    // One with no name shows the address.
    expect(people.find((p) => p.emails[0] === 'jonas@example.org')?.name).toBe('jonas@example.org')
  })

  it('keeps a contact with no address', () => {
    const people = gather({}, { a: { contacts: [contact({ name: 'Only a phone', phones: ['+1 555 0100'] })], groups: [] } })
    expect(people).toMatchObject([{ key: 'a/people/c1', name: 'Only a phone', phones: ['+1 555 0100'] }])
  })
})

describe('ordering', () => {
  const people = gather({ a: [{ name: 'Zoë', email: 'z@example.com', messages: 1, last: 300, wrote: false }, { name: 'ada', email: 'a@example.com', messages: 1, last: 100, wrote: false }, { name: '42 Ltd', email: 'n@example.com', messages: 1, last: 200, wrote: false }] }, {})
  it('lists A to Z, or met most lately', () => {
    expect(aToZ(people).map((p) => p.name)).toEqual(['42 Ltd', 'ada', 'Zoë'])
    expect(lately(people).map((p) => p.name)).toEqual(['Zoë', '42 Ltd', 'ada'])
  })
  it('heads them by letter', () => {
    expect(['Zoë', 'Élodie', '42 Ltd'].map(letterOf)).toEqual(['Z', 'E', '#'])
  })
  it('finds them by name or address', () => {
    expect(people.filter((p) => found(p, 'ZO')).map((p) => p.name)).toEqual(['Zoë'])
    expect(people.filter((p) => found(p, 'n@')).map((p) => p.name)).toEqual(['42 Ltd'])
  })
})
